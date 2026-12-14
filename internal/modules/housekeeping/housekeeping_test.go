package housekeeping

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kiwileaf/pandawan-hms/internal/config"
	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
	"github.com/kiwileaf/pandawan-hms/internal/modules/auth"
	"github.com/kiwileaf/pandawan-hms/internal/seed"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type recorder struct{ events []events.Event }

func (r *recorder) Publish(e events.Event) { r.events = append(r.events, e) }

type env struct {
	t      *testing.T
	st     *store.Store
	srv    *httptest.Server
	pub    *recorder
	tokens map[int64]string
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
	pub := &recorder{}
	r := &httpapi.Router{Mux: http.NewServeMux(), Auth: authSvc}
	NewModule(modules.Deps{Store: st, Events: pub, Config: config.Config{}}).Register(r)
	srv := httptest.NewServer(r.Mux)
	t.Cleanup(srv.Close)
	e := &env{t: t, st: st, srv: srv, pub: pub, tokens: map[int64]string{}}
	for id, pin := range map[int64]string{1: "1111", 2: "2222", 3: "3333", 4: "4444"} {
		tok, _, err := authSvc.Login(context.Background(), id, pin)
		if err != nil {
			t.Fatalf("login %d: %v", id, err)
		}
		e.tokens[id] = tok
	}
	return e
}

const (
	frontdesk    = 2
	kitchen      = 3
	housekeeping = 4
)

func (e *env) do(staff int64, method, path, key string, body any, out any) int {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, &buf)
	req.Header.Set("Authorization", "Bearer "+e.tokens[staff])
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

func (e *env) create(key string, body map[string]any) ServiceRequest {
	e.t.Helper()
	var sr ServiceRequest
	if code := e.do(kitchen, "POST", "/api/requests", key, body, &sr); code != http.StatusCreated {
		e.t.Fatalf("create: got %d", code)
	}
	return sr
}

func (e *env) patch(id int64, body map[string]any, out any) int {
	return e.do(housekeeping, "PATCH", "/api/requests/"+itoa(id), "", body, out)
}

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestCreateIdempotent(t *testing.T) {
	e := setup(t)
	body := map[string]any{"roomId": 1, "type": "towels", "note": "2 extra"}
	sr := e.create("key-towels-1", body)
	if sr.RoomNumber != "101" || sr.Status != domain.RequestOpen || sr.Note != "2 extra" {
		t.Fatalf("unexpected %+v", sr)
	}
	var again ServiceRequest
	if code := e.do(kitchen, "POST", "/api/requests", "key-towels-1", body, &again); code != http.StatusOK || again.ID != sr.ID {
		t.Fatalf("repeat: code %d id %d want %d", code, again.ID, sr.ID)
	}
	if len(e.pub.events) != 1 || e.pub.events[0].Type != "request.created" {
		t.Fatalf("events %+v", e.pub.events)
	}
	var list []ServiceRequest
	if e.do(frontdesk, "GET", "/api/requests?scope=today", "", nil, &list); len(list) != 1 {
		t.Fatalf("today list %d", len(list))
	}
	if code := e.do(kitchen, "POST", "/api/requests", "key-bad-room", map[string]any{"roomId": 999, "type": "water"}, nil); code != http.StatusBadRequest {
		t.Fatalf("unknown room: got %d", code)
	}
	if code := e.do(kitchen, "GET", "/api/requests", "", nil, nil); code != http.StatusForbidden {
		t.Fatalf("kitchen list: got %d", code)
	}
}

