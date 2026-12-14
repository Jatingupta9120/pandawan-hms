// Package httpapi holds HTTP plumbing shared by every module: JSON helpers,
// error mapping, auth middleware and the module registry.
//
// A module is a type with Register(*Router). Modules are listed once in
// cmd/server/main.go (open/closed: add a module, don't edit core code).
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
)

// Module is implemented by every feature package's HTTP adapter.
type Module interface {
	Register(r *Router)
}

// Router wraps http.ServeMux with auth-aware helpers.
type Router struct {
	Mux  *http.ServeMux
	Auth Authenticator
}

// Public registers a route that needs no staff login (guest QR portal, booking widget, login).
func (r *Router) Public(pattern string, h http.HandlerFunc) { r.Mux.HandleFunc(pattern, h) }

// Staff registers a route that requires a logged-in staff member with one of roles
// (owner is always allowed). Pass no roles to allow any logged-in staff.
func (r *Router) Staff(pattern string, h http.HandlerFunc, roles ...domain.Role) {
	r.Mux.Handle(pattern, r.requireStaff(h, roles))
}

// ---- Auth ----

// Authenticator resolves a bearer token to a staff member.
type Authenticator interface {
	StaffForToken(ctx context.Context, token string) (domain.Staff, error)
}

type ctxKey struct{}

// StaffFrom returns the authenticated staff member for this request.
func StaffFrom(ctx context.Context) (domain.Staff, bool) {
	s, ok := ctx.Value(ctxKey{}).(domain.Staff)
	return s, ok
}

func (r *Router) requireStaff(next http.HandlerFunc, roles []domain.Role) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		token := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		if token == "" {
			token = req.URL.Query().Get("token") // EventSource cannot set headers
		}
		st, err := r.Auth.StaffForToken(req.Context(), token)
		if err != nil {
			WriteError(w, domain.ErrUnauthorized)
			return
		}
		if !roleAllowed(st.Role, roles) {
			WriteError(w, domain.ErrForbidden)
			return
		}
		next(w, req.WithContext(context.WithValue(req.Context(), ctxKey{}, st)))
	})
}

func roleAllowed(have domain.Role, allowed []domain.Role) bool {
	if have == domain.RoleOwner || len(allowed) == 0 {
		return true
	}
	for _, r := range allowed {
		if r == have {
			return true
		}
	}
	return false
}

// ---- JSON helpers ----

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

type errorBody struct {
	Error string `json:"error"`
}

// WriteError maps domain errors to HTTP status codes. Wrap with fmt.Errorf("%w: detail", domain.ErrX)
// to give the client a message.
func WriteError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, domain.ErrNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrConflict):
		status = http.StatusConflict
	case errors.Is(err, domain.ErrInvalid):
		status = http.StatusBadRequest
	case errors.Is(err, domain.ErrUnauthorized):
		status = http.StatusUnauthorized
	case errors.Is(err, domain.ErrForbidden):
		status = http.StatusForbidden
	}
	msg := err.Error()
	if status == http.StatusInternalServerError {
		log.Printf("internal error: %v", err)
		msg = "internal error"
	}
	WriteJSON(w, status, errorBody{Error: msg})
}

// DecodeJSON reads a JSON body (max 1 MiB) into v, rejecting unknown fields.
func DecodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.Join(domain.ErrInvalid, err)
	}
	return nil
}

// PathID parses a numeric path value such as {id}.
func PathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.Join(domain.ErrInvalid, errors.New("bad "+name))
	}
	return id, nil
}

// IdempotencyKey returns the required Idempotency-Key header (8..100 chars).
// Every create endpoint a client may retry must call this.
func IdempotencyKey(r *http.Request) (string, error) {
	k := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(k) < 8 || len(k) > 100 {
		return "", errors.Join(domain.ErrInvalid, errors.New("Idempotency-Key header required (8-100 chars)"))
	}
	return k, nil
}

// CORS allows the Expo app (web preview / dev) to call the API.
func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, PUT, DELETE, OPTIONS")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
