// Package frontdesk owns rooms (board, manual status, tariff), reservations
// and check-in (stays). See docs/API.md section "frontdesk".
//
// Layout: types.go (JSON shapes + rule tables), repo.go (SQL), service.go
// (rules + transactions), handlers.go (HTTP).
package frontdesk

import (
	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
)

type Module struct{ svc *Service }

func NewModule(d modules.Deps) *Module { return &Module{svc: NewService(d.Store, d.Events)} }

// Register wires this module's routes (owner is always allowed by the router).
func (m *Module) Register(r *httpapi.Router) {
	fd := domain.RoleFrontDesk
	r.Staff("GET /api/rooms", m.listRooms) // any staff
	r.Staff("PATCH /api/rooms/{id}", m.patchRoom, fd)
	r.Staff("GET /api/reservations", m.listReservations, fd)
	r.Staff("POST /api/reservations", m.createReservation, fd)
	r.Staff("PATCH /api/reservations/{id}", m.patchReservation, fd)
	r.Staff("POST /api/stays", m.checkIn, fd)
	r.Staff("GET /api/stays", m.listStays, fd)
	r.Staff("GET /api/stays/{id}", m.getStay, fd)
}
