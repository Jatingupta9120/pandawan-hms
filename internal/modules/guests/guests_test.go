package guests

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/kiwileaf/pandawan-hms/internal/config"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
	"github.com/kiwileaf/pandawan-hms/internal/modules/auth"
	"github.com/kiwileaf/pandawan-hms/internal/seed"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type env struct {
	t       *testing.T
	srv     *httptest.Server
	st      *store.Store
	dataDir string
	token   string
}

func setup(t *testing.T) *env {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := seed.Run(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.New(st)
	r := &httpapi.Router{Mux: http.NewServeMux(), Auth: authSvc}
	auth.NewModule(authSvc, "").Register(r)
	NewModule(modules.Deps{Store: st, Events: events.Nop{}, Config: config.Config{DataDir: dir}}).Register(r)
	srv := httptest.NewServer(r.Mux)
	t.Cleanup(srv.Close)
	tok, _, err := authSvc.Login(context.Background(), 2, "2222") // Front Desk
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, srv: srv, st: st, dataDir: dir, token: tok}
}

func (e *env) do(method, path string, body io.Reader, hdr map[string]string) (*http.Response, []byte) {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, body)
	req.Header.Set("Authorization", "Bearer "+e.token)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, b
}

func (e *env) jsonReq(method, path, key string, v any) (int, []byte) {
	b, _ := json.Marshal(v)
	hdr := map[string]string{"Content-Type": "application/json"}
	if key != "" {
		hdr["Idempotency-Key"] = key
	}
	res, body := e.do(method, path, bytes.NewReader(b), hdr)
	return res.StatusCode, body
}

func decode[T any](t *testing.T, b []byte) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("decode %s: %v", b, err)
	}
	return v
}

func multipartImage(t *testing.T, data []byte) (io.Reader, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("image", "id.png")
	fw.Write(data)
	mw.Close()
	return &buf, mw.FormDataContentType()
}

func tinyPNG(t *testing.T) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCreateIdempotentAndPhoneDedupe(t *testing.T) {
	e := setup(t)
	code, body := e.jsonReq("POST", "/api/guests", "key-aaaaaaaa", map[string]any{"name": "Asha Rao", "phone": "+91 98765 43210"})
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	g := decode[Guest](t, body)
	if g.Phone != "9876543210" || g.HasIDImage {
		t.Fatalf("unexpected guest %+v", g)
	}

	// Same key again: same guest, 200, nothing new.
	code, body = e.jsonReq("POST", "/api/guests", "key-aaaaaaaa", map[string]any{"name": "Asha Rao", "phone": "9876543210"})
	if code != http.StatusOK || decode[Guest](t, body).ID != g.ID {
		t.Fatalf("repeat: %d %s", code, body)
	}

	// New key, same phone: returns existing guest with blank fields filled, name kept.
	code, body = e.jsonReq("POST", "/api/guests", "key-bbbbbbbb", map[string]any{
		"name": "Someone Else", "phone": "09876543210", "email": "Asha@Example.com", "gstin": "09aaaaa0000a1z5"})
	g2 := decode[Guest](t, body)
	if code != http.StatusOK || g2.ID != g.ID || g2.Name != "Asha Rao" || g2.Email != "asha@example.com" || g2.GSTIN != "09AAAAA0000A1Z5" {
		t.Fatalf("dedupe: %d %s", code, body)
	}
	// Filled fields are not overwritten by a later dedupe.
	_, body = e.jsonReq("POST", "/api/guests", "key-cccccccc", map[string]any{"name": "X", "phone": "9876543210", "email": "other@example.com"})
	if decode[Guest](t, body).Email != "asha@example.com" {
		t.Fatalf("email overwritten: %s", body)
	}

	var n int
	e.st.DB.QueryRow(`SELECT COUNT(*) FROM guests`).Scan(&n)
	if n != 1 {
		t.Fatalf("want 1 guest, got %d", n)
	}

	// Search by name and by phone fragment.
	for _, q := range []string{"asha", "43210", ""} {
		res, body := e.do("GET", "/api/guests?q="+q, nil, nil)
		if res.StatusCode != 200 || len(decode[[]Guest](t, body)) != 1 {
			t.Fatalf("search %q: %s", q, body)
		}
	}
	_, body = e.do("GET", "/api/guests?q=zzz", nil, nil)
	if len(decode[[]Guest](t, body)) != 0 {
		t.Fatalf("search zzz: %s", body)
	}
}

