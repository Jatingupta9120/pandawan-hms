package frontdesk

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// ---- Rooms ----

const roomCols = `r.id, r.number, r.type, r.tariff_paise, r.status, r.dnd`

func scanRoom(sc interface{ Scan(...any) error }, extra ...any) (domain.Room, error) {
	var rm domain.Room
	err := sc.Scan(append([]any{&rm.ID, &rm.Number, &rm.Type, &rm.TariffPaise, &rm.Status, &rm.DND}, extra...)...)
	return rm, err
}

func getRoom(ctx context.Context, q store.Querier, id int64) (domain.Room, error) {
	rm, err := scanRoom(q.QueryRowContext(ctx, `SELECT `+roomCols+` FROM rooms r WHERE r.id = ?`, id))
	if err != nil {
		return rm, fmt.Errorf("%w: room", store.NotFound(err))
	}
	return rm, nil
}

func listBoard(ctx context.Context, q store.Querier, today string) ([]RoomBoardItem, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT `+roomCols+`,
			s.id, s.guest_id, g.name, g.phone, s.checked_in_at, s.adults,
			(SELECT COUNT(*) FROM service_requests sr WHERE sr.room_id = r.id AND sr.status IN ('open','in_progress'))
		FROM rooms r
		LEFT JOIN stays s ON s.room_id = r.id AND s.status = 'active'
		LEFT JOIN guests g ON g.id = s.guest_id
		ORDER BY CAST(r.number AS INTEGER), r.number`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoomBoardItem{}
	for rows.Next() {
		var (
			it                       RoomBoardItem
			sID, gID, adults         sql.NullInt64
			gName, gPhone, checkedIn sql.NullString
		)
		it.Room, err = scanRoom(rows, &sID, &gID, &gName, &gPhone, &checkedIn, &adults, &it.OpenRequests)
		if err != nil {
			return nil, err
		}
		if sID.Valid {
			it.Stay = &StaySummary{ID: sID.Int64, GuestID: gID.Int64, GuestName: gName.String,
				GuestPhone: gPhone.String, CheckedInAt: checkedIn.String, Adults: int(adults.Int64)}
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	arrivals, err := arrivalsOn(ctx, q, today)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if a, ok := arrivals[out[i].ID]; ok {
			out[i].Arrival = &a
		}
	}
	return out, nil
}

// arrivalsOn maps room id → first pending/booked reservation arriving on date.
func arrivalsOn(ctx context.Context, q store.Querier, date string) (map[int64]Arrival, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT res.room_id, res.id, g.name FROM reservations res JOIN guests g ON g.id = res.guest_id
		WHERE res.check_in_date = ? AND res.room_id IS NOT NULL AND res.status IN ('pending','booked')
		ORDER BY res.id`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]Arrival{}
	for rows.Next() {
		var roomID int64
		var a Arrival
		if err := rows.Scan(&roomID, &a.ReservationID, &a.GuestName); err != nil {
			return nil, err
		}
		if _, seen := out[roomID]; !seen {
			out[roomID] = a
		}
	}
	return out, rows.Err()
}

func setTariff(ctx context.Context, q store.Querier, roomID, paise int64) error {
	return store.CompareAndSet(ctx, q, `UPDATE rooms SET tariff_paise = ? WHERE id = ?`, paise, roomID)
}

func roomTypeExists(ctx context.Context, q store.Querier, typ string) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM rooms WHERE type = ?`, typ).Scan(&n)
	return n > 0, err
}

// ---- Guests ----

func guestExists(ctx context.Context, q store.Querier, id int64) error {
	var x int64
	err := q.QueryRowContext(ctx, `SELECT id FROM guests WHERE id = ?`, id).Scan(&x)
	if err != nil {
		return fmt.Errorf("%w: guest", store.NotFound(err))
	}
	return nil
}

// ---- Reservations ----

const resSelect = `
	SELECT a.id, a.guest_id, g.name, g.phone, a.room_id, COALESCE(rm.number,''), a.room_type,
		a.check_in_date, a.check_out_date, a.adults, a.source, a.status, a.note, a.created_at
	FROM reservations a
	JOIN guests g ON g.id = a.guest_id
	LEFT JOIN rooms rm ON rm.id = a.room_id`

func scanReservation(sc interface{ Scan(...any) error }) (Reservation, error) {
	var r Reservation
	var roomID sql.NullInt64
	err := sc.Scan(&r.ID, &r.GuestID, &r.GuestName, &r.GuestPhone, &roomID, &r.RoomNumber, &r.RoomType,
		&r.CheckInDate, &r.CheckOutDate, &r.Adults, &r.Source, &r.Status, &r.Note, &r.CreatedAt)
	if roomID.Valid {
		r.RoomID = &roomID.Int64
	}
	return r, err
}

func getReservation(ctx context.Context, q store.Querier, id int64) (Reservation, error) {
	r, err := scanReservation(q.QueryRowContext(ctx, resSelect+` WHERE a.id = ?`, id))
	if err != nil {
		return r, fmt.Errorf("%w: reservation", store.NotFound(err))
	}
	return r, nil
}

// reservationIDByKey returns the reservation created with key, or 0.
func reservationIDByKey(ctx context.Context, q store.Querier, key string) (int64, error) {
	return idByKey(ctx, q, `SELECT id FROM reservations WHERE idempotency_key = ?`, key)
}

func listReservations(ctx context.Context, q store.Querier, from, to string, all bool) ([]Reservation, error) {
	where := []string{}
	args := []any{}
	if to != "" {
		where = append(where, `a.check_in_date < ?`)
		args = append(args, to)
	}
	if from != "" {
		where = append(where, `? < a.check_out_date`)
		args = append(args, from)
	}
	if !all {
		where = append(where, `a.status <> 'cancelled'`)
	}
	sqlq := resSelect
	if len(where) > 0 {
		sqlq += ` WHERE ` + strings.Join(where, ` AND `)
	}
	rows, err := q.QueryContext(ctx, sqlq+` ORDER BY a.check_in_date, a.id LIMIT 1000`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Reservation{}
	for rows.Next() {
		r, err := scanReservation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// roomBooked reports whether another holding reservation (≠ exceptID) uses
// roomID for a range overlapping [in, out).
func roomBooked(ctx context.Context, q store.Querier, roomID int64, in, out string, exceptID int64) (bool, error) {
	args := append([]any{roomID, exceptID, out, in}, blockingStatuses...)
	var n int
	err := q.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM reservations
		WHERE room_id = ? AND id <> ? AND check_in_date < ? AND ? < check_out_date
		  AND status IN (`+placeholders(len(blockingStatuses))+`)`, args...).Scan(&n)
	return n > 0, err
}

