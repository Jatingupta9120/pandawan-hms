package billing

import (
	"net/http"

	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
)

// created picks 201 for a new resource and 200 for an idempotent repeat.
func created(isNew bool) int {
	if isNew {
		return http.StatusCreated
	}
	return http.StatusOK
}

// createInput reads the common parts of an idempotent POST on /api/stays/{id}/...
func createInput(r *http.Request, body any) (stayID int64, key string, staffID int64, err error) {
	if stayID, err = httpapi.PathID(r, "id"); err != nil {
		return
	}
	if key, err = httpapi.IdempotencyKey(r); err != nil {
		return
	}
	if err = httpapi.DecodeJSON(r, body); err != nil {
		return
	}
	st, _ := httpapi.StaffFrom(r.Context())
	return stayID, key, st.ID, nil
}

func (m *Module) addCharge(w http.ResponseWriter, r *http.Request) {
	var in ChargeInput
	stayID, key, staffID, err := createInput(r, &in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	line, isNew, err := m.svc.AddCharge(r.Context(), staffID, stayID, key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, created(isNew), line)
}

func (m *Module) addDiscount(w http.ResponseWriter, r *http.Request) {
	var in DiscountInput
	stayID, key, staffID, err := createInput(r, &in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	line, isNew, err := m.svc.AddDiscount(r.Context(), staffID, stayID, key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, created(isNew), line)
}

func (m *Module) deleteLine(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	st, _ := httpapi.StaffFrom(r.Context())
	line, err := m.svc.DeleteLine(r.Context(), st.ID, id)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, line)
}

func (m *Module) checkout(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in CheckoutInput
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	st, _ := httpapi.StaffFrom(r.Context())
	inv, isNew, err := m.svc.Checkout(r.Context(), st.ID, id, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, created(isNew), inv)
}

func (m *Module) listInvoices(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := m.svc.ListInvoices(r.Context(), q.Get("from"), q.Get("to"))
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func (m *Module) getInvoice(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	inv, err := getInvoice(r.Context(), m.d.Store.DB, id)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, inv)
}

func (m *Module) invoiceHTML(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	page, err := m.renderInvoice(r.Context(), id)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer") // the staff token may be in the URL
	h.Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(page)
}

func (m *Module) listBanquets(w http.ResponseWriter, r *http.Request) {
	list, err := listBanquets(r.Context(), m.d.Store.DB)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func (m *Module) createBanquet(w http.ResponseWriter, r *http.Request) {
	key, err := httpapi.IdempotencyKey(r)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in NewBanquet
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	st, _ := httpapi.StaffFrom(r.Context())
	b, isNew, err := m.svc.CreateBanquet(r.Context(), st.ID, key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, created(isNew), b)
}

func (m *Module) invoiceBanquet(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in BanquetInvoiceInput
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	st, _ := httpapi.StaffFrom(r.Context())
	inv, isNew, err := m.svc.InvoiceBanquet(r.Context(), st.ID, id, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, created(isNew), inv)
}

func (m *Module) getFolio(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	view, err := m.svc.Folio(r.Context(), id)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, view)
}
