package portal

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// Location kinds a QR token can resolve to.
const (
	KindRoom   = "room"
	KindGarden = "garden"
)

// location is what a QR token resolves to. It is the only identity a portal
// request has; every query below is scoped to it.
type location struct {
	Kind   string // KindRoom | KindGarden
	ID     int64  // rooms.id or garden_tables.id
	Name   string // room number ("101") or table label ("Garden T3")
	DND    bool   // rooms only
	Status domain.RoomStatus
}

// Label is the human label shown in the portal header.
func (l location) Label() string {
	if l.Kind == KindRoom {
		return "Room " + l.Name
	}
	return l.Name
}

func (l location) roomID() *int64 {
	if l.Kind == KindRoom {
		id := l.ID
		return &id
	}
	return nil
}

func (l location) tableID() *int64 {
	if l.Kind == KindGarden {
		id := l.ID
		return &id
	}
	return nil
}

// resolveToken looks the token up in rooms, then garden tables.
func resolveToken(ctx context.Context, q store.Querier, token string) (location, error) {
	var l location
	var dnd int
	err := q.QueryRowContext(ctx, `SELECT id, number, dnd, status FROM rooms WHERE qr_token = ?`, token).
		Scan(&l.ID, &l.Name, &dnd, &l.Status)
	if err == nil {
		l.Kind, l.DND = KindRoom, dnd != 0
		return l, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return l, err
	}
	err = q.QueryRowContext(ctx, `SELECT id, label FROM garden_tables WHERE qr_token = ?`, token).Scan(&l.ID, &l.Name)
	if err != nil {
		return location{}, store.NotFound(err)
	}
	l.Kind = KindGarden
	return l, nil
}

const selectMenu = `SELECT id, name, category, price_paise, veg, available FROM menu_items`

func scanMenu(rows *sql.Rows) ([]MenuItem, error) {
	defer rows.Close()
	out := []MenuItem{}
	for rows.Next() {
		var m MenuItem
		if err := rows.Scan(&m.ID, &m.Name, &m.Category, &m.PricePaise, &m.Veg, &m.Available); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// availableMenu returns what a guest can order, sorted for grouping by category.
func availableMenu(ctx context.Context, q store.Querier) ([]MenuItem, error) {
	rows, err := q.QueryContext(ctx, selectMenu+` WHERE available = 1 ORDER BY category, name, id`)
	if err != nil {
		return nil, err
	}
	return scanMenu(rows)
}

// menuByIDs loads the given menu items (available or not) keyed by id.
func menuByIDs(ctx context.Context, q store.Querier, ids []int64) (map[int64]MenuItem, error) {
	if len(ids) == 0 {
		return map[int64]MenuItem{}, nil
	}
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	rows, err := q.QueryContext(ctx, selectMenu+` WHERE id IN (?`+strings.Repeat(",?", len(ids)-1)+`)`, args...)
	if err != nil {
		return nil, err
	}
	list, err := scanMenu(rows)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]MenuItem, len(list))
	for _, m := range list {
		out[m.ID] = m
	}
	return out, nil
}

// activeStayID returns the room's active stay, or nil when nobody is checked in.
func activeStayID(ctx context.Context, q store.Querier, roomID int64) (*int64, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM stays WHERE room_id = ? AND status = 'active'`, roomID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// orderIDByKey finds an order already created with this idempotency key.
func orderIDByKey(ctx context.Context, q store.Querier, key string) (int64, bool, error) {
	var id int64
	err := q.QueryRowContext(ctx, `SELECT id FROM orders WHERE idempotency_key = ?`, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

type orderRow struct {
	Key        string
	Source     domain.OrderSource
	RoomID     *int64
	TableID    *int64
	StayID     *int64
	Note       string
	TotalPaise domain.Paise
	Items      []domain.OrderItem
}

// insertOrder writes the order and its item snapshots. Returns created=false
// (and the existing id) if the key was already used.
func insertOrder(ctx context.Context, q store.Querier, o orderRow) (int64, bool, error) {
	now := store.Now()
	res, err := q.ExecContext(ctx, `
		INSERT INTO orders(idempotency_key, source, room_id, table_id, stay_id, status, note, total_paise, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?) ON CONFLICT(idempotency_key) DO NOTHING`,
		o.Key, o.Source, o.RoomID, o.TableID, o.StayID, domain.OrderNew, o.Note, o.TotalPaise, now, now)
	if err != nil {
		return 0, false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		id, _, err := orderIDByKey(ctx, q, o.Key)
		return id, false, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, false, err
	}
	for _, it := range o.Items {
		if _, err := q.ExecContext(ctx, `
			INSERT INTO order_items(order_id, menu_item_id, name, price_paise, qty) VALUES (?,?,?,?,?)`,
			id, it.MenuItemID, it.Name, it.PricePaise, it.Qty); err != nil {
			return 0, false, err
		}
	}
	return id, true, nil
}

// setDND stores the room's do-not-disturb flag.
func setDND(ctx context.Context, q store.Querier, roomID int64, dnd bool) error {
	_, err := q.ExecContext(ctx, `UPDATE rooms SET dnd = ? WHERE id = ?`, dnd, roomID)
	return err
}

// getRequest loads one service request (guest-safe fields only).
func getRequest(ctx context.Context, q store.Querier, id int64) (ServiceRequest, error) {
	var sr ServiceRequest
	var roomNo, tableLabel sql.NullString
	err := q.QueryRowContext(ctx, `
		SELECT s.id, s.room_id, r.number, s.table_id, t.label, s.type, s.note, s.status, s.created_at, s.updated_at
		FROM service_requests s
		LEFT JOIN rooms r ON r.id = s.room_id
		LEFT JOIN garden_tables t ON t.id = s.table_id
		WHERE s.id = ?`, id).
		Scan(&sr.ID, &sr.RoomID, &roomNo, &sr.TableID, &tableLabel, &sr.Type, &sr.Note, &sr.Status, &sr.CreatedAt, &sr.UpdatedAt)
	if err != nil {
		return ServiceRequest{}, store.NotFound(err)
	}
	sr.RoomNumber, sr.TableLabel = roomNo.String, tableLabel.String
	return sr, nil
}