// insertReservation inserts with ON CONFLICT(idempotency_key) DO NOTHING and
// returns the id (new or the existing one for this key) and whether it was created.
func insertReservation(ctx context.Context, q store.Querier, key string, in NewReservation, status ReservationStatus) (int64, bool, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO reservations(idempotency_key, guest_id, room_id, room_type, check_in_date, check_out_date,
			adults, source, status, note, created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(idempotency_key) DO NOTHING`,
		key, in.GuestID, in.RoomID, in.RoomType, in.CheckInDate, in.CheckOutDate,
		in.Adults, in.Source, status, in.Note, store.Now())
	if err != nil {
		return 0, false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		id, err := reservationIDByKey(ctx, q, key)
		return id, false, err
	}
	id, err := res.LastInsertId()
	return id, true, err
}

func setReservationStatus(ctx context.Context, q store.Querier, id int64, from, to ReservationStatus) error {
	err := store.CompareAndSet(ctx, q, `UPDATE reservations SET status = ? WHERE id = ? AND status = ?`, to, id, from)
	if err != nil {
		return fmt.Errorf("%w: reservation is not %s", err, from)
	}
	return nil
}

func assignReservationRoom(ctx context.Context, q store.Querier, id, roomID int64) error {
	err := store.CompareAndSet(ctx, q,
		`UPDATE reservations SET room_id = ? WHERE id = ? AND status IN ('pending','booked')`, roomID, id)
	if err != nil {
		return fmt.Errorf("%w: reservation can no longer be changed", err)
	}
	return nil
}

// checkInReservation CAS booked→checked_in for this guest and records the room actually taken.
func checkInReservation(ctx context.Context, q store.Querier, id, guestID, roomID int64) error {
	err := store.CompareAndSet(ctx, q, `
		UPDATE reservations SET status = 'checked_in', room_id = ?
		WHERE id = ? AND guest_id = ? AND status = 'booked'`, roomID, id, guestID)
	if err != nil {
		return fmt.Errorf("%w: reservation is not booked for this guest", err)
	}
	return nil
}

// ---- Stays ----

const staySelect = `
	SELECT s.id, s.room_id, r.number, s.guest_id, g.name, s.reservation_id, s.tariff_paise, s.adults,
		s.status, s.checked_in_at, s.checked_out_at
	FROM stays s JOIN rooms r ON r.id = s.room_id JOIN guests g ON g.id = s.guest_id`

func scanStay(sc interface{ Scan(...any) error }) (Stay, error) {
	var s Stay
	var resID sql.NullInt64
	var out sql.NullString
	err := sc.Scan(&s.ID, &s.RoomID, &s.RoomNumber, &s.GuestID, &s.GuestName, &resID, &s.TariffPaise,
		&s.Adults, &s.Status, &s.CheckedInAt, &out)
	if resID.Valid {
		s.ReservationID = &resID.Int64
	}
	if out.Valid {
		s.CheckedOutAt = &out.String
	}
	return s, err
}

func getStay(ctx context.Context, q store.Querier, id int64) (Stay, error) {
	s, err := scanStay(q.QueryRowContext(ctx, staySelect+` WHERE s.id = ?`, id))
	if err != nil {
		return s, fmt.Errorf("%w: stay", store.NotFound(err))
	}
	return s, nil
}

func stayIDByKey(ctx context.Context, q store.Querier, key string) (int64, error) {
	return idByKey(ctx, q, `SELECT id FROM stays WHERE idempotency_key = ?`, key)
}

func listStays(ctx context.Context, q store.Querier, status string) ([]Stay, error) {
	sqlq, args := staySelect, []any{}
	if status != "" {
		sqlq += ` WHERE s.status = ?`
		args = append(args, status)
	}
	rows, err := q.QueryContext(ctx, sqlq+` ORDER BY s.id DESC LIMIT 500`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Stay{}
	for rows.Next() {
		s, err := scanStay(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func insertStay(ctx context.Context, q store.Querier, key string, in NewStay, tariff int64) (int64, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO stays(idempotency_key, room_id, guest_id, reservation_id, tariff_paise, adults, status, checked_in_at)
		VALUES (?,?,?,?,?,?,'active',?)`,
		key, in.RoomID, in.GuestID, in.ReservationID, tariff, in.Adults, store.Now())
	if store.IsUniqueViolation(err) {
		return 0, fmt.Errorf("%w: room already has an active stay", domain.ErrConflict)
	}
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ---- helpers ----

func idByKey(ctx context.Context, q store.Querier, query, key string) (int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, query, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
