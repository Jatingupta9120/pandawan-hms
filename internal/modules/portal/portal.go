// Package portal is the no-app guest QR portal for rooms and garden tables.
// See docs/API.md section "portal". Every route is public: the QR token is the
// only credential, so every query is scoped to the token's room / table.
//
// Files: repo.go (SQL), service.go (rules), portal.go (HTTP), ratelimit.go,
// portal.html (embedded guest web page served at /q/{token}).
package portal

import (
	_ "embed"
	"errors"
	"fmt"
	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/ratelimit"
	"net/http"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
)

//go:embed portal.html
var portalHTML []byte

// Write-route limit per QR location.
const (
	writesPerWindow = 20
	writeWindow     = time.Minute
	maxBodyBytes    = 16 << 10
)

type Module struct {
	svc     *Service
	limiter *ratelimit.Limiter
}

func NewModule(d modules.Deps) *Module {
	return &Module{
		svc:     NewService(d.Store, d.Events, d.Config.HotelName),
		limiter: ratelimit.New(writesPerWindow, writeWindow),
	}
}

func (m *Module) Register(r *httpapi.Router) {
	r.Public("GET /q/{token}", m.page)
	r.Public("GET /api/portal/{token}", m.at(m.info))
	r.Public("GET /api/portal/{token}/orders", m.at(m.listOrders))
	r.Public("POST /api/portal/{token}/orders", m.limited(m.placeOrder))
	r.Public("POST /api/portal/{token}/requests", m.limited(m.raiseRequest))
	r.Public("PUT /api/portal/{token}/dnd", m.limited(m.setDND))
}

type locHandler func(w http.ResponseWriter, r *http.Request, loc location)

// at resolves {token} to its location (404 for unknown tokens).
func (m *Module) at(h locHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		loc, err := m.svc.Resolve(r.Context(), r.PathValue("token"))
		if err != nil {
			httpapi.WriteError(w, err)
			return
		}
		h(w, r, loc)
	}
}

// limited is `at` plus a per-location write rate limit and a small body cap.
func (m *Module) limited(h locHandler) http.HandlerFunc {
	return m.at(func(w http.ResponseWriter, r *http.Request, loc location) {
		if !m.limiter.Allow(fmt.Sprintf("%s:%d", loc.Kind, loc.ID)) {
			httpapi.WriteTooMany(w, writeWindow, "Too many requests, please wait a minute and try again")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		h(w, r, loc)
	})
}

// page serves the guest page. An unknown token still gets the page (it shows a
// friendly "not found"), but with a 404 status so it isn't treated as valid.
func (m *Module) page(w http.ResponseWriter, r *http.Request) {
	status := http.StatusOK
	if _, err := m.svc.Resolve(r.Context(), r.PathValue("token")); errors.Is(err, domain.ErrNotFound) {
		status = http.StatusNotFound
	} else if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-cache")
	h.Set("Referrer-Policy", "no-referrer") // the URL carries the QR token
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'self'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
	w.WriteHeader(status)
	_, _ = w.Write(portalHTML)
}

func (m *Module) info(w http.ResponseWriter, r *http.Request, loc location) {
	info, err := m.svc.Info(r.Context(), loc)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, info)
}

func (m *Module) listOrders(w http.ResponseWriter, r *http.Request, loc location) {
	list, err := m.svc.Orders(r.Context(), loc)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func createdStatus(created bool) int {
	if created {
		return http.StatusCreated
	}
	return http.StatusOK
}

func (m *Module) placeOrder(w http.ResponseWriter, r *http.Request, loc location) {
	key, err := httpapi.IdempotencyKey(r)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	var in NewOrder
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	o, created, err := m.svc.PlaceOrder(r.Context(), loc, key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, createdStatus(created), o)
}

func (m *Module) raiseRequest(w http.ResponseWriter, r *http.Request, loc location) {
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
	sr, created, err := m.svc.RaiseRequest(r.Context(), loc, key, in)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, createdStatus(created), sr)
}

func (m *Module) setDND(w http.ResponseWriter, r *http.Request, loc location) {
	var in struct {
		DND bool `json:"dnd"`
	}
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	if err := m.svc.SetDND(r.Context(), loc, in.DND); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]bool{"dnd": in.DND})
}
