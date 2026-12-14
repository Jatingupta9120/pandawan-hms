package booking

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/config"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
	"github.com/kiwileaf/pandawan-hms/internal/modules/auth"
	"github.com/kiwileaf/pandawan-hms/internal/seed"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type recPub struct {
	mu  sync.Mutex
	evs []events.Event
}

func (p *recPub) Publish(e events.Event) { p.mu.Lock(); p.evs = append(p.evs, e); p.mu.Unlock() }
func (p *recPub) count(typ string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, e := range p.evs {
		if e.Type == typ {
			n++
		}
	}
	return n
}

type env struct {
	t     *testing.T
	st    *store.Store
	mod   *Module
	h     http.Handler
	pub   *recPub
	owner string
	desk  string
	today string
}

func setup(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	ctx := context.Background()
	if err := seed.Run(ctx, st); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.New(st)
	pub := &recPub{}
	cfg := config.Config{PublicBaseURL: "https://hms.example/", HotelName: "The Pandawan Resort"}
	mod := NewModule(modules.Deps{Store: st, Events: pub, Config: cfg})
	mod.limiter = newRateLimiter(1000, time.Minute) // tests make many bookings from one IP
	r := &httpapi.Router{Mux: http.NewServeMux(), Auth: authSvc}
	auth.NewModule(authSvc).Register(r)
	mod.Register(r)
	owner, _, err := authSvc.Login(ctx, 1, "1111")
	if err != nil {
		t.Fatal(err)
	}
	desk, _, err := authSvc.Login(ctx, 2, "2222")
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, st: st, mod: mod, h: r.Mux, pub: pub, owner: owner, desk: desk, today: todayIST(time.Now())}
}

func (e *env) do(method, path, token string, body any, hdr map[string]string) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB.Exec(q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func day(base string, n int) string {
	d, _ := time.Parse(dateLayout, base)
	return d.AddDate(0, 0, n).Format(dateLayout)
}

func (e *env) availability(in, out string) map[string]Availability {
	e.t.Helper()
	rec := e.do("GET", "/api/public/availability?checkIn="+in+"&checkOut="+out, "", nil, nil)
	if rec.Code != 200 {
		e.t.Fatalf("availability: %d %s", rec.Code, rec.Body)
	}
	var list []Availability
	_ = json.Unmarshal(rec.Body.Bytes(), &list)
	m := map[string]Availability{}
	for _, a := range list {
		m[a.RoomType] = a
	}
	return m
}

func booking(roomType, in, out string) PublicBooking {
	return PublicBooking{Name: "Asha Verma", Phone: "+91 98765 43210", Email: "asha@example.com",
		RoomType: roomType, CheckInDate: in, CheckOutDate: out, Adults: 2, Note: "late arrival"}
}

func TestComputeAvailability(t *testing.T) {
	types := []typeStat{{"Deluxe", 350000, 8}, {"Suite", 850000, 3}, {"Hut", 100000, 0}}
	got := computeAvailability(types, map[string]int{"Deluxe": 2, "Suite": 5}, map[string]int{"Deluxe": 1})
	want := map[string]int{"Deluxe": 5, "Suite": 0, "Hut": 0}
	for _, a := range got {
		if a.Available != want[a.RoomType] {
			t.Errorf("%s: available %d, want %d", a.RoomType, a.Available, want[a.RoomType])
		}
	}
	if got[0].TariffPaise != 350000 {
		t.Errorf("tariff = %d", got[0].TariffPaise)
	}
}

func TestParseStayRange(t *testing.T) {
	now := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC) // 01:30 IST on the 15th
	if todayIST(now) != "2026-12-15" {
		t.Fatalf("todayIST = %s", todayIST(now))
	}
	ok, err := parseStayRange("2026-12-15", "2026-12-18", now)
	if err != nil || ok.Nights != 3 || !ok.StartsToday {
		t.Fatalf("got %+v %v", ok, err)
	}
	for _, c := range [][2]string{{"2026-12-14", "2026-12-16"}, {"2026-12-16", "2026-12-16"}, {"2026-12-16", "2027-01-16"}, {"x", "2026-12-16"}} {
		if _, err := parseStayRange(c[0], c[1], now); err == nil {
			t.Errorf("%v: expected error", c)
		}
	}
	start, end, _ := istDayRangeUTC("2026-12-15")
	if start != "2026-12-14T18:30:00Z" || end != "2026-12-15T18:30:00Z" {
		t.Errorf("range %s %s", start, end)
	}
}

