// Package orders loads orders with their items. Shared by the guest portal
// (creates/tracks orders) and the kitchen (KOT board, status changes).
package orders

import (
	"context"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

const selectOrders = `
	SELECT o.id, o.source, o.room_id, COALESCE(r.number,''), o.table_id, COALESCE(t.label,''),
	       o.stay_id, o.status, o.note, o.total_paise, o.created_at, o.updated_at
	FROM orders o
	LEFT JOIN rooms r ON r.id = o.room_id
	LEFT JOIN garden_tables t ON t.id = o.table_id`

// List returns orders matching `where` (SQL after WHERE, may be "1=1"), oldest
// first, each with its items. Example: List(ctx, q, "o.status IN ('new','preparing')").
func List(ctx context.Context, q store.Querier, where string, args ...any) ([]domain.Order, error) {
	rows, err := q.QueryContext(ctx, selectOrders+" WHERE "+where+" ORDER BY o.id", args...)
	if err != nil {
		return nil, err
	}
	out := []domain.Order{}
	idx := map[int64]int{}
	for rows.Next() {
		var o domain.Order
		if err := rows.Scan(&o.ID, &o.Source, &o.RoomID, &o.RoomNumber, &o.TableID, &o.TableLabel,
			&o.StayID, &o.Status, &o.Note, &o.TotalPaise, &o.CreatedAt, &o.UpdatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		o.Items = []domain.OrderItem{}
		idx[o.ID] = len(out)
		out = append(out, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	// Items for all loaded orders in one query.
	irows, err := q.QueryContext(ctx, `
		SELECT order_id, menu_item_id, name, price_paise, qty FROM order_items
		WHERE order_id IN (SELECT o.id FROM orders o WHERE `+where+`) ORDER BY id`, args...)
	if err != nil {
		return nil, err
	}
	defer irows.Close()
	for irows.Next() {
		var oid int64
		var it domain.OrderItem
		if err := irows.Scan(&oid, &it.MenuItemID, &it.Name, &it.PricePaise, &it.Qty); err != nil {
			return nil, err
		}
		if i, ok := idx[oid]; ok {
			out[i].Items = append(out[i].Items, it)
		}
	}
	return out, irows.Err()
}

// Get returns one order with items, or domain.ErrNotFound.
func Get(ctx context.Context, q store.Querier, id int64) (domain.Order, error) {
	list, err := List(ctx, q, "o.id = ?", id)
	if err != nil {
		return domain.Order{}, err
	}
	if len(list) == 0 {
		return domain.Order{}, domain.ErrNotFound
	}
	return list[0], nil
}
