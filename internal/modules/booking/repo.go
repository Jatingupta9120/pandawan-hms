package booking

import (
	"context"
	"errors"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// Reservation statuses / sources used by this module (they mirror the CHECK
// constraints in store/schema.sql; domain has no Go constants for them).
const (
	resPending   = "pending"
	resBooked    = "booked"
	resCheckedIn = "checked_in"
	sourceWeb    = "direct_web"
)

// Status lists used in SQL filters: one place each.
var (
	// blockingReservationStatuses hold inventory for their date range.
	blockingReservationStatuses = []string{resPending, resBooked, resCheckedIn}
	arrivalStatuses             = []string{resPending, resBooked}
	openOrderStatuses           = []string{string(domain.OrderNew), string(domain.OrderPreparing), string(domain.OrderReady)}
	openRequestStatuses         = []string{string(domain.RequestOpen), string(domain.RequestInProgress)}
)

// inList returns "?,?,?" and the args for an SQL IN (...) clause.
func inList(vals []string) (string, []any) {
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = v
	}
	return strings.TrimSuffix(strings.Repeat("?,", len(vals)), ","), args
}

// typeStat is the inventory of one room type.
type typeStat struct {
	Type      string
	MinTariff int64
	Sellable  int // rooms not in maintenance
}

func roomTypeStats(ctx context.Context, q store.Querier) ([]typeStat, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT type, MIN(tariff_paise), SUM(CASE WHEN status <> ? THEN 1 ELSE 0 END)
		FROM rooms GROUP BY type ORDER BY MIN(tariff_paise), type`, domain.RoomMaintenance)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []typeStat
	for rows.Next() {
		var t typeStat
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
	in, args := inList(blockingReservationStatuses)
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

// reservationByKey returns the reservation created with this idempotency key.
func reservationByKey(ctx context.Context, q store.Querier, key string) (BookingResult, error) {
	var b BookingResult
	err := q.QueryRowContext(ctx, `SELECT id, status FROM reservations WHERE idempotency_key = ?`, key).
		Scan(&b.ReservationID, &b.Status)
	return b, store.NotFound(err)
}

type newReservation struct {
	Key, RoomType, CheckIn, CheckOut, Note string
	GuestID                                int64
	Adults                                 int
}

// insertReservation inserts a pending direct_web reservation; created=false if
// the key already existed (the caller then loads it).
func insertReservation(ctx context.Context, q store.Querier, n newReservation) (bool, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO reservations(idempotency_key, guest_id, room_type, check_in_date, check_out_date,
			adults, source, status, note, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT(idempotency_key) DO NOTHING`,
		n.Key, n.GuestID, n.RoomType, n.CheckIn, n.CheckOut, n.Adults, sourceWeb, resPending, n.Note, store.Now())
	if err != nil {
		return false, err
	}
	rows, err := res.RowsAffected()
	return rows == 1, err
}

// reservationEvent loads the Reservation-shaped payload (types.ts Reservation)
// published as reservation.created.
func reservationEvent(ctx context.Context, q store.Querier, id int64) (map[string]any, error) {
	var (
		guestID, adults                                          int64
		name, phone, typ, in, out, source, status, note, created string
	)
	err := q.QueryRowContext(ctx, `
		SELECT r.guest_id, g.name, g.phone, r.room_type, r.check_in_date, r.check_out_date,
			r.adults, r.source, r.status, r.note, r.created_at
		FROM reservations r JOIN guests g ON g.id = r.guest_id WHERE r.id = ?`, id).
		Scan(&guestID, &name, &phone, &typ, &in, &out, &adults, &source, &status, &note, &created)
	if err != nil {
		return nil, store.NotFound(err)
	}
	return map[string]any{
		"id": id, "guestId": guestID, "guestName": name, "guestPhone": phone, "roomType": typ,
		"checkInDate": in, "checkOutDate": out, "adults": adults, "source": source,
		"status": status, "note": note, "createdAt": created,
	}, nil
}

// ---- QR ----

