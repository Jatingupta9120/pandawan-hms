// Package folio is the shared ledger of charges on a stay. Kitchen (food on
// delivery), front desk (room nights) and billing (discounts, invoice) all post
// here. Each line carries a natural-key `ref`, so posting is claim-once:
// re-posting the same ref is a no-op, never a double charge.
package folio

import (
	"context"
	"net/http"

	"github.com/kiwileaf/pandawan-hms/internal/billing"
	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/httpapi"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// Line is the input for a new folio line.
type Line struct {
	StayID      int64
	Ref         string // natural key, e.g. "order:12", "room:5", "discount:<key>"
	Kind        domain.FolioKind
	Description string
	AmountPaise domain.Paise
}

// Post inserts a folio line once. GST rate and HSN/SAC are derived from the
// kind via billing.RateFor (single source of truth). Returns posted=false when
// the ref already existed (idempotent retry). Pass a *sql.Tx as q to post
// inside a larger transaction.
func Post(ctx context.Context, q store.Querier, l Line, roomTariffPaise domain.Paise) (posted bool, err error) {
	rate := billing.RateFor(l.Kind, roomTariffPaise)
	res, err := q.ExecContext(ctx, `
		INSERT INTO folio_lines(stay_id, ref, kind, description, amount_paise, gst_rate_bp, hsn_sac, created_at)
		VALUES (?,?,?,?,?,?,?,?) ON CONFLICT(ref) DO NOTHING`,
		l.StayID, l.Ref, l.Kind, l.Description, l.AmountPaise, rate.BP, rate.HSNSAC, store.Now())
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// List returns all lines on a stay in posting order.
func List(ctx context.Context, q store.Querier, stayID int64) ([]domain.FolioLine, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT id, stay_id, ref, kind, description, amount_paise, gst_rate_bp, hsn_sac, created_at
		FROM folio_lines WHERE stay_id = ? ORDER BY id`, stayID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.FolioLine{}
	for rows.Next() {
		var l domain.FolioLine
		if err := rows.Scan(&l.ID, &l.StayID, &l.Ref, &l.Kind, &l.Description, &l.AmountPaise, &l.GSTRateBP, &l.HSNSAC, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// ---- HTTP: read-only folio view (front desk / owner) ----

type Module struct{ st *store.Store }

func NewModule(st *store.Store) *Module { return &Module{st: st} }

func (m *Module) Register(r *httpapi.Router) {
	r.Staff("GET /api/stays/{id}/folio", m.get, domain.RoleFrontDesk)
}

func (m *Module) get(w http.ResponseWriter, r *http.Request) {
	id, err := httpapi.PathID(r, "id")
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	lines, err := List(r.Context(), m.st.DB, id)
	if err != nil {
		httpapi.WriteError(w, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, map[string]any{"lines": lines, "totals": billing.Compute(lines)})
}
