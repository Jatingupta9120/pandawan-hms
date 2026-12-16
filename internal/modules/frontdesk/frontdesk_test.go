package frontdesk

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/hoteltime"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
	"github.com/kiwileaf/pandawan-hms/internal/modules/auth"
	"github.com/kiwileaf/pandawan-hms/internal/seed"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type env struct {
	t      *testing.T
	st     *store.Store
	srv    *httptest.Server
	tokens map[string]string // role → token
}

func setup(t *testing.T) *env {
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
	router := &httpapi.Router{Mux: http.NewServeMux(), Auth: authSvc}
	NewModule(modules.Deps{Store: st, Events: events.Nop{}}).Register(router)
	srv := httptest.NewServer(router.Mux)
	t.Cleanup(srv.Close)

	e := &env{t: t, st: st, srv: srv, tokens: map[string]string{}}
	for i, s := range seed.DemoStaff {
		tok, _, err := authSvc.Login(ctx, int64(i+1), s.PIN)
		if err != nil {
			t.Fatal(err)
		}
		e.tokens[s.Role] = tok
	}
	return e
}

func (e *env) do(role, method, path, key string, body any, out any) int {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, _ := http.NewRequest(method, e.srv.URL+path, &buf)
	req.Header.Set("Authorization", "Bearer "+e.tokens[role])
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil && resp.StatusCode < 300 {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			e.t.Fatal(err)
		}
	}
	return resp.StatusCode
}