// qrTargets lists every room then every garden table, with their tokens.
func qrTargets(ctx context.Context, q store.Querier) ([]QrCode, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT 'room', 'Room ' || number, qr_token, 0, CAST(number AS INTEGER), number FROM rooms
		UNION ALL
		SELECT 'garden', label, qr_token, 1, id, label FROM garden_tables
		ORDER BY 4, 5, 6`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QrCode
	for rows.Next() {
		var c QrCode
		var grp, ord int64
		var tie string
		if err := rows.Scan(&c.Kind, &c.Label, &c.Token, &grp, &ord, &tie); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// qrTokenExists reports whether token belongs to a room or garden table.
func qrTokenExists(ctx context.Context, q store.Querier, token string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `
		SELECT (SELECT COUNT(*) FROM rooms WHERE qr_token = ?) + (SELECT COUNT(*) FROM garden_tables WHERE qr_token = ?)`,
		token, token).Scan(&n)
	return n > 0, err
}

// ---- Report ----

func countRows(ctx context.Context, q store.Querier, query string, args ...any) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, query, args...).Scan(&n)
	return n, err
}

func roomCounts(ctx context.Context, q store.Querier) (RoomCounts, error) {
	rows, err := q.QueryContext(ctx, `SELECT status, COUNT(*) FROM rooms GROUP BY status`)
	if err != nil {
		return RoomCounts{}, err
	}
	defer rows.Close()
	var c RoomCounts
	slot := map[domain.RoomStatus]*int{
		domain.RoomOccupied: &c.Occupied, domain.RoomVacant: &c.Vacant,
		domain.RoomDirty: &c.Dirty, domain.RoomMaintenance: &c.Maintenance,
	}
	for rows.Next() {
		var s domain.RoomStatus
		var n int
		if err := rows.Scan(&s, &n); err != nil {
			return RoomCounts{}, err
		}
		c.Total += n
		if p := slot[s]; p != nil {
			*p = n
		}
	}
	return c, rows.Err()
}

func todayReport(ctx context.Context, q store.Querier, today, dayStartUTC, dayEndUTC string) (TodayReport, error) {
	rep := TodayReport{Date: today}
	var err error
	if rep.Rooms, err = roomCounts(ctx, q); err != nil {
		return rep, err
	}
	arr, arrArgs := inList(arrivalStatuses)
	ord, ordArgs := inList(openOrderStatuses)
	req, reqArgs := inList(openRequestStatuses)
	counts := []struct {
		dst   *int
		query string
		args  []any
	}{
		{&rep.Arrivals, `SELECT COUNT(*) FROM reservations WHERE check_in_date = ? AND status IN (` + arr + `)`, append([]any{today}, arrArgs...)},
		{&rep.Departures, `SELECT COUNT(*) FROM reservations WHERE check_out_date = ? AND status = ?`, []any{today, resCheckedIn}},
		{&rep.PendingWebBookings, `SELECT COUNT(*) FROM reservations WHERE status = ? AND source = ?`, []any{resPending, sourceWeb}},
		{&rep.OpenOrders, `SELECT COUNT(*) FROM orders WHERE status IN (` + ord + `)`, ordArgs},
		{&rep.OpenRequests, `SELECT COUNT(*) FROM service_requests WHERE status IN (` + req + `)`, reqArgs},
		{&rep.InvoicesToday, `SELECT COUNT(*) FROM invoices WHERE created_at >= ? AND created_at < ?`, []any{dayStartUTC, dayEndUTC}},
	}
	for _, c := range counts {
		if *c.dst, err = countRows(ctx, q, c.query, c.args...); err != nil {
			return rep, err
		}
	}
	err = q.QueryRowContext(ctx, `SELECT COALESCE(SUM(total_paise), 0) FROM invoices WHERE created_at >= ? AND created_at < ?`,
		dayStartUTC, dayEndUTC).Scan(&rep.RevenueTodayPaise)
	return rep, err
}

// isNotFound is a small readability helper.
func isNotFound(err error) bool { return errors.Is(err, domain.ErrNotFound) }
