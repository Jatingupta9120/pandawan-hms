package guests

import (
	"context"
	"database/sql"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// Repo: all guest SQL lives here.

const guestCols = `id, name, phone, email, address, id_type, id_number, id_image, gstin, created_at`

const listLimit = 50

type scanner interface{ Scan(dest ...any) error }

func scanGuest(s scanner) (record, error) {
	var r record
	err := s.Scan(&r.ID, &r.Name, &r.Phone, &r.Email, &r.Address, &r.IDType, &r.IDNumber, &r.IDImage, &r.GSTIN, &r.CreatedAt)
	return r, store.NotFound(err)
}

func getGuest(ctx context.Context, q store.Querier, id int64) (record, error) {
	return scanGuest(q.QueryRowContext(ctx, `SELECT `+guestCols+` FROM guests WHERE id = ?`, id))
}

func getByKey(ctx context.Context, q store.Querier, key string) (record, error) {
	return scanGuest(q.QueryRowContext(ctx, `SELECT `+guestCols+` FROM guests WHERE idempotency_key = ?`, key))
}

func getByPhone(ctx context.Context, q store.Querier, phone string) (record, error) {
	return scanGuest(q.QueryRowContext(ctx, `SELECT `+guestCols+` FROM guests WHERE phone = ? ORDER BY id LIMIT 1`, phone))
}

// escapeLike escapes LIKE wildcards in user input (used with ESCAPE '\').
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func searchGuests(ctx context.Context, q store.Querier, term string) ([]record, error) {
	query := `SELECT ` + guestCols + ` FROM guests`
	var args []any
	if term != "" {
		query += ` WHERE name LIKE ? ESCAPE '\' OR phone LIKE ? ESCAPE '\'`
		pattern := "%" + likeEscaper.Replace(term) + "%"
		args = append(args, pattern, pattern)
	}
	query += ` ORDER BY id DESC LIMIT ?`
	args = append(args, listLimit)
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []record{}
	for rows.Next() {
		r, err := scanGuest(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// insertGuest inserts with the idempotency key; created=false if the key already existed.
func insertGuest(ctx context.Context, q store.Querier, key string, r record) (int64, bool, error) {
	res, err := q.ExecContext(ctx, `
		INSERT INTO guests(idempotency_key, name, phone, email, address, id_type, id_number, gstin, created_at)
		VALUES (?,?,?,?,?,?,?,?,?) ON CONFLICT(idempotency_key) DO NOTHING`,
		key, r.Name, r.Phone, r.Email, r.Address, r.IDType, r.IDNumber, r.GSTIN, store.Now())
	if err != nil {
		return 0, false, err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return 0, false, err
	}
	id, err := res.LastInsertId()
	return id, true, err
}

func updateGuest(ctx context.Context, q store.Querier, r record) error {
	_, err := q.ExecContext(ctx, `
		UPDATE guests SET name=?, phone=?, email=?, address=?, id_type=?, id_number=?, gstin=? WHERE id=?`,
		r.Name, r.Phone, r.Email, r.Address, r.IDType, r.IDNumber, r.GSTIN, r.ID)
	return err
}

// claimKey attaches an idempotency key to an existing guest if it has none,
// so a repeat of a deduped create resolves straight to it.
func claimKey(ctx context.Context, q store.Querier, id int64, key string) error {
	_, err := q.ExecContext(ctx, `UPDATE guests SET idempotency_key = ? WHERE id = ? AND idempotency_key IS NULL`, key, id)
	return err
}

func phoneTakenByOther(ctx context.Context, q store.Querier, phone string, id int64) (bool, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT COUNT(*) FROM guests WHERE phone = ? AND id <> ?`, phone, id).Scan(&n)
	return n > 0, err
}

func setImage(ctx context.Context, q store.Querier, id int64, name string) error {
	_, err := q.ExecContext(ctx, `UPDATE guests SET id_image = ? WHERE id = ?`, name, id)
	return err
}

func staysForGuest(ctx context.Context, q store.Querier, guestID int64) ([]Stay, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT s.id, s.room_id, r.number, s.guest_id, g.name, s.reservation_id, s.tariff_paise,
		       s.adults, s.status, s.checked_in_at, s.checked_out_at
		FROM stays s JOIN rooms r ON r.id = s.room_id JOIN guests g ON g.id = s.guest_id
		WHERE s.guest_id = ? ORDER BY s.checked_in_at DESC, s.id DESC`, guestID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Stay{}
	for rows.Next() {
		var s Stay
		var resID sql.NullInt64
		var out2 sql.NullString
		if err := rows.Scan(&s.ID, &s.RoomID, &s.RoomNumber, &s.GuestID, &s.GuestName, &resID,
			&s.TariffPaise, &s.Adults, &s.Status, &s.CheckedInAt, &out2); err != nil {
			return nil, err
		}
		if resID.Valid {
			s.ReservationID = &resID.Int64
		}
		if out2.Valid {
			s.CheckedOutAt = &out2.String
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