func TestCreateValidation(t *testing.T) {
	e := setup(t)
	cases := []map[string]any{
		{"name": "A", "phone": "12345"},
		{"name": "A", "phone": "9876543210", "idType": "pan"},
		{"name": "A", "phone": "9876543210", "gstin": "BADGSTIN"},
		{"name": "A", "phone": "9876543210", "email": "not-an-email"},
		{"name": "", "phone": "9876543210"},
	}
	for _, c := range cases {
		if code, body := e.jsonReq("POST", "/api/guests", "key-invalid1", c); code != http.StatusBadRequest {
			t.Fatalf("%v: want 400, got %d %s", c, code, body)
		}
	}
	if code, _ := e.jsonReq("POST", "/api/guests", "", map[string]any{"name": "A", "phone": "9876543210"}); code != 400 {
		t.Fatalf("missing Idempotency-Key: want 400, got %d", code)
	}
}

func TestAadhaarMaskingAndPatch(t *testing.T) {
	e := setup(t)
	code, body := e.jsonReq("POST", "/api/guests", "key-aadhaar1", map[string]any{
		"name": "Ravi", "phone": "9123456789", "idType": "aadhaar", "idNumber": "2345 6789 0123"})
	g := decode[Guest](t, body)
	if code != 201 || g.IDNumber != "XXXX XXXX 0123" {
		t.Fatalf("create: %d %s", code, body)
	}
	var stored string
	e.st.DB.QueryRow(`SELECT id_number FROM guests WHERE id = ?`, g.ID).Scan(&stored)
	if stored != "XXXX XXXX 0123" {
		t.Fatalf("full Aadhaar stored: %q", stored)
	}

	path := "/api/guests/" + itoa(g.ID)
	code, body = e.jsonReq("PATCH", path, "", map[string]any{"idNumber": "234567890999"})
	if code != 200 || decode[Guest](t, body).IDNumber != "XXXX XXXX 0999" {
		t.Fatalf("patch aadhaar: %d %s", code, body)
	}
	if code, _ = e.jsonReq("PATCH", path, "", map[string]any{"idNumber": "12345"}); code != 400 {
		t.Fatalf("bad aadhaar: want 400, got %d", code)
	}
	code, body = e.jsonReq("PATCH", path, "", map[string]any{"idType": "passport", "idNumber": "j1234567", "address": "Meerut"})
	g = decode[Guest](t, body)
	if code != 200 || g.IDNumber != "J1234567" || g.Address != "Meerut" || g.Name != "Ravi" {
		t.Fatalf("patch passport: %d %s", code, body)
	}
	if code, _ = e.jsonReq("PATCH", path, "", map[string]any{"phone": "abc"}); code != 400 {
		t.Fatalf("bad phone patch: want 400, got %d", code)
	}
	// Phone collision with another guest -> 409.
	e.jsonReq("POST", "/api/guests", "key-other111", map[string]any{"name": "Other", "phone": "9000000001"})
	if code, _ = e.jsonReq("PATCH", path, "", map[string]any{"phone": "9000000001"}); code != 409 {
		t.Fatalf("phone conflict: want 409, got %d", code)
	}
}

func TestDetailWithStays(t *testing.T) {
	e := setup(t)
	_, body := e.jsonReq("POST", "/api/guests", "key-stays111", map[string]any{"name": "Meera", "phone": "9811111111"})
	g := decode[Guest](t, body)
	e.st.DB.Exec(`INSERT INTO stays(room_id, guest_id, tariff_paise, status, checked_in_at, checked_out_at) VALUES (1, ?, 350000, 'closed', '2026-01-01T06:00:00Z', '2026-01-02T05:00:00Z')`, g.ID)
	e.st.DB.Exec(`INSERT INTO stays(room_id, guest_id, tariff_paise, checked_in_at) VALUES (2, ?, 350000, '2026-03-01T06:00:00Z')`, g.ID)
	res, body := e.do("GET", "/api/guests/"+itoa(g.ID), nil, nil)
	d := decode[GuestDetail](t, body)
	if res.StatusCode != 200 || len(d.Stays) != 2 || d.Stays[0].RoomNumber != "102" || d.Stays[0].GuestName != "Meera" || d.Stays[1].CheckedOutAt == nil {
		t.Fatalf("detail: %s", body)
	}
	if res, _ := e.do("GET", "/api/guests/99999", nil, nil); res.StatusCode != 404 {
		t.Fatalf("missing guest: want 404, got %d", res.StatusCode)
	}
}

