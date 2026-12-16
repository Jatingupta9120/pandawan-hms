package portal

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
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
	"github.com/kiwileaf/pandawan-hms/internal/seed"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type recorder struct {
	mu  sync.Mutex
	evs []events.Event
}

func (r *recorder) Publish(e events.Event) { r.mu.Lock(); r.evs = append(r.evs, e); r.mu.Unlock() }
func (r *recorder) types() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []string{}
	for _, e := range r.evs {
		out = append(out, e.Type)
	}
	return out
}

type env struct {
	t     *testing.T
	st    *store.Store
	srv   *httptest.Server
	pub   *recorder
	room  string // room 101 token
	room2 string // room 102 token (no stay)
	table string // Garden T3 token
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
	pub := &recorder{}
	r := &httpapi.Router{Mux: http.NewServeMux(), Auth: auth.New(st)}
	NewModule(modules.Deps{Store: st, Events: pub, Config: config.Config{HotelName: "The Pandawan Resort"}}).Register(r)
	srv := httptest.NewServer(r.Mux)
	t.Cleanup(srv.Close)
	e := &env{t: t, st: st, srv: srv, pub: pub}
	e.room = e.scalar(`SELECT qr_token FROM rooms WHERE number = '101'`)
	e.room2 = e.scalar(`SELECT qr_token FROM rooms WHERE number = '102'`)
	e.table = e.scalar(`SELECT qr_token FROM garden_tables WHERE label = 'Garden T3'`)
	return e
}

func (e *env) scalar(q string, args ...any) string {
	e.t.Helper()
	var s string
	if err := e.st.DB.QueryRow(q, args...).Scan(&s); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	return s
}

// checkIn creates an active stay for room 101 and returns its id.
func (e *env) checkIn() int64 {
	e.t.Helper()
	now := store.Now()
	res, err := e.st.DB.Exec(`INSERT INTO guests(name, phone, created_at) VALUES ('Asha', '9999999999', ?)`, now)
	if err != nil {
		e.t.Fatal(err)
	}
	gid, _ := res.LastInsertId()
	res, err = e.st.DB.Exec(`INSERT INTO stays(room_id, guest_id, tariff_paise, checked_in_at)
		SELECT id, ?, tariff_paise, ? FROM rooms WHERE number = '101'`, gid, now)
	if err != nil {
		e.t.Fatal(err)
	}
	sid, _ := res.LastInsertId()
	return sid
}

func (e *env) do(method, path, key string, body any, out any) int {
	e.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, rd)
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil && res.StatusCode < 300 {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			e.t.Fatal(err)
		}
	}
	return res.StatusCode
}

