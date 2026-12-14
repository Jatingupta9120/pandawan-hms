// Package housekeeping: service requests and task routing (docs/API.md "housekeeping").
//
// Layout: repo.go (SQL), service.go (rules), housekeeping.go (HTTP).
package housekeeping

import (
	"net/http"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
)

type Module struct{ svc *Service }

func NewModule(d modules.Deps) *Module { return &Module{svc: NewService(d.Store, d.Events)} }

func (m *Module) Register(r *httpapi.Router) {
	r.Staff("GET /api/requests", m.list, domain.RoleHousekeeping, domain.RoleFrontDesk)
	r.Staff("POST /api/requests", m.create)
	r.Staff("PATCH /api/requests/{id}", m.patch, domain.RoleHousekeeping)
}

func (m *Module) list(w http.ResponseWriter, r *http.Request) {
	list, err := m.svc.List(r.Context(), Scope(r.URL.Query().Get("scope")))
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func (m *Module) create(w http.ResponseWriter, r *http.Request) {
	key, err := httpapi.IdempotencyKey(r)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in NewRequest
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	sr, created, err := m.svc.Create(r.Context(), key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, sr)
}

func (m *Module) patch(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in Transition
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	caller, _ := httpapi.StaffFrom(r.Context())
	sr, err := m.svc.Transition(r.Context(), id, caller, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, sr)
}
