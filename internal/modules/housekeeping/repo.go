package housekeeping

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// ServiceRequest mirrors app/src/lib/types.ts ServiceRequest.
type ServiceRequest struct {
	ID           int64                `json:"id"`
	RoomID       *int64               `json:"roomId,omitempty"`
	RoomNumber   string               `json:"roomNumber,omitempty"`
	TableID      *int64               `json:"tableId,omitempty"`
	TableLabel   string               `json:"tableLabel,omitempty"`
	Type         string               `json:"type"`
	Note         string               `json:"note"`
	Status       domain.RequestStatus `json:"status"`
	AssignedTo   *int64               `json:"assignedTo,omitempty"`
	AssignedName string               `json:"assignedName,omitempty"`
	CreatedAt    string               `json:"createdAt"`
	UpdatedAt    string               `json:"updatedAt"`
}

// priorityTypes are listed first within the open queue (room turnover and
// breakdowns block revenue). Extend here, not in the query.
var priorityTypes = []string{"checkout_clean", "maintenance"}

const selectRequest = `
	SELECT r.id, r.room_id, COALESCE(rm.number, ''), r.table_id, COALESCE(t.label, ''),
	       r.type, r.note, r.status, r.assigned_to, COALESCE(s.name, ''), r.created_at, r.updated_at
	FROM service_requests r
	LEFT JOIN rooms rm ON rm.id = r.room_id
	LEFT JOIN garden_tables t ON t.id = r.table_id
	LEFT JOIN staff s ON s.id = r.assigned_to`

func scanRequest(sc interface{ Scan(...any) error }) (ServiceRequest, error) {
	var (
		sr                       ServiceRequest
		roomID, tableID, assignd sql.NullInt64
	)
	err := sc.Scan(&sr.ID, &roomID, &sr.RoomNumber, &tableID, &sr.TableLabel,
		&sr.Type, &sr.Note, &sr.Status, &assignd, &sr.AssignedName, &sr.CreatedAt, &sr.UpdatedAt)
	if err != nil {
		return sr, err
	}
	sr.RoomID = nullPtr(roomID)
	sr.TableID = nullPtr(tableID)
	sr.AssignedTo = nullPtr(assignd)
	return sr, nil
}

func nullPtr(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	v := n.Int64
	return &v
}

func getRequest(ctx context.Context, q store.Querier, id int64) (ServiceRequest, error) {
	sr, err := scanRequest(q.QueryRowContext(ctx, selectRequest+` WHERE r.id = ?`, id))
	return sr, store.NotFound(err)
}

func queryRequests(ctx context.Context, q store.Querier, where, order string, args ...any) ([]ServiceRequest, error) {
	rows, err := q.QueryContext(ctx, selectRequest+` WHERE `+where+` ORDER BY `+order, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ServiceRequest{}
	for rows.Next() {
		sr, err := scanRequest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, sr)
	}
	return out, rows.Err()
}

// listOpen returns open/in_progress requests: priority types first, then oldest first.
func listOpen(ctx context.Context, q store.Querier) ([]ServiceRequest, error) {
	ph := strings.TrimSuffix(strings.Repeat("?,", len(priorityTypes)), ",")
	args := []any{domain.RequestOpen, domain.RequestInProgress}
	for _, t := range priorityTypes {
		args = append(args, t)
	}
	return queryRequests(ctx, q, `r.status IN (?, ?)`,
		`CASE WHEN r.type IN (`+ph+`) THEN 0 ELSE 1 END, r.created_at, r.id`, args...)
}

// listCreatedBetween returns requests created in [from, to) (RFC3339 UTC), newest first.
func listCreatedBetween(ctx context.Context, q store.Querier, from, to string) ([]ServiceRequest, error) {
	return queryRequests(ctx, q, `r.created_at >= ? AND r.created_at < ?`,
		`r.created_at DESC, r.id DESC`, from, to)
}

func exists(ctx context.Context, q store.Querier, query string, args ...any) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, query, args...).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func roomExists(ctx context.Context, q store.Querier, id int64) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM rooms WHERE id = ?`, id)
}

func tableExists(ctx context.Context, q store.Querier, id int64) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM garden_tables WHERE id = ?`, id)
}

func activeStaffExists(ctx context.Context, q store.Querier, id int64) (bool, error) {
	return exists(ctx, q, `SELECT 1 FROM staff WHERE id = ? AND active = 1`, id)
}

// setStatus is the compare-and-set status move; assignedTo nil keeps the current assignee.
func setStatus(ctx context.Context, q store.Querier, id int64, from, to domain.RequestStatus, assignedTo *int64) error {
	return store.CompareAndSet(ctx, q, `
		UPDATE service_requests SET status = ?, assigned_to = COALESCE(?, assigned_to), updated_at = ?
		WHERE id = ? AND status = ?`, to, assignedTo, store.Now(), id, from)
}
