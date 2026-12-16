package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/config"
	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
	"github.com/kiwileaf/pandawan-hms/internal/modules/auth"
	"github.com/kiwileaf/pandawan-hms/internal/modules/folio"
	"github.com/kiwileaf/pandawan-hms/internal/seed"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type recPub struct {
	mu  sync.Mutex
	evs []events.Event
}

func (p *recPub) Publish(e events.Event) { p.mu.Lock(); p.evs = append(p.evs, e); p.mu.Unlock() }

func (p *recPub) types() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := []string{}
	for _, e := range p.evs {
		out = append(out, e.Type)
	}
	return out
}

type harness struct {
	t      *testing.T
	st     *store.Store
	mod    *Module
	pub    *recPub
	mux    *http.ServeMux
	owner  string
	desk   string
	nowIST time.Time
}

// 14 Dec 2026, 10:00 IST
var testNow = time.Date(2026, 12, 14, 10, 0, 0, 0, ist)

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := seed.Run(ctx, st); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.New(st)
	r := &httpapi.Router{Mux: http.NewServeMux(), Auth: authSvc}
	pub := &recPub{}
	cfg := config.Config{HotelName: "The Pandawan Resort", HotelGSTIN: "09AAAAA0000A1Z5", HotelAddress: "Hastinapur, UP", StateCode: "09"}
	mod := NewModule(modules.Deps{Store: st, Events: pub, Config: cfg})
	h := &harness{t: t, st: st, mod: mod, pub: pub, mux: r.Mux, nowIST: testNow}
	mod.svc.now = func() time.Time { return h.nowIST }
	mod.Register(r)
	login := func(id int64, pin string) string {
		tok, _, err := authSvc.Login(ctx, id, pin)
		if err != nil {
			t.Fatal(err)
		}
		return tok
	}
	h.owner, h.desk = login(1, "1111"), login(2, "2222")
	return h
}

func (h *harness) do(method, path, token, key string, body any) (int, []byte) {
	h.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rd)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	h.mux.ServeHTTP(w, req)
	return w.Code, w.Body.Bytes()
}

func (h *harness) decode(b []byte, v any) {
	h.t.Helper()
	if err := json.Unmarshal(b, v); err != nil {
		h.t.Fatalf("decode %s: %v", b, err)
	}
}

func (h *harness) exec(q string, args ...any) int64 {
	h.t.Helper()
	res, err := h.st.DB.Exec(q, args...)
	if err != nil {
		h.t.Fatalf("%s: %v", q, err)
	}
	id, _ := res.LastInsertId()
	return id
}

func (h *harness) scalar(q string, args ...any) string {
	h.t.Helper()
	var s string
	if err := h.st.DB.QueryRow(q, args...).Scan(&s); err != nil {
		h.t.Fatalf("%s: %v", q, err)
	}
	return s
}

// checkIn creates an active stay in a seeded room (room 1 = 101 Deluxe ₹3,500).
func (h *harness) checkIn(roomID int64, checkedIn time.Time, withReservation bool) int64 {
	g := h.exec(`INSERT INTO guests(name, phone, gstin, created_at) VALUES ('Asha Verma','9876543210','',?)`, store.Now())
	var resID any
	if withReservation {
		resID = h.exec(`INSERT INTO reservations(guest_id, room_id, room_type, check_in_date, check_out_date, status, created_at)
			VALUES (?,?,'Deluxe','2026-12-11','2026-12-14','checked_in',?)`, g, roomID, store.Now())
	}
	h.exec(`UPDATE rooms SET status='occupied' WHERE id=?`, roomID)
	return h.exec(`INSERT INTO stays(room_id, guest_id, reservation_id, tariff_paise, checked_in_at)
		SELECT id, ?, ?, tariff_paise, ? FROM rooms WHERE id = ?`, g, resID, utcStamp(checkedIn), roomID)
}

