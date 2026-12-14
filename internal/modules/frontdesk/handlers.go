package frontdesk

import (
	"net/http"

	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
)

// createdStatus is 201 for a new resource and 200 for an idempotent repeat.
func createdStatus(created bool) int {
	if created {
		return http.StatusCreated
	}
	return http.StatusOK
}

// GET /api/rooms
func (m *Module) listRooms(w http.ResponseWriter, r *http.Request) {
	list, err := m.svc.Board(r.Context())
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

// PATCH /api/rooms/{id}
func (m *Module) patchRoom(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in RoomPatch
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	by, _ := httpapi.StaffFrom(r.Context())
	room, err := m.svc.PatchRoom(r.Context(), by, id, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, room)
}

// GET /api/reservations?from=&to=&all=1
func (m *Module) listReservations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := m.svc.ListReservations(r.Context(), q.Get("from"), q.Get("to"), q.Get("all") == "1")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

// POST /api/reservations
func (m *Module) createReservation(w http.ResponseWriter, r *http.Request) {
	key, err := httpapi.IdempotencyKey(r)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in NewReservation
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	res, created, err := m.svc.CreateReservation(r.Context(), key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, createdStatus(created), res)
}

// PATCH /api/reservations/{id}
func (m *Module) patchReservation(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in ReservationPatch
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	by, _ := httpapi.StaffFrom(r.Context())
	res, err := m.svc.PatchReservation(r.Context(), by, id, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, res)
}

// POST /api/stays (check-in)
func (m *Module) checkIn(w http.ResponseWriter, r *http.Request) {
	key, err := httpapi.IdempotencyKey(r)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in NewStay
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	stay, created, err := m.svc.CheckIn(r.Context(), key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, createdStatus(created), stay)
}

// GET /api/stays?status=active
func (m *Module) listStays(w http.ResponseWriter, r *http.Request) {
	list, err := m.svc.ListStays(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

// GET /api/stays/{id}
func (m *Module) getStay(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	stay, err := m.svc.GetStay(r.Context(), id)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, stay)
}
