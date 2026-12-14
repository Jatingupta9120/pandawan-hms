// Package kitchen owns the KOT board (order status changes, food posted to the
// guest folio on delivery) and the menu. See docs/API.md section "kitchen".
//
// Layout: repo.go (SQL), service.go (rules + transactions), handlers.go (HTTP).
package kitchen

import (
	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
)

type Module struct {
	svc *Service
}

func NewModule(d modules.Deps) *Module { return &Module{svc: NewService(d.Store, d.Events)} }

// Register wires this module's routes (owner is always allowed by the router).
func (m *Module) Register(r *httpapi.Router) {
	r.Staff("GET /api/orders", m.listOrders, domain.RoleKitchen, domain.RoleFrontDesk)
	r.Staff("PATCH /api/orders/{id}", m.patchOrder, domain.RoleKitchen)
	r.Staff("GET /api/menu", m.listMenu)
	r.Staff("POST /api/menu", m.createMenuItem, domain.RoleOwner)
	r.Staff("PATCH /api/menu/{id}", m.patchMenuItem, domain.RoleKitchen)
}