func TestCheckoutHappyPathAndRepeat(t *testing.T) {
	h := newHarness(t)
	stay := h.checkIn(1, time.Date(2026, 12, 11, 12, 0, 0, 0, ist), true)

	code, body := h.do("POST", "/api/stays/1/charges", h.desk, "charge-key-1",
		map[string]any{"kind": "service", "description": "Laundry", "amountPaise": 500_00})
	if code != http.StatusCreated {
		t.Fatalf("charge: %d %s", code, body)
	}
	code, body = h.do("POST", "/api/stays/1/checkout", h.desk, "", map[string]any{"paymentMode": "upi"})
	if code != http.StatusCreated {
		t.Fatalf("checkout: %d %s", code, body)
	}
	var inv Invoice
	h.decode(body, &inv)
	if inv.Number != "PR/2026-27/0001" || inv.StayID == nil || *inv.StayID != stay || inv.BillToName != "Asha Verma" {
		t.Fatalf("invoice header: %+v", inv.InvoiceSummary)
	}
	rooms := 0
	for _, l := range inv.Lines {
		if l.Kind == domain.FolioRoom {
			rooms++
		}
	}
	if rooms != 3 || len(inv.Lines) != 4 {
		t.Fatalf("want 3 nights + 1 charge, got %+v", inv.Lines)
	}
	if inv.Lines[1].Ref != "room:1:2026-12-11" || inv.Lines[1].Description != "Room 101 (Deluxe) — night of 11 Dec 2026" {
		t.Fatalf("night line: %+v", inv.Lines[1])
	}
	// 3 × ₹3,500 @5% = 10,500 + 525; ₹500 @18% = 500 + 90
	if inv.SubtotalPaise != 11000_00 || inv.CGSTPaise != 307_50 || inv.SGSTPaise != 307_50 || inv.TotalPaise != 11615_00 {
		t.Fatalf("totals: %+v", inv)
	}
	if len(inv.Slabs) != 2 {
		t.Fatalf("slabs: %+v", inv.Slabs)
	}
	if s := h.scalar(`SELECT status FROM stays WHERE id=?`, stay); s != "closed" {
		t.Fatalf("stay %s", s)
	}
	if s := h.scalar(`SELECT status FROM rooms WHERE id=1`); s != "dirty" {
		t.Fatalf("room %s", s)
	}
	if s := h.scalar(`SELECT status FROM reservations WHERE id=1`); s != "checked_out" {
		t.Fatalf("reservation %s", s)
	}
	if s := h.scalar(`SELECT type || ':' || status || ':' || room_id FROM service_requests WHERE idempotency_key='checkout:1'`); s != "checkout_clean:open:1" {
		t.Fatalf("request %s", s)
	}
	if got := strings.Join(h.pub.types(), ","); got != "stay.checked_out,room.status,request.created" {
		t.Fatalf("events %s", got)
	}

	// Repeat: same invoice, no new lines, no new events.
	code, body = h.do("POST", "/api/stays/1/checkout", h.desk, "", map[string]any{"paymentMode": "cash"})
	var again Invoice
	h.decode(body, &again)
	if code != http.StatusOK || again.ID != inv.ID || again.PaymentMode != "upi" {
		t.Fatalf("repeat: %d %+v", code, again.InvoiceSummary)
	}
	if n := h.scalar(`SELECT COUNT(*) FROM folio_lines WHERE stay_id=?`, stay); n != "4" {
		t.Fatalf("lines after repeat %s", n)
	}
	if len(h.pub.types()) != 3 {
		t.Fatalf("repeat published events: %v", h.pub.types())
	}

	// Next checkout gets the next gapless number; GSTIN validated.
	h.checkIn(2, testNow, false)
	code, _ = h.do("POST", "/api/stays/2/checkout", h.desk, "", map[string]any{"paymentMode": "cash", "billToName": "Acme", "billToGstin": "bad"})
	if code != http.StatusBadRequest {
		t.Fatalf("bad gstin: %d", code)
	}
	code, _ = h.do("POST", "/api/stays/2/checkout", h.desk, "", map[string]any{"paymentMode": "cheque"})
	if code != http.StatusBadRequest {
		t.Fatalf("bad payment mode: %d", code)
	}
	code, body = h.do("POST", "/api/stays/2/checkout", h.desk, "", map[string]any{"paymentMode": "card", "billToName": "Acme Pvt Ltd", "billToGstin": "09abcde1234f1z5"})
	var inv2 Invoice
	h.decode(body, &inv2)
	if code != http.StatusCreated || inv2.Number != "PR/2026-27/0002" || inv2.BillToGSTIN != "09ABCDE1234F1Z5" || len(inv2.Lines) != 1 {
		t.Fatalf("second checkout: %d %s", code, body)
	}

	// List (today), get, printable HTML via ?token=.
	code, body = h.do("GET", "/api/invoices", h.desk, "", nil)
	var list []InvoiceSummary
	h.decode(body, &list)
	if code != http.StatusOK || len(list) != 2 {
		t.Fatalf("list: %d %s", code, body)
	}
	code, body = h.do("GET", "/api/invoices?from=2026-12-01&to=2026-12-13", h.desk, "", nil)
	if code != http.StatusOK || string(bytes.TrimSpace(body)) != "[]" {
		t.Fatalf("list past range: %d %s", code, body)
	}
	code, _ = h.do("GET", "/api/invoices/1", h.desk, "", nil)
	if code != http.StatusOK {
		t.Fatalf("get: %d", code)
	}
	code, body = h.do("GET", "/api/invoices/1/html?token="+h.desk, "", "", nil)
	page := string(body)
	for _, want := range []string{"TAX INVOICE", "PR/2026-27/0001", "Uttar Pradesh (09)", "11,615.00",
		"Rupees Eleven Thousand Six Hundred Fifteen Only", "UPI", "computer-generated invoice", "996311"} {
		if !strings.Contains(page, want) {
			t.Errorf("html missing %q", want)
		}
	}
	if code != http.StatusOK {
		t.Fatalf("html: %d", code)
	}
	if code, _ = h.do("GET", "/api/invoices/1/html", "", "", nil); code != http.StatusUnauthorized {
		t.Fatalf("html without token: %d", code)
	}
}