func (e *env) menuID(name string) int64 {
	e.t.Helper()
	var id int64
	if err := e.st.DB.QueryRow(`SELECT id FROM menu_items WHERE name = ?`, name).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func TestInfo(t *testing.T) {
	e := setup(t)
	var room Info
	if c := e.do("GET", "/api/portal/"+e.room, "", nil, &room); c != 200 {
		t.Fatalf("room info: %d", c)
	}
	if room.Kind != "room" || room.Label != "Room 101" || room.HotelName != "The Pandawan Resort" {
		t.Fatalf("bad room info: %+v", room)
	}
	// No guest: no ordering, no requests, no DND (a past guest's QR does nothing).
	if room.CanOrder || room.Reason == "" || room.DND != nil || len(room.RequestTypes) != 0 || len(room.Menu) == 0 {
		t.Fatalf("room without stay: %+v", room)
	}
	for i := 1; i < len(room.Menu); i++ {
		a, b := room.Menu[i-1], room.Menu[i]
		if a.Category > b.Category || (a.Category == b.Category && a.Name > b.Name) {
			t.Fatalf("menu not sorted at %d: %v / %v", i, a, b)
		}
	}

	e.checkIn()
	e.do("GET", "/api/portal/"+e.room, "", nil, &room)
	if !room.CanOrder || room.DND == nil || *room.DND {
		t.Fatalf("room with active stay should order and offer DND: %+v", room)
	}
	if slices.Contains(room.RequestTypes, "checkout_clean") || len(room.RequestTypes) != 6 {
		t.Fatalf("room request types: %v", room.RequestTypes)
	}

	// Unavailable items are hidden.
	e.st.DB.Exec(`UPDATE menu_items SET available = 0 WHERE name = 'Poha'`)
	var garden Info
	if c := e.do("GET", "/api/portal/"+e.table, "", nil, &garden); c != 200 {
		t.Fatalf("garden info: %d", c)
	}
	if garden.Kind != "garden" || garden.Label != "Garden T3" || garden.DND != nil || !garden.CanOrder {
		t.Fatalf("bad garden info: %+v", garden)
	}
	if slices.Contains(garden.RequestTypes, "towels") || slices.Contains(garden.RequestTypes, "laundry") || !slices.Contains(garden.RequestTypes, "water") {
		t.Fatalf("garden request types: %v", garden.RequestTypes)
	}
	for _, m := range garden.Menu {
		if m.Name == "Poha" {
			t.Fatal("unavailable item listed")
		}
	}
}

func TestUnknownToken(t *testing.T) {
	e := setup(t)
	for _, p := range []string{"/api/portal/nope", "/api/portal/nope/orders"} {
		if c := e.do("GET", p, "", nil, nil); c != 404 {
			t.Fatalf("%s: want 404 got %d", p, c)
		}
	}
	if c := e.do("POST", "/api/portal/nope/orders", "key-12345678", NewOrder{Items: []OrderLine{{1, 1}}}, nil); c != 404 {
		t.Fatalf("post unknown: %d", c)
	}
}

// A room with no active stay cannot order: 409 Conflict.
func TestRoomWithoutStayCannotOrder(t *testing.T) {
	e := setup(t)
	body := NewOrder{Items: []OrderLine{{e.menuID("Masala Chai"), 1}}}
	if c := e.do("POST", "/api/portal/"+e.room2+"/orders", "key-nostay-1", body, nil); c != 409 {
		t.Fatalf("want 409 got %d", c)
	}
	var list []domain.Order
	if c := e.do("GET", "/api/portal/"+e.room2+"/orders", "", nil, &list); c != 200 || len(list) != 0 {
		t.Fatalf("orders: %d %v", c, list)
	}
}

func TestOrderHappyPathAndIdempotent(t *testing.T) {
	e := setup(t)
	stay := e.checkIn()
	chai, naan := e.menuID("Masala Chai"), e.menuID("Butter Naan")
	body := NewOrder{Items: []OrderLine{{chai, 2}, {naan, 3}}, Note: "less sugar"}
	var o1, o2 domain.Order
	if c := e.do("POST", "/api/portal/"+e.room+"/orders", "order-key-1", body, &o1); c != 201 {
		t.Fatalf("create: %d", c)
	}
	if o1.Source != domain.SourceRoom || o1.StayID == nil || *o1.StayID != stay || o1.RoomNumber != "101" ||
		o1.TotalPaise != 2*40_00+3*60_00 || len(o1.Items) != 2 || o1.Status != domain.OrderNew || o1.Note != "less sugar" {
		t.Fatalf("bad order: %+v", o1)
	}
	if c := e.do("POST", "/api/portal/"+e.room+"/orders", "order-key-1", body, &o2); c != 200 || o2.ID != o1.ID {
		t.Fatalf("repeat: %d id %d vs %d", c, o2.ID, o1.ID)
	}
	if n := e.scalar(`SELECT COUNT(*) FROM orders`); n != "1" {
		t.Fatalf("want 1 order row, got %s", n)
	}
	if n := e.scalar(`SELECT COUNT(*) FROM order_items`); n != "2" {
		t.Fatalf("want 2 item rows, got %s", n)
	}
	if got := e.pub.types(); len(got) != 1 || got[0] != "order.created" {
		t.Fatalf("events: %v", got)
	}

	// The same client key from another location must not return this order.
	var g domain.Order
	if c := e.do("POST", "/api/portal/"+e.table+"/orders", "order-key-1", body, &g); c != 201 || g.ID == o1.ID || g.Source != domain.SourceGarden {
		t.Fatalf("cross-location key: %d %+v", c, g)
	}

	var list []domain.Order
	e.do("GET", "/api/portal/"+e.room+"/orders", "", nil, &list)
	if len(list) != 1 || list[0].ID != o1.ID {
		t.Fatalf("room orders: %+v", list)
	}
	e.do("GET", "/api/portal/"+e.table+"/orders", "", nil, &list)
	if len(list) != 1 || list[0].ID != g.ID {
		t.Fatalf("table orders: %+v", list)
	}
}

func TestOrderValidation(t *testing.T) {
	e := setup(t)
	e.checkIn()
	poha := e.menuID("Poha")
	e.st.DB.Exec(`UPDATE menu_items SET available = 0 WHERE id = ?`, poha)
	cases := map[string]NewOrder{
		"unavailable": {Items: []OrderLine{{poha, 1}}},
		"missing":     {Items: []OrderLine{{99999, 1}}},
		"empty":       {Items: []OrderLine{}},
		"qty0":        {Items: []OrderLine{{e.menuID("Masala Chai"), 0}}},
		"qty21":       {Items: []OrderLine{{e.menuID("Masala Chai"), 21}}},
		"long note":   {Items: []OrderLine{{e.menuID("Masala Chai"), 1}}, Note: strings.Repeat("x", 301)},
	}
	for name, body := range cases {
		if c := e.do("POST", "/api/portal/"+e.table+"/orders", "val-"+strings.ReplaceAll(name, " ", "")+"-key", body, nil); c != 400 {
			t.Errorf("%s: want 400 got %d", name, c)
		}
	}
	if c := e.do("POST", "/api/portal/"+e.table+"/orders", "", NewOrder{Items: []OrderLine{{1, 1}}}, nil); c != 400 {
		t.Errorf("missing key: %d", c)
	}
	if n := e.scalar(`SELECT COUNT(*) FROM orders`); n != "0" {
		t.Fatalf("invalid orders stored: %s", n)
	}
}

// Prices come from the DB; a client-sent price is rejected outright.
func TestPriceSnapshotFromDB(t *testing.T) {
	e := setup(t)
	chai := e.menuID("Masala Chai")
	forged := map[string]any{"items": []map[string]any{{"menuItemId": chai, "qty": 1, "pricePaise": 1}}}
	if c := e.do("POST", "/api/portal/"+e.table+"/orders", "forged-price-1", forged, nil); c != 400 {
		t.Fatalf("client price accepted: %d", c)
	}
	var o domain.Order
	e.do("POST", "/api/portal/"+e.table+"/orders", "snap-key-01", NewOrder{Items: []OrderLine{{chai, 2}}}, &o)
	if o.TotalPaise != 80_00 || o.Items[0].PricePaise != 40_00 || o.Items[0].Name != "Masala Chai" {
		t.Fatalf("bad snapshot: %+v", o)
	}
	// Later menu price change does not alter the placed order.
	e.st.DB.Exec(`UPDATE menu_items SET price_paise = 5000, name = 'Chai' WHERE id = ?`, chai)
	var list []domain.Order
	e.do("GET", "/api/portal/"+e.table+"/orders", "", nil, &list)
	if list[0].Items[0].PricePaise != 40_00 || list[0].Items[0].Name != "Masala Chai" || list[0].TotalPaise != 80_00 {
		t.Fatalf("snapshot changed: %+v", list[0])
	}
}

func TestServiceRequestAndDND(t *testing.T) {
	e := setup(t)
	var sr, sr2 ServiceRequest
	body := NewRequest{Type: "towels", Note: "2 please"}
	// Nobody checked in: requests and DND are refused.
	if c := e.do("POST", "/api/portal/"+e.room+"/requests", "req-key-000", body, nil); c != 409 {
		t.Fatalf("request without stay: %d", c)
	}
	if c := e.do("PUT", "/api/portal/"+e.room+"/dnd", "", map[string]bool{"dnd": true}, nil); c != 409 {
		t.Fatalf("dnd without stay: %d", c)
	}
	e.checkIn()
	if c := e.do("POST", "/api/portal/"+e.room+"/requests", "req-key-001", body, &sr); c != 201 {
		t.Fatalf("create request: %d", c)
	}
	if sr.RoomID == nil || sr.RoomNumber != "101" || sr.Type != "towels" || sr.Status != domain.RequestOpen || sr.Note != "2 please" {
		t.Fatalf("bad request: %+v", sr)
	}
	if c := e.do("POST", "/api/portal/"+e.room+"/requests", "req-key-001", body, &sr2); c != 200 || sr2.ID != sr.ID {
		t.Fatalf("repeat: %d %d", c, sr2.ID)
	}
	if c := e.do("POST", "/api/portal/"+e.room+"/requests", "req-key-002", NewRequest{Type: "checkout_clean"}, nil); c != 400 {
		t.Fatalf("checkout_clean from guest: %d", c)
	}
	var gr ServiceRequest
	if c := e.do("POST", "/api/portal/"+e.table+"/requests", "req-key-003", NewRequest{Type: "water"}, &gr); c != 201 || gr.TableLabel != "Garden T3" || gr.RoomID != nil {
		t.Fatalf("garden request: %d %+v", c, gr)
	}
	if c := e.do("POST", "/api/portal/"+e.table+"/requests", "req-key-004", NewRequest{Type: "towels"}, nil); c != 400 {
		t.Fatalf("towels at a garden table: %d", c)
	}

	var out map[string]bool
	if c := e.do("PUT", "/api/portal/"+e.room+"/dnd", "", map[string]bool{"dnd": true}, &out); c != 200 || !out["dnd"] {
		t.Fatalf("dnd: %d %v", c, out)
	}
	if v := e.scalar(`SELECT dnd FROM rooms WHERE number = '101'`); v != "1" {
		t.Fatalf("dnd not stored: %s", v)
	}
	var info Info
	e.do("GET", "/api/portal/"+e.room, "", nil, &info)
	if info.DND == nil || !*info.DND {
		t.Fatal("info.dnd not true")
	}
	if c := e.do("PUT", "/api/portal/"+e.table+"/dnd", "", map[string]bool{"dnd": true}, nil); c != 400 {
		t.Fatalf("garden dnd: %d", c)
	}
	want := []string{"request.created", "request.created", "room.status"}
	if got := e.pub.types(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("events: %v", got)
	}
}

func TestRateLimit(t *testing.T) {
	e := setup(t)
	e.checkIn()
	for i := 0; i < writesPerWindow; i++ {
		if c := e.do("PUT", "/api/portal/"+e.room+"/dnd", "", map[string]bool{"dnd": i%2 == 0}, nil); c != 200 {
			t.Fatalf("hit %d: %d", i, c)
		}
	}
	if c := e.do("PUT", "/api/portal/"+e.room+"/dnd", "", map[string]bool{"dnd": true}, nil); c != 429 {
		t.Fatalf("want 429 got %d", c)
	}
	// Other locations are unaffected (room 102 has no guest, so 409, not 429).
	if c := e.do("PUT", "/api/portal/"+e.room2+"/dnd", "", map[string]bool{"dnd": true}, nil); c != 409 {
		t.Fatalf("other room: %d", c)
	}
}

func TestPageHTML(t *testing.T) {
	e := setup(t)
	res, err := http.Get(e.srv.URL + "/q/" + e.room)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(res.Body)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") ||
		!strings.Contains(buf.String(), "The Pandawan Resort") || !strings.Contains(buf.String(), "/api/portal/") {
		t.Fatalf("page: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
	if buf.Len() > 40<<10 {
		t.Fatalf("page too large: %d bytes", buf.Len())
	}
}

func TestISTDayBounds(t *testing.T) {
	// 2026-12-14 20:00 UTC is 2026-12-15 01:30 IST.
	from, to := istDayBounds(time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC))
	if from != "2026-12-14T18:30:00Z" || to != "2026-12-15T18:30:00Z" {
		t.Fatalf("%s %s", from, to)
	}
}

// An unknown QR token still gets the page (it shows "not found") but with a 404.
func TestPageUnknownToken404(t *testing.T) {
	e := setup(t)
	res, err := http.Get(e.srv.URL + "/q/garbage123")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusNotFound || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("unknown token page: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
}
