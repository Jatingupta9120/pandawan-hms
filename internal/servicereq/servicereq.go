// Package servicereq creates service requests (housekeeping, maintenance, ...).
// Used by the guest portal, staff (housekeeping module) and checkout (billing).
package servicereq

import (
	"context"
	"errors"
	"slices"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

type New struct {
	IdempotencyKey string // natural key, e.g. client header or "checkout:<stayId>"
	RoomID         *int64
	TableID        *int64
	Type           string
	Note           string
}

// Create inserts a request once per IdempotencyKey. On a repeat it returns the
// existing request's id with created=false.
func Create(ctx context.Context, q store.Querier, in New) (id int64, created bool, err error) {
	if !slices.Contains(domain.RequestTypes, in.Type) {
		return 0, false, errors.Join(domain.ErrInvalid, errors.New("unknown request type"))
	}
	if (in.RoomID == nil) == (in.TableID == nil) {
		return 0, false, errors.Join(domain.ErrInvalid, errors.New("exactly one of roomId / tableId required"))
	}
	now := store.Now()
	res, err := q.ExecContext(ctx, `
		INSERT INTO service_requests(idempotency_key, room_id, table_id, type, note, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?) ON CONFLICT(idempotency_key) DO NOTHING`,
		in.IdempotencyKey, in.RoomID, in.TableID, in.Type, in.Note, now, now)
	if err != nil {
		return 0, false, err
	}
	if n, _ := res.RowsAffected(); n == 1 {
		id, err = res.LastInsertId()
		return id, true, err
	}
	err = q.QueryRowContext(ctx, `SELECT id FROM service_requests WHERE idempotency_key = ?`, in.IdempotencyKey).Scan(&id)
	return id, false, err
}

// Publish announces a new request (call after commit, only when created).
func Publish(p events.Publisher, id int64) {
	p.Publish(events.Event{Topic: events.TopicRequests, Type: "request.created", Data: map[string]any{"id": id}})
}