func TestCheckoutBlockedByPendingOrder(t *testing.T) {
	h := newHarness(t)
	stay := h.checkIn(1, testNow, false)
	order := h.exec(`INSERT INTO orders(idempotency_key, source, room_id, stay_id, status, total_paise, created_at, updated_at)
		VALUES ('ord-key-1','room',1,?,'preparing',40000,?,?)`, stay, store.Now(), store.Now())
	code, body := h.do("POST", "/api/stays/1/checkout", h.desk, "", map[string]any{"paymentMode": "cash"})
	if code != http.StatusConflict || !strings.Contains(string(body), "pending kitchen orders") {
		t.Fatalf("want 409, got %d %s", code, body)
	}
	if n := h.scalar(`SELECT COUNT(*) FROM invoices`); n != "0" {
		t.Fatal("invoice created despite pending order")
	}
	if n := h.scalar(`SELECT COUNT(*) FROM folio_lines`); n != "0" {
		t.Fatal("room nights posted despite rollback")
	}
	h.exec(`UPDATE orders SET status='delivered' WHERE id=?`, order)
	if code, body = h.do("POST", "/api/stays/1/checkout", h.desk, "", map[string]any{"paymentMode": "cash"}); code != http.StatusCreated {
		t.Fatalf("after delivery: %d %s", code, body)
	}
}

