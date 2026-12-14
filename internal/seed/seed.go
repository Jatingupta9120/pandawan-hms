// Package seed loads demo data into an empty database (SEED_DEMO=true).
// Idempotent: does nothing if any staff exists.
package seed

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"

	"github.com/kiwileaf/pandawan-hms/internal/modules/auth"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// DemoStaff PINs are printed in the README. Change them after first login.
var DemoStaff = []struct {
	Name, Role, PIN string
}{
	{"Owner", "owner", "1111"},
	{"Front Desk", "frontdesk", "2222"},
	{"Kitchen", "kitchen", "3333"},
	{"Housekeeping", "housekeeping", "4444"},
}

func token() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func Run(ctx context.Context, st *store.Store) error {
	var n int
	if err := st.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM staff`).Scan(&n); err != nil || n > 0 {
		return err
	}
	return st.InTx(ctx, func(tx *sql.Tx) error {
		for i, s := range DemoStaff {
			id := int64(i + 1)
			if _, err := tx.ExecContext(ctx, `INSERT INTO staff(id, name, role, pin_hash) VALUES (?,?,?,?)`,
				id, s.Name, s.Role, auth.HashPIN(id, s.PIN)); err != nil {
				return err
			}
		}
		rooms := []struct {
			prefix int
			count  int
			typ    string
			tariff int64
		}{
			{100, 8, "Deluxe", 3500_00},
			{200, 6, "Super Deluxe", 5000_00},
			{300, 3, "Cottage Suite", 8500_00},
		}
		for _, g := range rooms {
			for i := 1; i <= g.count; i++ {
				if _, err := tx.ExecContext(ctx, `INSERT INTO rooms(number, type, tariff_paise, qr_token) VALUES (?,?,?,?)`,
					fmt.Sprint(g.prefix+i), g.typ, g.tariff, token()); err != nil {
					return err
				}
			}
		}
		for i := 1; i <= 8; i++ {
			if _, err := tx.ExecContext(ctx, `INSERT INTO garden_tables(label, qr_token) VALUES (?,?)`,
				fmt.Sprintf("Garden T%d", i), token()); err != nil {
				return err
			}
		}
		menu := []struct {
			name, cat string
			price     int64
			veg       bool
		}{
			{"Masala Chai", "Beverages", 40_00, true},
			{"Cold Coffee", "Beverages", 120_00, true},
			{"Fresh Lime Soda", "Beverages", 90_00, true},
			{"Aloo Paratha (2) with Curd", "Breakfast", 160_00, true},
			{"Poha", "Breakfast", 110_00, true},
			{"Masala Omelette", "Breakfast", 130_00, false},
			{"Paneer Tikka", "Starters", 320_00, true},
			{"Veg Pakora", "Starters", 180_00, true},
			{"Chicken Tikka", "Starters", 380_00, false},
			{"Dal Makhani", "Mains", 280_00, true},
			{"Shahi Paneer", "Mains", 320_00, true},
			{"Butter Chicken", "Mains", 420_00, false},
			{"Veg Thali", "Mains", 350_00, true},
			{"Jeera Rice", "Mains", 160_00, true},
			{"Butter Naan", "Breads", 60_00, true},
			{"Tandoori Roti", "Breads", 30_00, true},
			{"Gulab Jamun (2)", "Desserts", 90_00, true},
		}
		for _, m := range menu {
			if _, err := tx.ExecContext(ctx, `INSERT INTO menu_items(name, category, price_paise, veg) VALUES (?,?,?,?)`,
				m.name, m.cat, m.price, m.veg); err != nil {
				return err
			}
		}
		return nil
	})
}