func TestAvailabilityEndpoint(t *testing.T) {
	e := setup(t)
	tomorrow := day(e.today, 1)
	// Deluxe: 8 rooms. One in maintenance, one reservation overlapping, one walk-in stay.
	e.exec(`UPDATE rooms SET status='maintenance' WHERE number='101'`)
	e.exec(`INSERT INTO guests(name, phone, created_at) VALUES ('G','9000000001','x')`)
	e.exec(`INSERT INTO reservations(guest_id, room_type, check_in_date, check_out_date, status, created_at)
		VALUES (1,'Deluxe',?,?,'booked','x')`, e.today, day(e.today, 3))
	e.exec(`INSERT INTO reservations(guest_id, room_type, check_in_date, check_out_date, status, created_at)
		VALUES (1,'Deluxe',?,?,'cancelled','x')`, e.today, day(e.today, 3)) // ignored
	e.exec(`INSERT INTO reservations(guest_id, room_type, check_in_date, check_out_date, status, created_at)
		VALUES (1,'Deluxe',?,?,'booked','x')`, day(e.today, 5), day(e.today, 6)) // no overlap
	e.exec(`UPDATE rooms SET status='occupied' WHERE number='102'`)
	e.exec(`INSERT INTO stays(room_id, guest_id, tariff_paise, checked_in_at) SELECT id, 1, tariff_paise, 'x' FROM rooms WHERE number='102'`)

	got := e.availability(e.today, tomorrow)
	if a := got["Deluxe"]; a.Available != 5 || a.TariffPaise != 3500_00 {
		t.Errorf("today Deluxe = %+v, want 5 @ 350000", a)
	}
	if got["Super Deluxe"].Available != 6 || got["Cottage Suite"].Available != 3 {
		t.Errorf("others = %+v", got)
	}
	// Starting tomorrow the walk-in isn't counted.
	if a := e.availability(tomorrow, day(e.today, 2)); a["Deluxe"].Available != 6 {
		t.Errorf("tomorrow Deluxe = %d, want 6", a["Deluxe"].Available)
	}
	for _, q := range []string{
		"checkIn=" + day(e.today, -1) + "&checkOut=" + tomorrow,
		"checkIn=" + tomorrow + "&checkOut=" + tomorrow,
		"checkIn=" + e.today + "&checkOut=" + day(e.today, 31),
		"checkIn=bad&checkOut=" + tomorrow,
	} {
		if rec := e.do("GET", "/api/public/availability?"+q, "", nil, nil); rec.Code != 400 {
			t.Errorf("%s: %d", q, rec.Code)
		}
	}
}

