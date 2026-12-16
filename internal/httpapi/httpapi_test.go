package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
)

func errorOf(t *testing.T, err error) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	WriteError(w, err)
	var body errorBody
	if e := json.Unmarshal(w.Body.Bytes(), &body); e != nil {
		t.Fatal(e)
	}
	return w.Code, body.Error
}

func TestWriteErrorMessages(t *testing.T) {
	cases := []struct {
		err    error
		status int
		msg    string
	}{
		{errors.Join(domain.ErrUnauthorized, errors.New("wrong PIN")), 401, "wrong PIN"},
		{errors.Join(domain.ErrInvalid, errors.New("Aadhaar number must be 12 digits")), 400, "Aadhaar number must be 12 digits"},
		{fmt.Errorf("%w: room 101 is already booked", domain.ErrConflict), 409, "room 101 is already booked"},
		{domain.ErrNotFound, 404, "not found"},
		{errors.New("disk on fire"), 500, "internal error"},
	}
	for _, c := range cases {
		status, msg := errorOf(t, c.err)
		if status != c.status || msg != c.msg || strings.Contains(msg, "\n") {
			t.Errorf("%v: got %d %q, want %d %q", c.err, status, msg, c.status, c.msg)
		}
	}
}

func TestDecodeJSONMessages(t *testing.T) {
	var in struct {
		PIN string `json:"pin"`
	}
	cases := map[string]string{
		`{"pin":1111}`:   `field "pin" must be a string`,
		`{"pin":`:        "request body is not valid JSON",
		``:               "request body is empty",
		`{"extra":true}`: `unknown field "extra"`,
	}
	for body, want := range cases {
		r := httptest.NewRequest("POST", "/", strings.NewReader(body))
		err := DecodeJSON(r, &in)
		if !errors.Is(err, domain.ErrInvalid) {
			t.Fatalf("%s: not ErrInvalid: %v", body, err)
		}
		if _, msg := errorOf(t, err); msg != want {
			t.Errorf("%s: got %q, want %q", body, msg, want)
		}
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:5555"
	r.Header.Set("True-Client-IP", "203.0.113.7")
	if got := ClientIP(r, ""); got != "10.0.0.1" {
		t.Errorf("no trusted header: %s", got)
	}
	if got := ClientIP(r, "True-Client-IP"); got != "203.0.113.7" {
		t.Errorf("trusted header: %s", got)
	}
	r.Header.Del("True-Client-IP")
	if got := ClientIP(r, "True-Client-IP"); got != "10.0.0.1" {
		t.Errorf("header missing: %s", got)
	}
}

type fakeAuth struct{}

func (fakeAuth) StaffForToken(_ context.Context, token string) (domain.Staff, error) {
	if token == "good" {
		return domain.Staff{ID: 1, Role: domain.RoleOwner}, nil
	}
	return domain.Staff{}, domain.ErrUnauthorized
}

func TestURLTokenOnlyWhereAllowed(t *testing.T) {
	r := &Router{Mux: http.NewServeMux(), Auth: fakeAuth{}}
	ok := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	r.Staff("GET /api/rooms", ok)
	r.StaffURLToken("GET /api/live", ok)
	h := SecurityHeaders(r.Mux)
	get := func(path, auth string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("GET", path, nil)
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}
	if c := get("/api/rooms?token=good", "").Code; c != 401 {
		t.Errorf("URL token on a header-only route: %d", c)
	}
	if c := get("/api/rooms", "good").Code; c != 200 {
		t.Errorf("header token: %d", c)
	}
	w := get("/api/live?token=good", "")
	if w.Code != 200 || w.Header().Get("X-Content-Type-Options") != "nosniff" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("URL token route: %d %v", w.Code, w.Header())
	}
}