func TestDiscountCapAndAudit(t *testing.T) {
	h := newHarness(t)
	h.checkIn(1, testNow, false) // 1 night so far: ₹3,500 projected room charge

	code, _ := h.do("POST", "/api/stays/1/discount", h.desk, "disc-key-1", map[string]any{"amountPaise": 4000_00, "reason": "Loyal guest"})
	if code != http.StatusBadRequest {
		t.Fatalf("over cap: %d", code)
	}
	code, _ = h.do("POST", "/api/stays/1/discount", h.desk, "disc-key-1", map[string]any{"amountPaise": 1000_00})
	if code != http.StatusBadRequest {
		t.Fatalf("missing reason: %d", code)
	}
	code, body := h.do("POST", "/api/stays/1/discount", h.desk, "disc-key-1", map[string]any{"amountPaise": 1000_00, "reason": "Loyal guest"})
	var line domain.FolioLine
	h.decode(body, &line)
	if code != http.StatusCreated || line.AmountPaise != -1000_00 || line.GSTRateBP != 500 || line.Kind != domain.FolioDiscount || line.Ref != "discount:disc-key-1" {
		t.Fatalf("discount: %d %s", code, body)
	}
	code, body = h.do("POST", "/api/stays/1/discount", h.desk, "disc-key-1", map[string]any{"amountPaise": 1000_00, "reason": "Loyal guest"})
	var again domain.FolioLine
	h.decode(body, &again)
	if code != http.StatusOK || again.ID != line.ID {
		t.Fatalf("repeat: %d %s", code, body)
	}
	// Remaining room+service is ₹2,500.
	if code, _ = h.do("POST", "/api/stays/1/discount", h.desk, "disc-key-2", map[string]any{"amountPaise": 2600_00, "reason": "x"}); code != http.StatusBadRequest {
		t.Fatalf("second over cap: %d", code)
	}
	if n := h.scalar(`SELECT COUNT(*) FROM audit_log WHERE action='discount.add'`); n != "1" {
		t.Fatalf("audit rows %s", n)
	}
	if d := h.scalar(`SELECT json_extract(detail,'$.reason') || '|' || json_extract(detail,'$.line.amountPaise') FROM audit_log WHERE action='discount.add'`); d != "Loyal guest|-100000" {
		t.Fatalf("audit detail %s", d)
	}
	// Closed stay: charges rejected with 409.
	h.do("POST", "/api/stays/1/checkout", h.desk, "", map[string]any{"paymentMode": "cash"})
	code, _ = h.do("POST", "/api/stays/1/charges", h.desk, "charge-key-9", map[string]any{"kind": "service", "description": "Late", "amountPaise": 100})
	if code != http.StatusConflict {
		t.Fatalf("charge on closed stay: %d", code)
	}
	if code, _ = h.do("POST", "/api/stays/1/charges", h.desk, "short", map[string]any{"kind": "service", "description": "x", "amountPaise": 100}); code != http.StatusBadRequest {
		t.Fatalf("short key: %d", code)
	}
}

func TestDeleteLineOwnerOnly(t *testing.T) {
	h := newHarness(t)
	stay := h.checkIn(1, testNow, false)
	if _, err := folio.Post(context.Background(), h.st.DB, folio.Line{StayID: stay, Ref: "order:77", Kind: domain.FolioFood, Description: "Food", AmountPaise: 300_00}, 3500_00); err != nil {
		t.Fatal(err)
	}
	if code, _ := h.do("DELETE", "/api/folio-lines/1", h.desk, "", nil); code != http.StatusForbidden {
		t.Fatalf("frontdesk delete: %d", code)
	}
	code, body := h.do("DELETE", "/api/folio-lines/1", h.owner, "", nil)
	if code != http.StatusOK {
		t.Fatalf("owner delete: %d %s", code, body)
	}
	if d := h.scalar(`SELECT json_extract(detail,'$.line.ref') FROM audit_log WHERE action='folio.delete'`); d != "order:77" {
		t.Fatalf("audit %s", d)
	}
	if code, _ = h.do("DELETE", "/api/folio-lines/1", h.owner, "", nil); code != http.StatusNotFound {
		t.Fatalf("repeat delete: %d", code)
	}
	h.do("POST", "/api/stays/1/checkout", h.desk, "", map[string]any{"paymentMode": "cash"})
	roomLine := h.scalar(`SELECT id FROM folio_lines WHERE kind='room'`)
	if code, _ = h.do("DELETE", "/api/folio-lines/"+roomLine, h.owner, "", nil); code != http.StatusConflict {
		t.Fatalf("delete on closed stay: %d", code)
	}
}

