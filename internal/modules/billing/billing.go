// Package billing owns folio adjustments (service charges, discounts, owner
// deletes), checkout with a frozen GST tax invoice, invoice listing/printing
// and banquet billing. See docs/API.md section "billing".
//
// Layout: repo.go (SQL), service.go / invoice.go (rules), handlers.go (HTTP),
// render.go + invoice.html (printable invoice), words.go and dates.go (pure
// helpers). All GST math goes through internal/billing (RateFor, Compute).
package billing

import (
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
)

type Module struct {
	d   modules.Deps
	svc *Service
}

func NewModule(d modules.Deps) *Module {
	return &Module{d: d, svc: &Service{st: d.Store, pub: d.Events, now: time.Now}}
}

// Register wires this module's routes.
func (m *Module) Register(r *httpapi.Router) {
	fd := domain.RoleFrontDesk
	r.Staff("GET /api/stays/{id}/folio", m.getFolio, fd)
	r.Staff("POST /api/stays/{id}/charges", m.addCharge, fd)
	r.Staff("POST /api/stays/{id}/discount", m.addDiscount, fd)
	r.Staff("DELETE /api/folio-lines/{id}", m.deleteLine, domain.RoleOwner)
	r.Staff("POST /api/stays/{id}/checkout", m.checkout, fd)
	r.Staff("GET /api/invoices", m.listInvoices, fd)
	r.Staff("GET /api/invoices/{id}", m.getInvoice, fd)
	r.StaffURLToken("GET /api/invoices/{id}/html", m.invoiceHTML, fd)
	r.Staff("GET /api/banquets", m.listBanquets, fd)
	r.Staff("POST /api/banquets", m.createBanquet, fd)
	r.Staff("POST /api/banquets/{id}/invoice", m.invoiceBanquet, fd)
}
