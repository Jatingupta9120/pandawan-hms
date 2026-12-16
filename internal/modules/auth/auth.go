// Package auth: staff PIN login and session tokens.
// This is the reference module layout every feature module follows:
//
//	repo (SQL) -> service (rules) -> handlers (HTTP) in one package,
//	exposing New(...) httpapi.Module for registration in main.go.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"github.com/kiwileaf/pandawan-hms/internal/ratelimit"
	"net/http"
	"strconv"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

const sessionTTL = 7 * 24 * time.Hour

// HashPIN hashes a staff PIN (SHA-256 salted with the staff id). A 4-6 digit
// PIN can't resist an offline attack on a stolen DB whatever the hash, so the
// real protection is the login throttle below; keep the DB private.
func HashPIN(staffID int64, pin string) string {
	sum := sha256.Sum256([]byte("pandawan:" + strconv.FormatInt(staffID, 10) + ":" + pin))
	return hex.EncodeToString(sum[:])
}

type Service struct{ st *store.Store }

func New(st *store.Store) *Service { return &Service{st: st} }

// StaffForToken implements httpapi.Authenticator.
func (s *Service) StaffForToken(ctx context.Context, token string) (domain.Staff, error) {
	if token == "" {
		return domain.Staff{}, domain.ErrUnauthorized
	}
	var st domain.Staff
	err := s.st.DB.QueryRowContext(ctx, `
		SELECT s.id, s.name, s.role FROM sessions x JOIN staff s ON s.id = x.staff_id
		WHERE x.token = ? AND x.expires_at > ? AND s.active = 1`, token, store.Now(),
	).Scan(&st.ID, &st.Name, &st.Role)
	if err != nil {
		return domain.Staff{}, domain.ErrUnauthorized
	}
	return st, nil
}

func (s *Service) Login(ctx context.Context, staffID int64, pin string) (string, domain.Staff, error) {
	var st domain.Staff
	var hash string
	err := s.st.DB.QueryRowContext(ctx,
		`SELECT id, name, role, pin_hash FROM staff WHERE id = ? AND active = 1`, staffID,
	).Scan(&st.ID, &st.Name, &st.Role, &hash)
	if err != nil || subtle.ConstantTimeCompare([]byte(hash), []byte(HashPIN(staffID, pin))) != 1 {
		return "", domain.Staff{}, domain.ErrUnauthorized
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	token := hex.EncodeToString(b)
	_, err = s.st.DB.ExecContext(ctx, `INSERT INTO sessions(token, staff_id, expires_at) VALUES (?,?,?)`,
		token, st.ID, time.Now().Add(sessionTTL).UTC().Format(time.RFC3339))
	return token, st, err
}

func (s *Service) ListStaff(ctx context.Context) ([]domain.Staff, error) {
	rows, err := s.st.DB.QueryContext(ctx, `SELECT id, name, role FROM staff WHERE active = 1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Staff{}
	for rows.Next() {
		var st domain.Staff
		if err := rows.Scan(&st.ID, &st.Name, &st.Role); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// ---- HTTP ----

// Wrong-PIN throttle. Per staff account from one IP, and per account overall
// (so a 4-digit PIN can't be brute-forced by rotating IPs). A success clears
// the caller's own counter.
const (
	FailsPerCaller  = 5
	FailsPerAccount = 20
	failWindow      = 15 * time.Minute
)

type Module struct {
	svc         *Service
	ipHeader    string // proxy-set client IP header (config.ClientIPHeader)
	callerFails *ratelimit.Limiter
	accountFail *ratelimit.Limiter
}

func NewModule(svc *Service, ipHeader string) *Module {
	return &Module{svc: svc, ipHeader: ipHeader,
		callerFails: ratelimit.New(FailsPerCaller, failWindow),
		accountFail: ratelimit.New(FailsPerAccount, failWindow)}
}

func (m *Module) Register(r *httpapi.Router) {
	r.Public("GET /api/auth/staff", m.listStaff) // login screen: pick your name
	r.Public("POST /api/auth/login", m.login)
	r.Staff("GET /api/auth/me", m.me)
}

func (m *Module) listStaff(w http.ResponseWriter, r *http.Request) {
	list, err := m.svc.ListStaff(r.Context())
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, list)
}

func (m *Module) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		StaffID int64  `json:"staffId"`
		PIN     string `json:"pin"`
	}
	if err := httpapi.DecodeJSON(r, &in); err != nil {
		httpapi.WriteError(w, err)
		return
	}
	account := strconv.FormatInt(in.StaffID, 10)
	caller := account + "@" + httpapi.ClientIP(r, m.ipHeader)
	if m.callerFails.Blocked(caller) || m.accountFail.Blocked(account) {
		httpapi.WriteTooMany(w, failWindow, "too many wrong PINs, try again in 15 minutes")
		return
	}
	token, st, err := m.svc.Login(r.Context(), in.StaffID, in.PIN)
	if err != nil {
		m.callerFails.Allow(caller)
		m.accountFail.Allow(account)
		httpapi.WriteError(w, errors.Join(domain.ErrUnauthorized, errors.New("wrong PIN")))
		return
	}
	m.callerFails.Reset(caller)
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"token": token, "staff": st})
}

func (m *Module) me(w http.ResponseWriter, r *http.Request) {
	st, _ := httpapi.StaffFrom(r.Context())
	httpapi.WriteJSON(w, http.StatusOK, st)
}
