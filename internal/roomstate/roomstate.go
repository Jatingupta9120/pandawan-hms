// Package roomstate is the one place room status changes are written.
// Front desk (check-in → occupied), billing (checkout → dirty) and
// housekeeping (clean done → vacant) all go through SetStatus.
package roomstate

import (
	"context"
	"fmt"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// SetStatus moves a room from -> to with compare-and-set. Returns
// domain.ErrConflict if the room is not currently in `from`.
func SetStatus(ctx context.Context, q store.Querier, roomID int64, from, to domain.RoomStatus) error {
	err := store.CompareAndSet(ctx, q, `UPDATE rooms SET status = ? WHERE id = ? AND status = ?`, to, roomID, from)
	if err != nil {
		return fmt.Errorf("%w: room is not %s", err, from)
	}
	return nil
}

// Publish announces a room change (call after the transaction commits).
func Publish(p events.Publisher, roomID int64, status domain.RoomStatus) {
	p.Publish(events.Event{Topic: events.TopicRooms, Type: "room.status", Data: map[string]any{"roomId": roomID, "status": status}})
}
