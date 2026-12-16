package kitchen

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
	"github.com/kiwileaf/pandawan-hms/internal/modules/auth"
	"github.com/kiwileaf/pandawan-hms/internal/seed"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type recPub struct{ got []events.Event }

func (p *recPub) Publish(e events.Event) { p.got = append(p.got, e) }

type env struct {
	t   *testing.T
	st  *store.Store
	srv *httptest.Server
	pub *recPub
}

func setup(t *testing.T) *env {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	if err := seed.Run(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	authSvc := auth.New(st)
	router := &httpapi.Router{Mux: http.NewServeMux(), Auth: authSvc}
	pub := &recPub{}
	auth.NewModule(authSvc, "").Register(router)
	NewModule(modules.Deps{Store: st, Events: pub}).Register(router)
	srv := httptest.NewServer(router.Mux)
	t.Cleanup(srv.Close)
	return &env{t: t, st: st, srv: srv, pub: pub}
}

func (e *env) login(staffID int, pin string) string {
	e.t.Helper()
	var out struct{ Token string }
	if code := e.do("", "POST", "/api/auth/login", fmt.Sprintf(`{"staffId":%d,"pin":%q}`, staffID, pin), nil, &out); code != 200 {
		e.t.Fatalf("login %d: %d", staffID, code)
	}
	return out.Token
}

func (e *env) do(token, method, path, body string, hdr map[string]string, out any) int {
	e.t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, bytes.NewBufferString(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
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

func (e *env) exec(q string, args ...any) int64 {
	e.t.Helper()
	res, err := e.st.DB.Exec(q, args...)
	if err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	id, _ := res.LastInsertId()
	return id
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.st.DB.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// roomOrder creates guest, active stay and a room order (2x Masala Chai, 1x Poha).
func (e *env) roomOrder() (orderID, stayID int64) {
	now := store.Now()
	guest := e.exec(`INSERT INTO guests(name, phone, created_at) VALUES ('Asha','9999999999',?)`, now)
	stayID = e.exec(`INSERT INTO stays(room_id, guest_id, tariff_paise, checked_in_at) VALUES (1,?,350000,?)`, guest, now)
	e.exec(`UPDATE rooms SET status='occupied' WHERE id=1`)
	orderID = e.exec(`INSERT INTO orders(idempotency_key, source, room_id, stay_id, total_paise, created_at, updated_at)
		VALUES ('test-order-1','room',1,?,19000,?,?)`, stayID, now, now)
	e.exec(`INSERT INTO order_items(order_id, menu_item_id, name, price_paise, qty) VALUES (?,1,'Masala Chai',4000,2),(?,5,'Poha',11000,1)`, orderID, orderID)
	return orderID, stayID
}

func TestOrderLifecyclePostsFolioOnce(t *testing.T) {
	e := setup(t)
	kitchen := e.login(3, "3333")
	oid, stayID := e.roomOrder()
	path := fmt.Sprintf("/api/orders/%d", oid)

	var active []map[string]any
	if c := e.do(kitchen, "GET", "/api/orders", "", nil, &active); c != 200 || len(active) != 1 {
		t.Fatalf("active list: %d %v", c, active)
	}
	var today []map[string]any
	if c := e.do(kitchen, "GET", "/api/orders?scope=today", "", nil, &today); c != 200 || len(today) != 1 {
		t.Fatalf("today list: %d %v", c, today)
	}

	for _, step := range [][2]string{{"new", "preparing"}, {"preparing", "ready"}, {"ready", "delivered"}} {
		var o struct{ Status string }
		if c := e.do(kitchen, "PATCH", path, fmt.Sprintf(`{"from":%q,"to":%q}`, step[0], step[1]), nil, &o); c != 200 || o.Status != step[1] {
			t.Fatalf("%v: %d %v", step, c, o.Status)
		}
	}
	if len(e.pub.got) != 3 || e.pub.got[2].Type != "order.status" {
		t.Fatalf("events: %+v", e.pub.got)
	}
	var desc string
	var amt int64
	if err := e.st.DB.QueryRow(`SELECT description, amount_paise FROM folio_lines WHERE stay_id=? AND ref=? AND kind='food'`,
		stayID, fmt.Sprintf("order:%d", oid)).Scan(&desc, &amt); err != nil {
		t.Fatal(err)
	}
	if amt != 19000 || desc != fmt.Sprintf("Room service #%d: 2× Masala Chai, 1× Poha", oid) {
		t.Fatalf("folio line: %q %d", desc, amt)
	}

	// Repeat delivered: CAS conflict, still exactly one folio line.
	if c := e.do(kitchen, "PATCH", path, `{"from":"ready","to":"delivered"}`, nil, nil); c != 409 {
		t.Fatalf("repeat: want 409, got %d", c)
	}
	if n := e.count(`SELECT COUNT(*) FROM folio_lines WHERE stay_id=?`, stayID); n != 1 {
		t.Fatalf("folio lines: %d", n)
	}
	if c := e.do(kitchen, "GET", "/api/orders", "", nil, &active); c != 200 || len(active) != 0 {
		t.Fatalf("active after delivery: %v", active)
	}
}

func TestIllegalTransition(t *testing.T) {
	e := setup(t)
	kitchen := e.login(3, "3333")
	oid, _ := e.roomOrder()
	path := fmt.Sprintf("/api/orders/%d", oid)
	if c := e.do(kitchen, "PATCH", path, `{"from":"new","to":"delivered"}`, nil, nil); c != 400 {
		t.Fatalf("new->delivered: want 400, got %d", c)
	}
	// Legal transition but stale `from`.
	if c := e.do(kitchen, "PATCH", path, `{"from":"preparing","to":"ready"}`, nil, nil); c != 409 {
		t.Fatalf("stale from: want 409, got %d", c)
	}
	if c := e.do(kitchen, "PATCH", "/api/orders/9999", `{"from":"new","to":"preparing"}`, nil, nil); c != 404 {
		t.Fatalf("missing: want 404, got %d", c)
	}
	frontdesk := e.login(2, "2222")
	if c := e.do(frontdesk, "PATCH", path, `{"from":"new","to":"preparing"}`, nil, nil); c != 403 {
		t.Fatalf("frontdesk patch: want 403, got %d", c)
	}
}

func TestGardenOrderNotPosted(t *testing.T) {
	e := setup(t)
	kitchen := e.login(3, "3333")
	now := store.Now()
	oid := e.exec(`INSERT INTO orders(idempotency_key, source, table_id, status, total_paise, created_at, updated_at)
		VALUES ('garden-1','garden',1,'ready',4000,?,?)`, now, now)
	e.exec(`INSERT INTO order_items(order_id, menu_item_id, name, price_paise, qty) VALUES (?,1,'Masala Chai',4000,1)`, oid)
	if c := e.do(kitchen, "PATCH", fmt.Sprintf("/api/orders/%d", oid), `{"from":"ready","to":"delivered"}`, nil, nil); c != 200 {
		t.Fatalf("deliver garden: %d", c)
	}
	if n := e.count(`SELECT COUNT(*) FROM folio_lines`); n != 0 {
		t.Fatalf("garden posted %d lines", n)
	}
}

func TestMenu(t *testing.T) {
	e := setup(t)
	owner := e.login(1, "1111")
	kitchen := e.login(3, "3333")

	var list []MenuItem
	if c := e.do(kitchen, "GET", "/api/menu", "", nil, &list); c != 200 || len(list) != 17 {
		t.Fatalf("menu: %d %d", c, len(list))
	}

	key := map[string]string{"Idempotency-Key": "menu-key-0001"}
	body := `{"name":"Masala Dosa","category":"Breakfast","pricePaise":15000,"veg":true,"available":true}`
	var a, b MenuItem
	if c := e.do(owner, "POST", "/api/menu", body, key, &a); c != 201 {
		t.Fatalf("create: %d", c)
	}
	// Retry (and case-variant) returns the same item.
	if c := e.do(owner, "POST", "/api/menu", strings.ToLower(body), key, &b); c != 200 || b.ID != a.ID {
		t.Fatalf("repeat: %d %d vs %d", c, b.ID, a.ID)
	}
	if c := e.do(owner, "POST", "/api/menu", `{"name":"X","category":"Y","pricePaise":0}`, key, nil); c != 400 {
		t.Fatalf("zero price: %d", c)
	}
	if c := e.do(owner, "POST", "/api/menu", body, nil, nil); c != 400 {
		t.Fatalf("missing key: %d", c)
	}
	if c := e.do(kitchen, "POST", "/api/menu", body, key, nil); c != 403 {
		t.Fatalf("kitchen create: %d", c)
	}

	path := fmt.Sprintf("/api/menu/%d", a.ID)
	if c := e.do(kitchen, "PATCH", path, `{"pricePaise":1}`, nil, nil); c != 403 {
		t.Fatalf("kitchen price: want 403, got %d", c)
	}
	var m MenuItem
	if c := e.do(kitchen, "PATCH", path, `{"available":false}`, nil, &m); c != 200 || m.Available {
		t.Fatalf("kitchen availability: %d %+v", c, m)
	}
	if c := e.do(owner, "PATCH", path, `{"pricePaise":17000}`, nil, &m); c != 200 || m.PricePaise != 17000 {
		t.Fatalf("owner price: %d %+v", c, m)
	}
	var detail string
	if err := e.st.DB.QueryRow(`SELECT detail FROM audit_log WHERE action='menu.price' AND entity_id=? AND staff_id=1`, a.ID).Scan(&detail); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(detail, `"oldPaise":15000`) || !strings.Contains(detail, `"newPaise":17000`) {
		t.Fatalf("audit detail: %s", detail)
	}
	// Availability-only change is not audited.
	if n := e.count(`SELECT COUNT(*) FROM audit_log WHERE action='menu.price'`); n != 1 {
		t.Fatalf("audit count: %d", n)
	}
}
