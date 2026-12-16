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
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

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
	r.Mux.Handle(pattern, r.requireStaff(h, roles, false))
}

// StaffURLToken is Staff for GET routes a browser or EventSource opens directly
// (live stream, printable pages, images), which can't send an Authorization
// header: they also accept ?token=. Keep this list short; tokens in URLs can
// end up in logs.
func (r *Router) StaffURLToken(pattern string, h http.HandlerFunc, roles ...domain.Role) {
	r.Mux.Handle(pattern, r.requireStaff(h, roles, true))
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

func (r *Router) requireStaff(next http.HandlerFunc, roles []domain.Role, urlToken bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		token := strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer ")
		if token == "" && urlToken {
			token = req.URL.Query().Get("token")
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
	msg := clientMessage(err)
	if status == http.StatusInternalServerError {
		log.Printf("internal error: %v", err)
		msg = "internal error"
	}
	WriteJSON(w, status, errorBody{Error: msg})
}

// domainSentinels are the kind markers that map to a status code; clients get
// the detail that accompanies them, not the marker itself.
var domainSentinels = []error{domain.ErrNotFound, domain.ErrConflict, domain.ErrInvalid, domain.ErrUnauthorized, domain.ErrForbidden}

// clientMessage turns errors.Join(domain.ErrX, detail) and
// fmt.Errorf("%w: detail", domain.ErrX) into "detail" (one line), and keeps
// the sentinel text when there is no detail.
func clientMessage(err error) string {
	joined, ok := err.(interface{ Unwrap() []error })
	if !ok {
		// fmt.Errorf("%w: detail", domain.ErrX) → "detail".
		msg := err.Error()
		for _, s := range domainSentinels {
			if rest, found := strings.CutPrefix(msg, s.Error()+": "); found && errors.Is(err, s) {
				return rest
			}
		}
		return msg
	}
	parts := []string{}
	for _, e := range joined.Unwrap() {
		if e == nil || slices.Contains(domainSentinels, e) {
			continue
		}
		parts = append(parts, clientMessage(e))
	}
	if len(parts) == 0 {
		return strings.ReplaceAll(err.Error(), "\n", ": ")
	}
	return strings.Join(parts, "; ")
}

// DecodeJSON reads a JSON body (max 1 MiB) into v, rejecting unknown fields.
func DecodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return errors.Join(domain.ErrInvalid, errors.New(decodeMessage(err)))
	}
	return nil
}

// decodeMessage explains a JSON decode failure without Go type names.
func decodeMessage(err error) string {
	var typeErr *json.UnmarshalTypeError
	var syntaxErr *json.SyntaxError
	var tooBig *http.MaxBytesError
	switch {
	case errors.As(err, &typeErr) && typeErr.Field != "":
		return fmt.Sprintf("field %q must be a %s", typeErr.Field, jsonKind(typeErr.Type.Kind().String()))
	case errors.As(err, &typeErr):
		return "request body has the wrong shape"
	case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
		return "request body is not valid JSON"
	case errors.Is(err, io.EOF):
		return "request body is empty"
	case errors.As(err, &tooBig):
		return "request body is too large"
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return "unknown field " + strings.TrimPrefix(err.Error(), "json: unknown field ")
	}
	return "invalid request body"
}

// jsonKind names a Go kind the way a JSON client thinks of it.
func jsonKind(k string) string {
	switch {
	case k == "string":
		return "string"
	case k == "bool":
		return "boolean"
	case strings.HasPrefix(k, "int"), strings.HasPrefix(k, "uint"), strings.HasPrefix(k, "float"):
		return "number"
	case k == "slice", k == "array":
		return "list"
	}
	return "object"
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

// ClientIP is the caller's IP for rate limiting. trustedHeader names a header
// that the hosting proxy sets and overwrites (Render: CF-Connecting-IP, set by
// Cloudflare); when it is empty or absent the TCP peer address is used. Never
// trust a header the client can set directly, such as X-Forwarded-For.
func ClientIP(r *http.Request, trustedHeader string) string {
	if trustedHeader != "" {
		if v := strings.TrimSpace(strings.Split(r.Header.Get(trustedHeader), ",")[0]); v != "" {
			return v
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// WriteTooMany answers a rate-limited request with 429 and Retry-After.
func WriteTooMany(w http.ResponseWriter, retryAfter time.Duration, msg string) {
	w.Header().Set("Retry-After", strconv.Itoa(int(retryAfter.Seconds())))
	WriteJSON(w, http.StatusTooManyRequests, errorBody{Error: msg})
}

// SecurityHeaders sets headers every response should carry. Pages that need
// more (CSP, frame rules) set their own; framing is left to each page because
// the booking widget is meant to be iframed on the hotel website.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")                // QR, staff tokens and invoice links live in URLs
		h.Set("Strict-Transport-Security", "max-age=31536000") // ignored by browsers over plain HTTP
		next.ServeHTTP(w, r)
	})
}
