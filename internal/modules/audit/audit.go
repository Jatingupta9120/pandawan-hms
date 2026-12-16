// Package audit records owner-visible changes (discounts, folio edits, tariff
// changes, cancellations) and serves the audit log to the owner.
package audit

import (
	"context"
	"encoding/json"
	"net/http"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type Entry struct {
	ID        int64           `json:"id"`
	StaffID   *int64          `json:"staffId"`
	StaffName string          `json:"staffName"`
	Action    string          `json:"action"`
	Entity    string          `json:"entity"`
	EntityID  int64           `json:"entityId"`
	Detail    json.RawMessage `json:"detail"`
	CreatedAt string          `json:"createdAt"`
}

// Record writes an audit entry. Call it inside the same transaction as the change.
// SystemStaff is the staffID for actions no staff member took (guest actions).
const SystemStaff int64 = 0

func Record(ctx context.Context, q store.Querier, staffID int64, action, entity string, entityID int64, detail any) error {
	b, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	var by any = staffID
	if staffID == SystemStaff {
		by = nil // shown as "System" (e.g. a guest booking from the web widget)
	}
	_, err = q.ExecContext(ctx, `
		INSERT INTO audit_log(staff_id, action, entity, entity_id, detail, created_at) VALUES (?,?,?,?,?,?)`,
		by, action, entity, entityID, string(b), store.Now())
	return err
}

type Module struct{ st *store.Store }

func NewModule(st *store.Store) *Module { return &Module{st: st} }

func (m *Module) Register(r *httpapi.Router) {
	r.Staff("GET /api/audit", m.list, domain.RoleOwner)
}

// GET /api/audit — latest 200 entries
func (m *Module) list(w http.ResponseWriter, r *http.Request) {
	rows, err := m.st.DB.QueryContext(r.Context(), `
		SELECT a.id, a.staff_id, COALESCE(s.name,''), a.action, a.entity, a.entity_id, a.detail, a.created_at
		FROM audit_log a LEFT JOIN staff s ON s.id = a.staff_id ORDER BY a.id DESC LIMIT 200`)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var detail string
		if err := rows.Scan(&e.ID, &e.StaffID, &e.StaffName, &e.Action, &e.Entity, &e.EntityID, &detail, &e.CreatedAt); err != nil {
			httpapi.WriteError(w, err)
			return
		}
		e.Detail = json.RawMessage(detail)
		out = append(out, e)
	}
	httpapi.WriteJSON(w, http.StatusOK, out)
}