func TestLifecycleAndPriority(t *testing.T) {
	e := setup(t)
	towels := e.create("key-life-1", map[string]any{"tableId": 1, "type": "water"})
	maint := e.create("key-life-2", map[string]any{"roomId": 2, "type": "maintenance", "note": "AC"})

	var open []ServiceRequest
	e.do(housekeeping, "GET", "/api/requests", "", nil, &open)
	if len(open) != 2 || open[0].ID != maint.ID || open[1].TableLabel != "Garden T1" {
		t.Fatalf("open order %+v", open)
	}

	var sr ServiceRequest
	if code := e.patch(towels.ID, map[string]any{"from": "open", "to": "in_progress"}, &sr); code != http.StatusOK {
		t.Fatalf("start: %d", code)
	}
	if sr.Status != domain.RequestInProgress || sr.AssignedTo == nil || *sr.AssignedTo != housekeeping || sr.AssignedName == "" {
		t.Fatalf("after start %+v", sr)
	}
	if code := e.patch(towels.ID, map[string]any{"from": "in_progress", "to": "done"}, &sr); code != http.StatusOK || sr.Status != domain.RequestDone {
		t.Fatalf("done: %d %+v", code, sr)
	}
	if code := e.patch(maint.ID, map[string]any{"from": "open", "to": "done", "assignedTo": 999}, nil); code != http.StatusBadRequest {
		t.Fatalf("bad assignee: %d", code)
	}
	e.do(housekeeping, "GET", "/api/requests?scope=open", "", nil, &open)
	if len(open) != 1 || open[0].ID != maint.ID {
		t.Fatalf("open after done %+v", open)
	}
}

func TestCheckoutCleanFlipsRoom(t *testing.T) {
	e := setup(t)
	if _, err := e.st.DB.Exec(`UPDATE rooms SET status = 'dirty' WHERE id IN (3, 4)`); err != nil {
		t.Fatal(err)
	}
	a := e.create("key-clean-1", map[string]any{"roomId": 3, "type": "checkout_clean"})
	b := e.create("key-clean-2", map[string]any{"roomId": 4, "type": "checkout_clean"})
	e.pub.events = nil

	var sr ServiceRequest
	if code := e.patch(a.ID, map[string]any{"from": "open", "to": "done"}, &sr); code != http.StatusOK {
		t.Fatalf("done: %d", code)
	}
	if got := roomStatus(t, e, 3); got != domain.RoomVacant {
		t.Fatalf("room 3 = %s", got)
	}
	if len(e.pub.events) != 2 || e.pub.events[0].Type != "request.status" || e.pub.events[1].Type != "room.status" {
		t.Fatalf("events %+v", e.pub.events)
	}

	// Someone already marked room 4 clean: the request still completes.
	if _, err := e.st.DB.Exec(`UPDATE rooms SET status = 'vacant' WHERE id = 4`); err != nil {
		t.Fatal(err)
	}
	e.pub.events = nil
	if code := e.patch(b.ID, map[string]any{"from": "open", "to": "done"}, &sr); code != http.StatusOK || sr.Status != domain.RequestDone {
		t.Fatalf("done b: %d", code)
	}
	if len(e.pub.events) != 1 {
		t.Fatalf("expected only request.status, got %+v", e.pub.events)
	}
}

func roomStatus(t *testing.T, e *env, id int64) domain.RoomStatus {
	t.Helper()
	var s domain.RoomStatus
	if err := e.st.DB.QueryRow(`SELECT status FROM rooms WHERE id = ?`, id).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStaleFromConflict(t *testing.T) {
	e := setup(t)
	sr := e.create("key-stale-1", map[string]any{"roomId": 1, "type": "laundry"})
	if code := e.patch(sr.ID, map[string]any{"from": "open", "to": "in_progress"}, nil); code != http.StatusOK {
		t.Fatalf("start: %d", code)
	}
	if code := e.patch(sr.ID, map[string]any{"from": "open", "to": "in_progress"}, nil); code != http.StatusConflict {
		t.Fatalf("stale: got %d want 409", code)
	}
	if code := e.patch(9999, map[string]any{"from": "open", "to": "done"}, nil); code != http.StatusNotFound {
		t.Fatalf("missing: got %d", code)
	}
}

func TestIllegalTransition(t *testing.T) {
	e := setup(t)
	sr := e.create("key-illegal", map[string]any{"roomId": 1, "type": "other"})
	for _, body := range []map[string]any{
		{"from": "done", "to": "open"},
		{"from": "in_progress", "to": "open"},
		{"from": "open", "to": "bogus"},
	} {
		if code := e.patch(sr.ID, body, nil); code != http.StatusBadRequest {
			t.Fatalf("%v: got %d want 400", body, code)
		}
	}
	if code := e.do(frontdesk, "PATCH", "/api/requests/"+itoa(sr.ID), "", map[string]any{"from": "open", "to": "done"}, nil); code != http.StatusForbidden {
		t.Fatalf("frontdesk patch: got %d", code)
	}
}