func (e *env) guest(name, phone string) int64 {
	e.t.Helper()
	res, err := e.st.DB.Exec(`INSERT INTO guests(name, phone, created_at) VALUES (?,?,?)`, name, phone, store.Now())
	if err != nil {
		e.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func (e *env) roomByNumber(n string) domain.Room {
	e.t.Helper()
	rm, err := scanRoom(e.st.DB.QueryRow(`SELECT `+roomCols+` FROM rooms r WHERE number = ?`, n))
	if err != nil {
		e.t.Fatal(err)
	}
	return rm
}

func day(offset int) string {
	return time.Now().In(hoteltime.Zone).AddDate(0, 0, offset).Format(dateFmt)
}

func TestRoomBoard(t *testing.T) {
	e := setup(t)
	g := e.guest("Asha", "9876543210")
	r101 := e.roomByNumber("101")

	// Arrival today assigned to 101.
	var res Reservation
	if c := e.do("frontdesk", "POST", "/api/reservations", "res-key-0001", NewReservation{
		GuestID: g, RoomType: r101.Type, RoomID: &r101.ID, CheckInDate: day(0), CheckOutDate: day(2), Adults: 2, Source: "phone",
	}, &res); c != http.StatusCreated {
		t.Fatalf("create reservation: %d", c)
	}
	// Active stay in 102 and an open request there.
	r102 := e.roomByNumber("102")
	var stay Stay
	if c := e.do("frontdesk", "POST", "/api/stays", "stay-key-0001", NewStay{RoomID: r102.ID, GuestID: g, Adults: 1}, &stay); c != http.StatusCreated {
		t.Fatalf("check-in: %d", c)
	}
	if _, err := e.st.DB.Exec(`INSERT INTO service_requests(idempotency_key, room_id, type, created_at, updated_at) VALUES ('rq1',?,'towels',?,?)`,
		r102.ID, store.Now(), store.Now()); err != nil {
		t.Fatal(err)
	}

	for _, role := range []string{"housekeeping", "kitchen", "frontdesk", "owner"} {
		var board []RoomBoardItem
		if c := e.do(role, "GET", "/api/rooms", "", nil, &board); c != http.StatusOK {
			t.Fatalf("%s board: %d", role, c)
		}
		if len(board) != 17 || board[0].Number != "101" || board[16].Number != "303" {
			t.Fatalf("board order/size wrong: %d items", len(board))
		}
		if board[0].Arrival == nil || board[0].Arrival.ReservationID != res.ID || board[0].Arrival.GuestName != "Asha" {
			t.Fatalf("arrival missing: %+v", board[0].Arrival)
		}
		b := board[1]
		if b.Stay == nil || b.Stay.ID != stay.ID || b.Stay.GuestPhone != "9876543210" || b.Status != domain.RoomOccupied || b.OpenRequests != 1 {
			t.Fatalf("stay summary wrong: %+v %+v", b, b.Stay)
		}
		if b.QRToken != "" {
			t.Fatal("qrToken leaked")
		}
	}
}

func TestReservationOverlapConflict(t *testing.T) {
	e := setup(t)
	g := e.guest("Ravi", "9000000001")
	rm := e.roomByNumber("201")
	nr := NewReservation{GuestID: g, RoomType: rm.Type, RoomID: &rm.ID, CheckInDate: day(5), CheckOutDate: day(8), Adults: 2, Source: "walkin"}

	var first, repeat Reservation
	if c := e.do("frontdesk", "POST", "/api/reservations", "res-key-A001", nr, &first); c != http.StatusCreated {
		t.Fatalf("create: %d", c)
	}
	if c := e.do("frontdesk", "POST", "/api/reservations", "res-key-A001", nr, &repeat); c != http.StatusOK || repeat.ID != first.ID {
		t.Fatalf("idempotent repeat: %d id=%d want %d", c, repeat.ID, first.ID)
	}
	// Overlapping range, same room, new key → 409.
	nr2 := nr
	nr2.CheckInDate, nr2.CheckOutDate = day(7), day(9)
	if c := e.do("frontdesk", "POST", "/api/reservations", "res-key-A002", nr2, nil); c != http.StatusConflict {
		t.Fatalf("overlap: want 409 got %d", c)
	}
	// Back-to-back (checkout day == next check-in) is fine.
	nr3 := nr
	nr3.CheckInDate, nr3.CheckOutDate = day(8), day(10)
	var third Reservation
	if c := e.do("frontdesk", "POST", "/api/reservations", "res-key-A003", nr3, &third); c != http.StatusCreated {
		t.Fatalf("adjacent: %d", c)
	}
	// Room of a different type → 400.
	bad := nr
	bad.RoomType = "Deluxe"
	if c := e.do("frontdesk", "POST", "/api/reservations", "res-key-A004", bad, nil); c != http.StatusBadRequest {
		t.Fatalf("type mismatch: %d", c)
	}
	// Assigning the room via PATCH to an overlapping unassigned reservation → 409.
	un := NewReservation{GuestID: g, RoomType: rm.Type, CheckInDate: day(6), CheckOutDate: day(7), Adults: 1, Source: "phone"}
	var unres Reservation
	e.do("frontdesk", "POST", "/api/reservations", "res-key-A005", un, &unres)
	if c := e.do("frontdesk", "PATCH", "/api/reservations/"+itoa(unres.ID), "", ReservationPatch{RoomID: &rm.ID}, nil); c != http.StatusConflict {
		t.Fatalf("patch overlap: %d", c)
	}
	// Cancel first (CAS), audited; second cancel with stale from → 409; then the room assignment succeeds.
	cancel := ReservationPatch{Status: &ReservationTransition{From: ResBooked, To: ResCancelled}}
	if c := e.do("frontdesk", "PATCH", "/api/reservations/"+itoa(first.ID), "", cancel, nil); c != http.StatusOK {
		t.Fatalf("cancel: %d", c)
	}
	if c := e.do("frontdesk", "PATCH", "/api/reservations/"+itoa(first.ID), "", cancel, nil); c != http.StatusConflict {
		t.Fatalf("stale cancel: %d", c)
	}
	var n int
	e.st.DB.QueryRow(`SELECT COUNT(*) FROM audit_log WHERE action='reservation.cancel' AND entity_id=?`, first.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("cancel audit entries: %d", n)
	}
	var assigned Reservation
	if c := e.do("frontdesk", "PATCH", "/api/reservations/"+itoa(unres.ID), "", ReservationPatch{RoomID: &rm.ID}, &assigned); c != http.StatusOK || assigned.RoomNumber != "201" {
		t.Fatalf("assign after cancel: %d %+v", c, assigned)
	}
	// Listing: overlap filter and cancelled exclusion.
	var list []Reservation
	e.do("frontdesk", "GET", "/api/reservations?from="+day(5)+"&to="+day(8), "", nil, &list)
	if len(list) != 1 || list[0].ID != unres.ID { // first cancelled, third starts at day 8
		t.Fatalf("list: %+v", list)
	}
	e.do("frontdesk", "GET", "/api/reservations?from="+day(5)+"&to="+day(8)+"&all=1", "", nil, &list)
	if len(list) != 2 {
		t.Fatalf("list all: %d", len(list))
	}
	if c := e.do("kitchen", "GET", "/api/reservations", "", nil, nil); c != http.StatusForbidden {
		t.Fatalf("kitchen list: %d", c)
	}
}

func TestCheckIn(t *testing.T) {
	e := setup(t)
	g := e.guest("Meera", "9000000002")
	g2 := e.guest("Kabir", "9000000003")
	rm := e.roomByNumber("301")

	var res Reservation
	e.do("frontdesk", "POST", "/api/reservations", "res-key-C001",
		NewReservation{GuestID: g, RoomType: rm.Type, CheckInDate: day(0), CheckOutDate: day(1), Adults: 2, Source: "phone"}, &res)

	// Reservation of another guest → rejected, room stays vacant (tx rolled back).
	if c := e.do("frontdesk", "POST", "/api/stays", "stay-key-C000", NewStay{RoomID: rm.ID, GuestID: g2, ReservationID: &res.ID, Adults: 1}, nil); c != http.StatusConflict {
		t.Fatalf("foreign reservation: %d", c)
	}
	if e.roomByNumber("301").Status != domain.RoomVacant {
		t.Fatal("room changed despite failed check-in")
	}

	in := NewStay{RoomID: rm.ID, GuestID: g, ReservationID: &res.ID, Adults: 2}
	var stay, again Stay
	if c := e.do("frontdesk", "POST", "/api/stays", "stay-key-C001", in, &stay); c != http.StatusCreated {
		t.Fatalf("check-in: %d", c)
	}
	if stay.TariffPaise != rm.TariffPaise || stay.RoomNumber != "301" || stay.GuestName != "Meera" || stay.Status != "active" {
		t.Fatalf("stay: %+v", stay)
	}
	if c := e.do("frontdesk", "POST", "/api/stays", "stay-key-C001", in, &again); c != http.StatusOK || again.ID != stay.ID {
		t.Fatalf("repeat: %d %d", c, again.ID)
	}
	if c := e.do("frontdesk", "POST", "/api/stays", "stay-key-C002", NewStay{RoomID: rm.ID, GuestID: g2, Adults: 1}, nil); c != http.StatusConflict {
		t.Fatalf("double check-in: want 409 got %d", c)
	}
	r, _ := getReservation(context.Background(), e.st.DB, res.ID)
	if r.Status != ResCheckedIn || r.RoomID == nil || *r.RoomID != rm.ID {
		t.Fatalf("reservation after check-in: %+v", r)
	}
	if e.roomByNumber("301").Status != domain.RoomOccupied {
		t.Fatal("room not occupied")
	}
	var active []Stay
	e.do("frontdesk", "GET", "/api/stays?status=active", "", nil, &active)
	if len(active) != 1 || active[0].ID != stay.ID {
		t.Fatalf("active stays: %+v", active)
	}
	var got Stay
	if c := e.do("frontdesk", "GET", "/api/stays/"+itoa(stay.ID), "", nil, &got); c != http.StatusOK || got.ReservationID == nil || *got.ReservationID != res.ID {
		t.Fatalf("get stay: %d %+v", c, got)
	}
	if c := e.do("frontdesk", "GET", "/api/stays/99999", "", nil, nil); c != http.StatusNotFound {
		t.Fatalf("missing stay: %d", c)
	}
	if c := e.do("frontdesk", "POST", "/api/stays", "", in, nil); c != http.StatusBadRequest {
		t.Fatalf("missing key: %d", c)
	}
}

func TestRoomPatch(t *testing.T) {
	e := setup(t)
	rm := e.roomByNumber("103")
	path := "/api/rooms/" + itoa(rm.ID)
	newTariff := int64(4000_00)

	if c := e.do("frontdesk", "PATCH", path, "", RoomPatch{TariffPaise: &newTariff}, nil); c != http.StatusForbidden {
		t.Fatalf("frontdesk tariff: want 403 got %d", c)
	}
	zero := int64(0)
	if c := e.do("owner", "PATCH", path, "", RoomPatch{TariffPaise: &zero}, nil); c != http.StatusBadRequest {
		t.Fatalf("zero tariff: %d", c)
	}
	var out domain.Room
	if c := e.do("owner", "PATCH", path, "", RoomPatch{TariffPaise: &newTariff}, &out); c != http.StatusOK || out.TariffPaise != newTariff {
		t.Fatalf("owner tariff: %d %+v", c, out)
	}
	var detail string
	if err := e.st.DB.QueryRow(`SELECT detail FROM audit_log WHERE action='tariff.change' AND entity_id=?`, rm.ID).Scan(&detail); err != nil {
		t.Fatalf("audit missing: %v", err)
	}
	var d map[string]any
	_ = json.Unmarshal([]byte(detail), &d)
	if d["oldPaise"].(float64) != float64(rm.TariffPaise) || d["newPaise"].(float64) != float64(newTariff) {
		t.Fatalf("audit detail: %s", detail)
	}

	toMaint := RoomPatch{Status: &RoomTransition{From: domain.RoomVacant, To: domain.RoomMaintenance}}
	if c := e.do("frontdesk", "PATCH", path, "", toMaint, &out); c != http.StatusOK || out.Status != domain.RoomMaintenance {
		t.Fatalf("to maintenance: %d", c)
	}
	if c := e.do("frontdesk", "PATCH", path, "", toMaint, nil); c != http.StatusConflict {
		t.Fatalf("stale move: want 409 got %d", c)
	}
	occ := RoomPatch{Status: &RoomTransition{From: domain.RoomMaintenance, To: domain.RoomOccupied}}
	if c := e.do("frontdesk", "PATCH", path, "", occ, nil); c != http.StatusBadRequest {
		t.Fatalf("illegal move: %d", c)
	}
	if c := e.do("housekeeping", "PATCH", path, "", toMaint, nil); c != http.StatusForbidden {
		t.Fatalf("housekeeping patch: %d", c)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// Front desk reservations share room-type stock with the booking widget and
// can't start in the past.
func TestReservationStockAndPastDates(t *testing.T) {
	e := setup(t)
	g := e.guest("Stock Test", "9876500011")
	res := func(key, in, out string) int {
		return e.do("frontdesk", "POST", "/api/reservations", key,
			NewReservation{GuestID: g, RoomType: "Cottage Suite", CheckInDate: in, CheckOutDate: out, Adults: 2, Source: "phone"}, nil)
	}
	for i := range 3 { // 3 Cottage Suites in the seed
		if c := res("stock-key-"+itoa(int64(i)), day(10), day(12)); c != http.StatusCreated {
			t.Fatalf("booking %d: %d", i, c)
		}
	}
	if c := res("stock-key-3", day(11), day(13)); c != http.StatusConflict {
		t.Fatalf("overbooked type: want 409, got %d", c)
	}
	if c := res("stock-key-0", day(10), day(12)); c != http.StatusOK {
		t.Fatalf("idempotent repeat: %d", c)
	}
	if c := res("stock-key-4", day(12), day(13)); c != http.StatusCreated {
		t.Fatalf("back-to-back dates: %d", c)
	}
	if c := res("stock-key-5", day(-1), day(1)); c != http.StatusBadRequest {
		t.Fatalf("past check-in: want 400, got %d", c)
	}
}