func TestPublicBooking(t *testing.T) {
	e := setup(t)
	in, out := day(e.today, 2), day(e.today, 4)
	key := map[string]string{"Idempotency-Key": "abcdefgh-1"}

	rec := e.do("POST", "/api/public/bookings", "", booking("Cottage Suite", in, out), key)
	if rec.Code != 201 {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var first BookingResult
	_ = json.Unmarshal(rec.Body.Bytes(), &first)
	if first.ReservationID == 0 || first.Status != "pending" {
		t.Fatalf("result %+v", first)
	}
	var src, status, idem, phone string
	if err := e.st.DB.QueryRow(`SELECT r.source, r.status, r.idempotency_key, g.phone FROM reservations r JOIN guests g ON g.id=r.guest_id WHERE r.id=?`,
		first.ReservationID).Scan(&src, &status, &idem, &phone); err != nil {
		t.Fatal(err)
	}
	if src != "direct_web" || status != "pending" || idem != "web:abcdefgh-1" || phone != "9876543210" {
		t.Errorf("row: %s %s %s %s", src, status, idem, phone)
	}
	if e.pub.count("reservation.created") != 1 {
		t.Errorf("events = %+v", e.pub.evs)
	}

	// Idempotent repeat: same reservation, 200, no new event.
	rec = e.do("POST", "/api/public/bookings", "", booking("Cottage Suite", in, out), key)
	var again BookingResult
	_ = json.Unmarshal(rec.Body.Bytes(), &again)
	if rec.Code != 200 || again != first {
		t.Fatalf("repeat: %d %+v", rec.Code, again)
	}
	if e.pub.count("reservation.created") != 1 {
		t.Error("repeat published again")
	}

	// Two more fill the 3 Cottage Suites (same guest phone: no duplicate guest), then sold out.
	for _, k := range []string{"abcdefgh-2", "abcdefgh-3"} {
		if rec := e.do("POST", "/api/public/bookings", "", booking("Cottage Suite", in, out), map[string]string{"Idempotency-Key": k}); rec.Code != 201 {
			t.Fatalf("%s: %d %s", k, rec.Code, rec.Body)
		}
	}
	var guests int
	_ = e.st.DB.QueryRow(`SELECT COUNT(*) FROM guests`).Scan(&guests)
	if guests != 1 {
		t.Errorf("guests = %d", guests)
	}
	rec = e.do("POST", "/api/public/bookings", "", booking("Cottage Suite", day(e.today, 3), day(e.today, 5)), map[string]string{"Idempotency-Key": "abcdefgh-4"})
	if rec.Code != 409 || !strings.Contains(rec.Body.String(), "sold out") {
		t.Fatalf("sold out: %d %s", rec.Code, rec.Body)
	}
	if a := e.availability(in, out); a["Cottage Suite"].Available != 0 {
		t.Errorf("available = %d", a["Cottage Suite"].Available)
	}

	// Invalid input → 400.
	bad := []PublicBooking{
		booking("Cottage Suite", day(e.today, -1), out),
		booking("Cottage Suite", out, in),
		booking("Nope", in, out),
		func() PublicBooking { b := booking("Deluxe", in, out); b.Adults = 5; return b }(),
		func() PublicBooking { b := booking("Deluxe", in, out); b.Phone = "12345"; return b }(),
	}
	for i, b := range bad {
		if rec := e.do("POST", "/api/public/bookings", "", b, map[string]string{"Idempotency-Key": "bad-key-" + string(rune('a'+i))}); rec.Code != 400 {
			t.Errorf("bad %d: %d %s", i, rec.Code, rec.Body)
		}
	}
	if rec := e.do("POST", "/api/public/bookings", "", booking("Deluxe", in, out), nil); rec.Code != 400 {
		t.Errorf("missing key: %d", rec.Code)
	}
}

func TestBookingRateLimit(t *testing.T) {
	e := setup(t)
	e.mod.limiter = newRateLimiter(bookingsPerWindow, bookingWindow)
	in, out := day(e.today, 1), day(e.today, 2)
	for i := 0; i < bookingsPerWindow; i++ {
		e.do("POST", "/api/public/bookings", "", booking("Deluxe", in, out), map[string]string{"Idempotency-Key": "rate-key-1"})
	}
	rec := e.do("POST", "/api/public/bookings", "", booking("Deluxe", in, out), map[string]string{"Idempotency-Key": "rate-key-1"})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestQR(t *testing.T) {
	e := setup(t)
	rec := e.do("GET", "/api/qr", e.owner, nil, nil)
	if rec.Code != 200 {
		t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var codes []QrCode
	_ = json.Unmarshal(rec.Body.Bytes(), &codes)
	if len(codes) != 17+8 || codes[0].Kind != "room" || codes[0].Label != "Room 101" || codes[len(codes)-1].Kind != "garden" {
		t.Fatalf("codes: %d %+v", len(codes), codes[0])
	}
	if codes[0].URL != "https://hms.example/q/"+codes[0].Token {
		t.Errorf("url %s", codes[0].URL)
	}
	if rec := e.do("GET", "/api/qr", e.desk, nil, nil); rec.Code != 403 {
		t.Errorf("frontdesk: %d", rec.Code)
	}

	rec = e.do("GET", "/api/qr/"+codes[0].Token+".png?token="+e.owner, "", nil, nil)
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "image/png" ||
		!bytes.HasPrefix(rec.Body.Bytes(), []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("png: %d %q", rec.Code, rec.Body.Bytes()[:min(8, rec.Body.Len())])
	}
	for _, p := range []string{"/api/qr/unknown.png", "/api/qr/" + codes[0].Token} {
		if rec := e.do("GET", p, e.owner, nil, nil); rec.Code != 404 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}

	rec = e.do("GET", "/api/qr/sheet?token="+e.owner, "", nil, nil)
	body := rec.Body.String()
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(body, "Scan to order food") || !strings.Contains(body, "/api/qr/"+codes[0].Token+".png?token="+e.owner) ||
		!strings.Contains(body, "Garden T8") {
		t.Fatalf("sheet: %d %.300s", rec.Code, body)
	}
}

func TestBookPage(t *testing.T) {
	e := setup(t)
	rec := e.do("GET", "/book", "", nil, nil)
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") ||
		!strings.Contains(rec.Body.String(), "The Pandawan Resort") || rec.Header().Get("X-Frame-Options") != "" {
		t.Fatalf("book: %d %v", rec.Code, rec.Header())
	}
}

func TestTodayReport(t *testing.T) {
	e := setup(t)
	now := store.Now()
	e.exec(`UPDATE rooms SET status='occupied' WHERE number IN ('101','102')`)
	e.exec(`UPDATE rooms SET status='dirty' WHERE number='103'`)
	e.exec(`UPDATE rooms SET status='maintenance' WHERE number='104'`)
	e.exec(`INSERT INTO guests(name, phone, created_at) VALUES ('G','9000000001',?)`, now)
	res := `INSERT INTO reservations(guest_id, room_type, check_in_date, check_out_date, source, status, created_at) VALUES (1,'Deluxe',?,?,?,?,?)`
	e.exec(res, e.today, day(e.today, 1), "phone", "booked", now)               // arrival
	e.exec(res, e.today, day(e.today, 2), "direct_web", "pending", now)         // arrival + pending web
	e.exec(res, day(e.today, 5), day(e.today, 6), "direct_web", "pending", now) // pending web
	e.exec(res, e.today, day(e.today, 1), "phone", "cancelled", now)            // ignored
	e.exec(res, day(e.today, -2), e.today, "walkin", "checked_in", now)         // departure
	e.exec(res, day(e.today, -2), e.today, "walkin", "checked_out", now)        // ignored
	ord := `INSERT INTO orders(idempotency_key, source, status, total_paise, created_at, updated_at) VALUES (?, 'garden', ?, 100, ?, ?)`
	e.exec(ord, "o1", "new", now, now)
	e.exec(ord, "o2", "ready", now, now)
	e.exec(ord, "o3", "delivered", now, now)
	sr := `INSERT INTO service_requests(idempotency_key, type, status, created_at, updated_at) VALUES (?, 'towels', ?, ?, ?)`
	e.exec(sr, "r1", "open", now, now)
	e.exec(sr, "r2", "in_progress", now, now)
	e.exec(sr, "r3", "done", now, now)
	inv := `INSERT INTO invoices(number, bill_to_name, subtotal_paise, cgst_paise, sgst_paise, total_paise, lines_json, created_at) VALUES (?, 'X', 0, 0, 0, ?, '[]', ?)`
	e.exec(inv, "PR/1", 1180_00, now)
	e.exec(inv, "PR/2", 500_00, now)
	e.exec(inv, "PR/3", 999_00, time.Now().Add(-48*time.Hour).UTC().Format(time.RFC3339)) // not today

	rec := e.do("GET", "/api/reports/today", e.owner, nil, nil)
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var got TodayReport
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	want := TodayReport{
		Date:     e.today,
		Rooms:    RoomCounts{Total: 17, Occupied: 2, Vacant: 13, Dirty: 1, Maintenance: 1},
		Arrivals: 2, Departures: 1, PendingWebBookings: 2, OpenOrders: 2, OpenRequests: 2,
		RevenueTodayPaise: 1680_00, InvoicesToday: 2,
	}
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if rec := e.do("GET", "/api/reports/today", e.desk, nil, nil); rec.Code != 403 {
		t.Errorf("frontdesk: %d", rec.Code)
	}
}
