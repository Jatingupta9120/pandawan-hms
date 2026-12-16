// Package booking: zero-commission direct booking widget, QR code generation
// for the guest portal, and the owner's "today" report. See docs/API.md
// section "booking, QR & reports".
//
// Layout: repo.go (SQL) -> service.go (rules) -> handlers.go (HTTP);
// pages.go holds the embedded HTML.
package booking

import (
	"github.com/kiwileaf/pandawan-hms/internal/ratelimit"
	"net/http"
	"strings"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
)

// Public booking submissions allowed per client IP per minute.
const (
	bookingsPerWindow = 5
	bookingWindow     = time.Minute
)

type Module struct {
	svc      *Service
	limiter  *ratelimit.Limiter
	ipHeader string // proxy-set client IP header (config.ClientIPHeader)
}

func NewModule(d modules.Deps) *Module {
	return &Module{svc: NewService(d), limiter: ratelimit.New(bookingsPerWindow, bookingWindow), ipHeader: d.Config.ClientIPHeader}
}

func (m *Module) Register(r *httpapi.Router) {
	r.Public("GET /book", m.bookPage)
	r.Public("GET /api/public/availability", m.availability)
	r.Public("POST /api/public/bookings", m.createBooking)

	r.Staff("GET /api/qr", m.listQR, domain.RoleOwner)
	r.StaffURLToken("GET /api/qr/sheet", m.qrSheet, domain.RoleOwner) // exact path beats {file}
	r.StaffURLToken("GET /api/qr/{file}", m.qrPNG, domain.RoleOwner)  // {token}.png (mux can't match a suffix)

	r.Staff("GET /api/reports/today", m.today, domain.RoleOwner)
}

func (m *Module) availability(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := m.svc.Availability(r.Context(), q.Get("checkIn"), q.Get("checkOut"))
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func (m *Module) createBooking(w http.ResponseWriter, r *http.Request) {
	if !m.limiter.Allow(httpapi.ClientIP(r, m.ipHeader)) {
		httpapi.WriteTooMany(w, bookingWindow, "too many requests, please try again in a minute")
		return
	}
	key, err := httpapi.IdempotencyKey(r)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in PublicBooking
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	res, created, err := m.svc.CreateBooking(r.Context(), key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpapi.WriteJSON(w, status, res)
}

func (m *Module) listQR(w http.ResponseWriter, r *http.Request) {
	list, err := m.svc.QRCodes(r.Context())
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func (m *Module) qrPNG(w http.ResponseWriter, r *http.Request) {
	token, ok := strings.CutSuffix(r.PathValue("file"), ".png")
	if !ok || token == "" {
		httpapi.WriteError(w, domain.ErrNotFound)
		return
	}
	png, err := m.svc.QRPNG(r.Context(), token)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=86400")
	_, _ = w.Write(png)
}

func (m *Module) qrSheet(w http.ResponseWriter, r *http.Request) {
	list, err := m.svc.QRCodes(r.Context())
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	// Image requests from the browser carry no Authorization header, so pass
	// the staff token on through ?token= (same token this request used).
	authToken := r.URL.Query().Get("token")
	if authToken == "" {
		authToken = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	writeHTML(w)
	if err := sheetTmpl.Execute(w, sheetData{HotelName: m.svc.d.Config.HotelName, Codes: list, AuthToken: authToken}); err != nil {
		httpapi.WriteError(w, err)
	}
}

func (m *Module) today(w http.ResponseWriter, r *http.Request) {
	rep, err := m.svc.TodayReport(r.Context())
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, rep)
}

func (m *Module) bookPage(w http.ResponseWriter, _ *http.Request) {
	// Deliberately no X-Frame-Options: the widget is meant to be iframed on the hotel website.
	writeHTML(w)
	_, _ = w.Write(bookingHTML)
}

func writeHTML(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
}
