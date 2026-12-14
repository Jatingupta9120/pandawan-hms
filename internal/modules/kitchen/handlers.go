package kitchen

import (
	"net/http"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
)

// GET /api/orders?scope=active|today
func (m *Module) listOrders(w http.ResponseWriter, r *http.Request) {
	list, err := m.svc.ListOrders(r.Context(), r.URL.Query().Get("scope"))
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

// PATCH /api/orders/{id} {from, to}
func (m *Module) patchOrder(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in struct {
		From domain.OrderStatus `json:"from"`
		To   domain.OrderStatus `json:"to"`
	}
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	o, err := m.svc.ChangeOrderStatus(r.Context(), id, in.From, in.To)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, o)
}

// GET /api/menu
func (m *Module) listMenu(w http.ResponseWriter, r *http.Request) {
	list, err := m.svc.ListMenu(r.Context())
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

// POST /api/menu (Idempotency-Key; deduped on name+category)
func (m *Module) createMenuItem(w http.ResponseWriter, r *http.Request) {
	if _, err := httpapi.IdempotencyKey(r); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in struct {
		Name       string       `json:"name"`
		Category   string       `json:"category"`
		PricePaise domain.Paise `json:"pricePaise"`
		Veg        *bool        `json:"veg"`
		Available  *bool        `json:"available"`
	}
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	item := MenuItem{Name: in.Name, Category: in.Category, PricePaise: in.PricePaise, Veg: true, Available: true}
	if in.Veg != nil {
		item.Veg = *in.Veg
	}
	if in.Available != nil {
		item.Available = *in.Available
	}
	out, created, err := m.svc.CreateMenuItem(r.Context(), item)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, out)
}

// PATCH /api/menu/{id}
func (m *Module) patchMenuItem(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var p MenuPatch
	if err := httpapi.DecodeJSON(r, &p); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	staff, _ := httpapi.StaffFrom(r.Context())
	out, err := m.svc.UpdateMenuItem(r.Context(), staff, id, p)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, out)
}