func TestKYCRoundTrip(t *testing.T) {
	e := setup(t)
	_, body := e.jsonReq("POST", "/api/guests", "key-kyc11111", map[string]any{"name": "Kiran", "phone": "9822222222"})
	g := decode[Guest](t, body)
	path := "/api/guests/" + itoa(g.ID) + "/kyc"

	if res, _ := e.do("GET", path, nil, nil); res.StatusCode != 404 {
		t.Fatalf("no image yet: want 404, got %d", res.StatusCode)
	}

	img := tinyPNG(t)
	for i := 0; i < 2; i++ { // second upload overwrites (idempotent)
		rd, ct := multipartImage(t, img)
		res, body := e.do("POST", path, rd, map[string]string{"Content-Type": ct})
		if res.StatusCode != 200 || !decode[Guest](t, body).HasIDImage || strings.Contains(string(body), "guest-") {
			t.Fatalf("upload: %d %s", res.StatusCode, body)
		}
	}
	if _, err := os.Stat(filepath.Join(e.dataDir, "kyc", "guest-"+itoa(g.ID)+".png")); err != nil {
		t.Fatal(err)
	}
	res, got := e.do("GET", path, nil, nil)
	if res.StatusCode != 200 || !bytes.Equal(got, img) || res.Header.Get("Content-Type") != "image/png" || res.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("download: %d %v", res.StatusCode, res.Header)
	}

	// Non-image content is rejected even when named .png.
	rd, ct := multipartImage(t, []byte("%PDF-1.4 definitely not an image"))
	if res, body := e.do("POST", path, rd, map[string]string{"Content-Type": ct}); res.StatusCode != 400 {
		t.Fatalf("non-image: want 400, got %d %s", res.StatusCode, body)
	}
	// Too large.
	big := append(append([]byte{}, img...), make([]byte, MaxImageBytes)...)
	rd, ct = multipartImage(t, big)
	if res, _ := e.do("POST", path, rd, map[string]string{"Content-Type": ct}); res.StatusCode != 400 {
		t.Fatalf("too large: want 400, got %d", res.StatusCode)
	}

	// OCR endpoint (noop provider): 200 with empty fields.
	rd, ct = multipartImage(t, img)
	res, body = e.do("POST", "/api/kyc/ocr", rd, map[string]string{"Content-Type": ct})
	if res.StatusCode != 200 || decode[OcrResult](t, body) != (OcrResult{}) {
		t.Fatalf("ocr: %d %s", res.StatusCode, body)
	}

	// Kitchen staff cannot read KYC images.
	tok, _, _ := auth.New(e.st).Login(context.Background(), 3, "3333")
	e.token = tok
	if res, _ := e.do("GET", path, nil, nil); res.StatusCode != 403 {
		t.Fatalf("kitchen: want 403, got %d", res.StatusCode)
	}
}

func TestParseIDText(t *testing.T) {
	cases := []struct {
		text, kind, number string
	}{
		{"GOVERNMENT OF INDIA\nAsha Rao\nDOB: 01/01/1990\n2345 6789 1234\nMera Aadhaar", "aadhaar", "XXXX XXXX 1234"},
		{"aadhaar no 987654321098", "aadhaar", "XXXX XXXX 1098"},
		{"INCOME TAX DEPARTMENT\nPermanent Account Number\nabcde1234f", "pan", "ABCDE1234F"},
		{"REPUBLIC OF INDIA Passport No. J8369854", "passport", "J8369854"},
		{"ELECTION COMMISSION OF INDIA\nABC1234567", "voter", "ABC1234567"},
		{"DL No UP14 20110012345", "dl", "UP14 20110012345"},
	}
	for _, c := range cases {
		m, ok := ParseIDText(c.text)
		if !ok || m.Kind != c.kind || m.Number != c.number {
			t.Errorf("%q: got %+v ok=%v, want %s %s", c.text, m, ok, c.kind, c.number)
		}
	}
	for _, s := range []string{"", "hello world", "1234 5678 9012" /* starts with 1: not Aadhaar */, "12345678901234567"} {
		if m, ok := ParseIDText(s); ok {
			t.Errorf("%q: unexpected match %+v", s, m)
		}
	}
}

func TestEnrichOCRMasksAadhaar(t *testing.T) {
	r := enrichOCR(OcrResult{RawText: "Name X\n2345 6789 1234"})
	if r.IDType != "aadhaar" || r.IDNumber != "XXXX XXXX 1234" || strings.Contains(r.RawText, "2345") {
		t.Fatalf("%+v", r)
	}
	r = enrichOCR(OcrResult{IDType: "aadhaar", IDNumber: "234567891234"})
	if r.IDNumber != "XXXX XXXX 1234" {
		t.Fatalf("%+v", r)
	}
	r = enrichOCR(OcrResult{RawText: "PAN ABCDE1234F"}) // PAN is not a stay ID type
	if r.IDType != "" || r.IDNumber != "" {
		t.Fatalf("%+v", r)
	}
}

func TestMaskAadhaar(t *testing.T) {
	for in, want := range map[string]string{"234567890123": "XXXX XXXX 0123", "2345-6789-0123": "XXXX XXXX 0123", "XXXX XXXX 0123": "XXXX XXXX 0123"} {
		if got, ok := MaskAadhaar(in); !ok || got != want {
			t.Errorf("%q -> %q %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "12345", "23456789012a", "2345678901234"} {
		if _, ok := MaskAadhaar(in); ok {
			t.Errorf("%q accepted", in)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
