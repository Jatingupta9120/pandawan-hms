// Package inventory is the one place room-type stock is counted. The public
// booking widget and front desk reservations both check it before holding a
// room type for a date range, so neither can overbook a type.
package inventory

import (
	"context"
	"fmt"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// BlockingReservationStatuses hold inventory for their date range (they mirror
// the CHECK constraint on reservations.status in store/schema.sql).
var BlockingReservationStatuses = []string{"pending", "booked", "checked_in"}

// ErrSoldOut is returned when a room type has no free room for the range.
var ErrSoldOut = fmt.Errorf("%w: sold out for these dates, please pick other dates or another room type", domain.ErrConflict)

// Availability is one room type's from-price and free count for a range.
type Availability struct {
	RoomType    string       `json:"roomType"`
	TariffPaise domain.Paise `json:"tariffPaise"`
	Available   int          `json:"available"`
}

// TypeStat is the inventory of one room type.
type TypeStat struct {
	Type      string
	MinTariff int64
	Sellable  int // rooms not in maintenance
}

// Compute is the pure inventory arithmetic:
// sellable rooms − overlapping reservations − walk-in stays (only counted when
// the range starts today, since walk-ins have no planned departure). Never negative.
func Compute(types []TypeStat, reserved, walkIns map[string]int) []Availability {
	out := make([]Availability, 0, len(types))
	for _, t := range types {
		n := t.Sellable - reserved[t.Type] - walkIns[t.Type]
		out = append(out, Availability{RoomType: t.Type, TariffPaise: t.MinTariff, Available: max(n, 0)})
	}
	return out
}

// List returns every room type's availability for [checkIn, checkOut).
// Pass startsToday when checkIn is today (IST) so walk-ins are counted.
func List(ctx context.Context, q store.Querier, checkIn, checkOut string, startsToday bool) ([]Availability, error) {
	types, err := roomTypeStats(ctx, q)
	if err != nil {
		return nil, err
	}
	reserved, err := reservedByType(ctx, q, checkIn, checkOut)
	if err != nil {
		return nil, err
	}
	var walkIns map[string]int
	if startsToday {
		if walkIns, err = walkInsByType(ctx, q); err != nil {
			return nil, err
		}
	}
	return Compute(types, reserved, walkIns), nil
}

// Hold checks that roomType exists and has a free room for the range. Call it
// inside the transaction that inserts the reservation (SQLite serialises
// writers, so check-then-insert is race-free).
func Hold(ctx context.Context, q store.Querier, roomType, checkIn, checkOut string, startsToday bool) error {
	list, err := List(ctx, q, checkIn, checkOut, startsToday)
	if err != nil {
		return err
	}
	for _, a := range list {
		if a.RoomType == roomType {
			if a.Available <= 0 {
				return ErrSoldOut
			}
			return nil
		}
	}
	return fmt.Errorf("%w: unknown room type", domain.ErrInvalid)
}

func roomTypeStats(ctx context.Context, q store.Querier) ([]TypeStat, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT type, MIN(tariff_paise), SUM(CASE WHEN status <> ? THEN 1 ELSE 0 END)
		FROM rooms GROUP BY type ORDER BY MIN(tariff_paise), type`, domain.RoomMaintenance)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TypeStat
	for rows.Next() {
		var t TypeStat
		if err := rows.Scan(&t.Type, &t.MinTariff, &t.Sellable); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// countByType runs a "SELECT type, COUNT(*) ... GROUP BY type" query into a map.
func countByType(ctx context.Context, q store.Querier, query string, args ...any) (map[string]int, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var t string
		var n int
		if err := rows.Scan(&t, &n); err != nil {
			return nil, err
		}
		out[t] = n
	}
	return out, rows.Err()
}

// reservedByType counts inventory-holding reservations overlapping [checkIn, checkOut).
func reservedByType(ctx context.Context, q store.Querier, checkIn, checkOut string) (map[string]int, error) {
	in, args := store.InList(BlockingReservationStatuses)
	return countByType(ctx, q, `
		SELECT room_type, COUNT(*) FROM reservations
		WHERE status IN (`+in+`) AND check_in_date < ? AND check_out_date > ?
		GROUP BY room_type`, append(args, checkOut, checkIn)...)
}

// walkInsByType counts active stays with no reservation (walk-ins), per room type.
func walkInsByType(ctx context.Context, q store.Querier) (map[string]int, error) {
	return countByType(ctx, q, `
		SELECT r.type, COUNT(*) FROM stays s JOIN rooms r ON r.id = s.room_id
		WHERE s.status = 'active' AND s.reservation_id IS NULL
		GROUP BY r.type`)
}
