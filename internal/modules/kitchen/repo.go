package kitchen

import (
	"context"
	"database/sql"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// MenuItem mirrors app/src/lib/types.ts MenuItem.
type MenuItem struct {
	ID         int64        `json:"id"`
	Name       string       `json:"name"`
	Category   string       `json:"category"`
	PricePaise domain.Paise `json:"pricePaise"`
	Veg        bool         `json:"veg"`
	Available  bool         `json:"available"`
}

const selectMenu = `SELECT id, name, category, price_paise, veg, available FROM menu_items`

func scanMenuItem(row interface{ Scan(...any) error }) (MenuItem, error) {
	var m MenuItem
	err := row.Scan(&m.ID, &m.Name, &m.Category, &m.PricePaise, &m.Veg, &m.Available)
	return m, err
}

func listMenu(ctx context.Context, q store.Querier) ([]MenuItem, error) {
	rows, err := q.QueryContext(ctx, selectMenu+` ORDER BY category, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MenuItem{}
	for rows.Next() {
		m, err := scanMenuItem(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func getMenuItem(ctx context.Context, q store.Querier, id int64) (MenuItem, error) {
	m, err := scanMenuItem(q.QueryRowContext(ctx, selectMenu+` WHERE id = ?`, id))
	return m, store.NotFound(err)
}

// findMenuItemByNaturalKey looks up an item by case-insensitive name+category
// (menu_items has no idempotency_key column; this is its natural key).
func findMenuItemByNaturalKey(ctx context.Context, q store.Querier, name, category string) (MenuItem, error) {
	m, err := scanMenuItem(q.QueryRowContext(ctx,
		selectMenu+` WHERE lower(name) = lower(?) AND lower(category) = lower(?) ORDER BY id LIMIT 1`, name, category))
	return m, store.NotFound(err)
}

func insertMenuItem(ctx context.Context, q store.Querier, m MenuItem) (int64, error) {
	res, err := q.ExecContext(ctx, `INSERT INTO menu_items(name, category, price_paise, veg, available) VALUES (?,?,?,?,?)`,
		m.Name, m.Category, m.PricePaise, m.Veg, m.Available)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func updateMenuItem(ctx context.Context, q store.Querier, m MenuItem) error {
	_, err := q.ExecContext(ctx, `UPDATE menu_items SET name=?, category=?, price_paise=?, veg=?, available=? WHERE id=?`,
		m.Name, m.Category, m.PricePaise, m.Veg, m.Available, m.ID)
	return err
}

// setOrderStatus is the compare-and-set status move; domain.ErrConflict if the
// order is no longer in `from`.
func setOrderStatus(ctx context.Context, q store.Querier, id int64, from, to domain.OrderStatus) error {
	return store.CompareAndSet(ctx, q, `UPDATE orders SET status = ?, updated_at = ? WHERE id = ? AND status = ?`,
		to, store.Now(), id, from)
}

// activeStayTariff returns the locked tariff of a stay and whether it is still active.
func activeStayTariff(ctx context.Context, q store.Querier, stayID int64) (tariff domain.Paise, active bool, err error) {
	var status string
	err = q.QueryRowContext(ctx, `SELECT status, tariff_paise FROM stays WHERE id = ?`, stayID).Scan(&status, &tariff)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return tariff, status == "active", err
}