func TestBanquetInvoiceIdempotent(t *testing.T) {
	h := newHarness(t)
	nb := map[string]any{"customerName": "Sharma Family", "customerPhone": "+91 98765 43210", "customerGstin": "",
		"eventDate": "2026-12-20", "hallPaise": 20000_00, "plates": 150, "perPlatePaise": 450_00, "extrasPaise": 0}
	code, body := h.do("POST", "/api/banquets", h.desk, "banquet-key-1", nb)
	var b Banquet
	h.decode(body, &b)
	if code != http.StatusCreated || b.CustomerPhone != "9876543210" || b.Status != "booked" {
		t.Fatalf("create: %d %s", code, body)
	}
	code, body = h.do("POST", "/api/banquets", h.desk, "banquet-key-1", nb)
	var b2 Banquet
	h.decode(body, &b2)
	if code != http.StatusOK || b2.ID != b.ID {
		t.Fatalf("repeat create: %d %s", code, body)
	}
	bad := map[string]any{"customerName": "X", "customerPhone": "123", "eventDate": "2026-12-20", "hallPaise": 1}
	if code, _ = h.do("POST", "/api/banquets", h.desk, "banquet-key-2", bad); code != http.StatusBadRequest {
		t.Fatalf("bad phone: %d", code)
	}
	zero := map[string]any{"customerName": "X", "customerPhone": "9876543210", "eventDate": "2026-12-20"}
	if code, _ = h.do("POST", "/api/banquets", h.desk, "banquet-key-3", zero); code != http.StatusBadRequest {
		t.Fatalf("zero total: %d", code)
	}

	code, body = h.do("POST", "/api/banquets/1/invoice", h.desk, "", map[string]any{"paymentMode": "bank"})
	var inv Invoice
	h.decode(body, &inv)
	if code != http.StatusCreated || inv.Number != "PR/2026-27/0001" || len(inv.Lines) != 2 || inv.BanquetID == nil {
		t.Fatalf("invoice: %d %s", code, body)
	}
	if inv.Lines[1].Description != "150 plates × ₹450" || inv.Lines[1].GSTRateBP != 1800 || inv.Lines[1].HSNSAC != "996334" {
		t.Fatalf("plates line: %+v", inv.Lines[1])
	}
	// ₹87,500 @18% = 15,750 tax
	if inv.SubtotalPaise != 87500_00 || inv.TotalPaise != 103250_00 {
		t.Fatalf("totals: %+v", inv)
	}
	code, body = h.do("POST", "/api/banquets/1/invoice", h.desk, "", map[string]any{"paymentMode": "cash"})
	var again Invoice
	h.decode(body, &again)
	if code != http.StatusOK || again.ID != inv.ID {
		t.Fatalf("repeat invoice: %d %s", code, body)
	}
	if n := h.scalar(`SELECT COUNT(*) FROM invoices`); n != "1" {
		t.Fatalf("invoices %s", n)
	}
	code, body = h.do("GET", "/api/banquets", h.desk, "", nil)
	var list []Banquet
	h.decode(body, &list)
	if code != http.StatusOK || len(list) != 1 || list[0].Status != "billed" || list[0].InvoiceID == nil || *list[0].InvoiceID != inv.ID {
		t.Fatalf("list: %d %s", code, body)
	}

	// A cancelled banquet can't be billed (CAS booked→billed fails).
	h.do("POST", "/api/banquets", h.desk, "banquet-key-4", nb)
	h.exec(`UPDATE banquets SET status='cancelled' WHERE id=2`)
	if code, _ = h.do("POST", "/api/banquets/2/invoice", h.desk, "", map[string]any{"paymentMode": "cash"}); code != http.StatusConflict {
		t.Fatalf("cancelled banquet: %d", code)
	}
}

func TestInvoiceNumberFYBoundary(t *testing.T) {
	h := newHarness(t)
	nb := map[string]any{"customerName": "A", "customerPhone": "9876543210", "eventDate": "2027-03-31", "hallPaise": 1000_00}
	h.do("POST", "/api/banquets", h.desk, "banquet-fy-1", nb)
	h.do("POST", "/api/banquets", h.desk, "banquet-fy-2", nb)

	h.nowIST = time.Date(2027, 3, 31, 23, 59, 0, 0, ist)
	_, body := h.do("POST", "/api/banquets/1/invoice", h.desk, "", map[string]any{"paymentMode": "cash"})
	var a Invoice
	h.decode(body, &a)
	// 1 Apr 02:00 IST is still 31 Mar in UTC: FY must follow IST.
	h.nowIST = time.Date(2027, 4, 1, 2, 0, 0, 0, ist)
	_, body = h.do("POST", "/api/banquets/2/invoice", h.desk, "", map[string]any{"paymentMode": "cash"})
	var b Invoice
	h.decode(body, &b)
	if a.Number != "PR/2026-27/0001" || b.Number != "PR/2027-28/0001" {
		t.Fatalf("numbers %q %q", a.Number, b.Number)
	}
}

