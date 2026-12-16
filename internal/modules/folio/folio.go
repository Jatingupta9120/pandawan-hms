// Package folio is the shared ledger of charges on a stay. Kitchen (food on
// delivery), front desk (room nights) and billing (discounts, invoice) all post
// here. Each line carries a natural-key `ref`, so posting is claim-once:
// re-posting the same ref is a no-op, never a double charge.
package folio

import (
	"context"

	"github.com/kiwileaf/pandawan-hms/internal/billing"
	"github.com/kiwileaf/pandawan-hms/internal/domain"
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
// the ref already exists or was deleted (idempotent retry; see Voided). Pass a
// *sql.Tx as q to post inside a larger transaction.
func Post(ctx context.Context, q store.Querier, l Line, roomTariffPaise domain.Paise) (posted bool, err error) {
	rate := billing.RateFor(l.Kind, roomTariffPaise)
	res, err := q.ExecContext(ctx, `
		INSERT INTO folio_lines(stay_id, ref, kind, description, amount_paise, gst_rate_bp, hsn_sac, created_at)
		SELECT ?,?,?,?,?,?,?,? WHERE NOT EXISTS (SELECT 1 FROM folio_line_voids WHERE ref = ?)
		ON CONFLICT(ref) DO NOTHING`,
		l.StayID, l.Ref, l.Kind, l.Description, l.AmountPaise, rate.BP, rate.HSNSAC, store.Now(), l.Ref)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// Void deletes a line and remembers its ref so it can never be posted again.
func Void(ctx context.Context, q store.Querier, line domain.FolioLine) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM folio_lines WHERE id = ?`, line.ID); err != nil {
		return err
	}
	_, err := q.ExecContext(ctx, `INSERT INTO folio_line_voids(ref, stay_id, deleted_at) VALUES (?,?,?)
		ON CONFLICT(ref) DO NOTHING`, line.Ref, line.StayID, store.Now())
	return err
}

// Voided reports whether a line with this ref was deleted.
func Voided(ctx context.Context, q store.Querier, ref string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM folio_line_voids WHERE ref = ?`, ref).Scan(&n)
	return n > 0, err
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