func TestFinancialYear(t *testing.T) {
	cases := map[time.Time]string{
		time.Date(2027, 3, 31, 23, 59, 59, 0, ist):     "2026-27",
		time.Date(2027, 4, 1, 0, 0, 0, 0, ist):         "2027-28",
		time.Date(2027, 3, 31, 18, 30, 0, 0, time.UTC): "2027-28", // = 1 Apr 00:00 IST
		time.Date(2026, 12, 14, 10, 0, 0, 0, ist):      "2026-27",
		time.Date(2099, 6, 1, 0, 0, 0, 0, ist):         "2099-00",
	}
	for in, want := range cases {
		if got := financialYear(in); got != want {
			t.Errorf("financialYear(%v) = %s, want %s", in, got, want)
		}
	}
}

func TestStayNights(t *testing.T) {
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, ist)
	if n := stayNights(time.Date(2026, 12, 14, 8, 0, 0, 0, ist), now); len(n) != 1 || n[0].Format(isoDate) != "2026-12-14" {
		t.Errorf("same day: %v", n)
	}
	// 23:00 IST on 13 Dec is 17:30 UTC: still the 13th's night.
	if n := stayNights(time.Date(2026, 12, 13, 17, 30, 0, 0, time.UTC), now); len(n) != 1 || n[0].Format(isoDate) != "2026-12-13" {
		t.Errorf("late check-in: %v", n)
	}
	if n := stayNights(time.Date(2026, 12, 10, 14, 0, 0, 0, ist), now); len(n) != 4 {
		t.Errorf("4 nights: %v", n)
	}
}

func TestAmountInWords(t *testing.T) {
	cases := map[domain.Paise]string{
		0:                 "Rupees Zero Only",
		50:                "Rupees Zero and Fifty Paise Only",
		1_00:              "Rupees One Only",
		1234050:           "Rupees Twelve Thousand Three Hundred Forty and Fifty Paise Only",
		11615_00:          "Rupees Eleven Thousand Six Hundred Fifteen Only",
		1_00_000_00:       "Rupees One Lakh Only",
		12_34_567_89:      "Rupees Twelve Lakh Thirty Four Thousand Five Hundred Sixty Seven and Eighty Nine Paise Only",
		1_00_00_000_00:    "Rupees One Crore Only",
		1_23_45_67_890_05: "Rupees One Hundred Twenty Three Crore Forty Five Lakh Sixty Seven Thousand Eight Hundred Ninety and Five Paise Only",
		101_00:            "Rupees One Hundred One Only",
		90_00:             "Rupees Ninety Only",
	}
	for in, want := range cases {
		if got := AmountInWords(in); got != want {
			t.Errorf("AmountInWords(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestFormatINR(t *testing.T) {
	cases := map[domain.Paise]string{0: "0.00", 5: "0.05", 999_99: "999.99", 1000_00: "1,000.00",
		12_34_567_89: "12,34,567.89", 1_23_45_678_00: "1,23,45,678.00", -1500_50: "-1,500.50"}
	for in, want := range cases {
		if got := formatINR(in); got != want {
			t.Errorf("formatINR(%d) = %q, want %q", in, got, want)
		}
	}
	if formatRupees(450_00) != "450" || formatRate(500) != "5%" || formatRate(250) != "2.5%" {
		t.Error("formatRupees/formatRate")
	}
}

// Before checkout the folio shows the room nights checkout will post, and its
// totals match the invoice even with a discount (which used to be clamped away).
func TestFolioViewIncludesPendingNights(t *testing.T) {
	h := newHarness(t)
	h.checkIn(1, time.Date(2026, 12, 12, 12, 0, 0, 0, ist), false) // 2 nights by testNow
	h.do("POST", "/api/stays/1/charges", h.desk, "charge-key-1", map[string]any{"kind": "service", "description": "Laundry", "amountPaise": 450_50})
	h.do("POST", "/api/stays/1/discount", h.desk, "disc-key-1", map[string]any{"amountPaise": 500_00, "reason": "Loyal guest"})

	code, body := h.do("GET", "/api/stays/1/folio", h.desk, "", nil)
	var view FolioView
	h.decode(body, &view)
	if code != http.StatusOK || len(view.Lines) != 2 || len(view.PendingLines) != 2 {
		t.Fatalf("folio: %d %s", code, body)
	}
	var sum int64
	for _, l := range append(view.Lines, view.PendingLines...) {
		sum += l.AmountPaise
	}
	if want := int64(2*3500_00 + 450_50 - 500_00); sum != want || view.Totals.SubtotalPaise != want {
		t.Fatalf("lines sum %d, subtotal %d, want %d", sum, view.Totals.SubtotalPaise, want)
	}
	code, body = h.do("POST", "/api/stays/1/checkout", h.desk, "", map[string]any{"paymentMode": "cash"})
	var inv Invoice
	h.decode(body, &inv)
	if code != http.StatusCreated || inv.TotalPaise != view.Totals.TotalPaise {
		t.Fatalf("invoice total %d != folio total %d (%s)", inv.TotalPaise, view.Totals.TotalPaise, body)
	}
	// Closed stay: nothing pending.
	h.do("GET", "/api/stays/1/folio", h.desk, "", nil)
	_, body = h.do("GET", "/api/stays/1/folio", h.desk, "", nil)
	h.decode(body, &view)
	if len(view.PendingLines) != 0 {
		t.Fatalf("closed stay pending lines: %s", body)
	}
}

// A deleted charge can't come back through a late retry of the same request.
func TestDeletedChargeNotRepostedOnRetry(t *testing.T) {
	h := newHarness(t)
	h.checkIn(1, testNow, false)
	charge := map[string]any{"kind": "service", "description": "Pickup", "amountPaise": 1200_00}
	code, body := h.do("POST", "/api/stays/1/charges", h.desk, "charge-key-7", charge)
	var line domain.FolioLine
	h.decode(body, &line)
	if code != http.StatusCreated {
		t.Fatalf("charge: %d %s", code, body)
	}
	if code, _ := h.do("DELETE", "/api/folio-lines/"+strconv.FormatInt(line.ID, 10), h.owner, "", nil); code != http.StatusOK {
		t.Fatalf("delete: %d", code)
	}
	if code, body := h.do("POST", "/api/stays/1/charges", h.desk, "charge-key-7", charge); code != http.StatusConflict {
		t.Fatalf("retry after delete: want 409, got %d %s", code, body)
	}
	if n := h.scalar(`SELECT COUNT(*) FROM folio_lines WHERE stay_id = 1`); n != "0" {
		t.Fatalf("lines after retry: %s", n)
	}
	// A new request posts normally and gets a fresh id.
	code, body = h.do("POST", "/api/stays/1/charges", h.desk, "charge-key-8", charge)
	var again domain.FolioLine
	h.decode(body, &again)
	if code != http.StatusCreated || again.ID == line.ID {
		t.Fatalf("new charge: %d id %d (deleted id %d)", code, again.ID, line.ID)
	}
}

// Checkout clears do-not-disturb and leaves an owner-visible audit entry.
func TestCheckoutClearsDNDAndAudits(t *testing.T) {
	h := newHarness(t)
	h.checkIn(1, testNow, false)
	h.exec(`UPDATE rooms SET dnd = 1 WHERE id = 1`)
	if code, body := h.do("POST", "/api/stays/1/checkout", h.desk, "", map[string]any{"paymentMode": "upi"}); code != http.StatusCreated {
		t.Fatalf("checkout: %d %s", code, body)
	}
	if v := h.scalar(`SELECT dnd FROM rooms WHERE id = 1`); v != "0" {
		t.Fatalf("dnd after checkout: %s", v)
	}
	if d := h.scalar(`SELECT json_extract(detail,'$.number') || '|' || json_extract(detail,'$.stayId') FROM audit_log WHERE action='invoice.issue'`); d != "PR/2026-27/0001|1" {
		t.Fatalf("invoice audit: %s", d)
	}
	h.do("POST", "/api/stays/1/checkout", h.desk, "", map[string]any{"paymentMode": "upi"})
	if n := h.scalar(`SELECT COUNT(*) FROM audit_log WHERE action='invoice.issue'`); n != "1" {
		t.Fatalf("repeat checkout audited again: %s", n)
	}
}
