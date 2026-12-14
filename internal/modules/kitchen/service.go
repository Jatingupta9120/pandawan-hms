package kitchen

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/hoteltime"
	"github.com/kiwileaf/pandawan-hms/internal/modules/audit"
	"github.com/kiwileaf/pandawan-hms/internal/modules/folio"
	"github.com/kiwileaf/pandawan-hms/internal/orders"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// Order scopes for the KOT board: scope name -> SQL filter builder.
var orderScopes = map[string]func(now time.Time) (string, []any){
	"active": func(time.Time) (string, []any) {
		return "o.status IN (?,?,?)", []any{domain.OrderNew, domain.OrderPreparing, domain.OrderReady}
	},
	"today": func(now time.Time) (string, []any) {
		from, to := hoteltime.DayBoundsUTC(now)
		return "o.created_at >= ? AND o.created_at < ?", []any{from, to}
	},
}

type Service struct {
	st  *store.Store
	pub events.Publisher
}

func NewService(st *store.Store, pub events.Publisher) *Service { return &Service{st: st, pub: pub} }

// ---- Orders ----

func (s *Service) ListOrders(ctx context.Context, scope string) ([]domain.Order, error) {
	if scope == "" {
		scope = "active"
	}
	build, ok := orderScopes[scope]
	if !ok {
		return nil, fmt.Errorf("%w: scope must be active or today", domain.ErrInvalid)
	}
	where, args := build(time.Now())
	return orders.List(ctx, s.st.DB, where, args...)
}

// ChangeOrderStatus moves an order from -> to (compare-and-set). Delivering a
// room order posts it to the stay's folio in the same transaction (claim-once
// by ref "order:<id>").
func (s *Service) ChangeOrderStatus(ctx context.Context, id int64, from, to domain.OrderStatus) (domain.Order, error) {
	if !domain.CanTransition(domain.OrderTransitions, from, to) {
		return domain.Order{}, fmt.Errorf("%w: cannot move order from %q to %q", domain.ErrInvalid, from, to)
	}
	var out domain.Order
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		if _, err := orders.Get(ctx, tx, id); err != nil {
			return err
		}
		if err := setOrderStatus(ctx, tx, id, from, to); err != nil {
			if errors.Is(err, domain.ErrConflict) {
				return fmt.Errorf("%w: order is no longer %q, refresh", domain.ErrConflict, from)
			}
			return err
		}
		o, err := orders.Get(ctx, tx, id)
		if err != nil {
			return err
		}
		if to == domain.OrderDelivered {
			if err := s.postToFolio(ctx, tx, o); err != nil {
				return err
			}
		}
		out = o
		return nil
	})
	if err != nil {
		return domain.Order{}, err
	}
	s.pub.Publish(events.Event{Topic: events.TopicOrders, Type: "order.status", Data: out})
	return out, nil
}

// postToFolio charges a delivered room-service order to the guest's stay.
// Garden/staff orders are settled at the table and never hit a folio.
func (s *Service) postToFolio(ctx context.Context, tx *sql.Tx, o domain.Order) error {
	if o.Source != domain.SourceRoom || o.StayID == nil {
		return nil
	}
	tariff, active, err := activeStayTariff(ctx, tx, *o.StayID)
	if err != nil {
		return err
	}
	if !active {
		log.Printf("kitchen: order %d delivered but stay %d is not active; not posted to folio", o.ID, *o.StayID)
		return nil
	}
	_, err = folio.Post(ctx, tx, folio.Line{
		StayID:      *o.StayID,
		Ref:         fmt.Sprintf("order:%d", o.ID),
		Kind:        domain.FolioFood,
		Description: folioDescription(o),
		AmountPaise: o.TotalPaise,
	}, tariff)
	return err
}

// folioDescription renders e.g. "Room service #12: 2× Masala Chai, 1× Poha".
func folioDescription(o domain.Order) string {
	parts := make([]string, len(o.Items))
	for i, it := range o.Items {
		parts[i] = fmt.Sprintf("%d× %s", it.Qty, it.Name)
	}
	return fmt.Sprintf("Room service #%d: %s", o.ID, strings.Join(parts, ", "))
}

// ---- Menu ----

func (s *Service) ListMenu(ctx context.Context) ([]MenuItem, error) { return listMenu(ctx, s.st.DB) }

func validateMenuItem(m MenuItem) error {
	switch {
	case m.Name == "":
		return fmt.Errorf("%w: name required", domain.ErrInvalid)
	case m.Category == "":
		return fmt.Errorf("%w: category required", domain.ErrInvalid)
	case m.PricePaise <= 0:
		return fmt.Errorf("%w: price must be > 0", domain.ErrInvalid)
	case len(m.Name) > 200 || len(m.Category) > 100:
		return fmt.Errorf("%w: name/category too long", domain.ErrInvalid)
	}
	return nil
}

// CreateMenuItem is idempotent on the natural key (name+category, case-insensitive):
// a repeat returns the existing item with created=false.
func (s *Service) CreateMenuItem(ctx context.Context, in MenuItem) (item MenuItem, created bool, err error) {
	in.Name, in.Category = strings.TrimSpace(in.Name), strings.TrimSpace(in.Category)
	if err := validateMenuItem(in); err != nil {
		return MenuItem{}, false, err
	}
	err = s.st.InTx(ctx, func(tx *sql.Tx) error {
		existing, err := findMenuItemByNaturalKey(ctx, tx, in.Name, in.Category)
		if err == nil {
			item = existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		id, err := insertMenuItem(ctx, tx, in)
		if err != nil {
			return err
		}
		in.ID = id
		item, created = in, true
		return nil
	})
	return item, created, err
}

// MenuPatch is a partial update; nil = unchanged.
type MenuPatch struct {
	Name       *string       `json:"name"`
	Category   *string       `json:"category"`
	PricePaise *domain.Paise `json:"pricePaise"`
	Veg        *bool         `json:"veg"`
	Available  *bool         `json:"available"`
}

func (p MenuPatch) onlyAvailability() bool {
	return p.Name == nil && p.Category == nil && p.PricePaise == nil && p.Veg == nil
}

// UpdateMenuItem applies a patch. Non-owners may only toggle availability.
// Price changes are audited (menu.price) in the same transaction.
func (s *Service) UpdateMenuItem(ctx context.Context, staff domain.Staff, id int64, p MenuPatch) (MenuItem, error) {
	if staff.Role != domain.RoleOwner && !p.onlyAvailability() {
		return MenuItem{}, fmt.Errorf("%w: only the owner can change name, category, price or veg", domain.ErrForbidden)
	}
	var out MenuItem
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		cur, err := getMenuItem(ctx, tx, id)
		if err != nil {
			return err
		}
		next := cur
		if p.Name != nil {
			next.Name = strings.TrimSpace(*p.Name)
		}
		if p.Category != nil {
			next.Category = strings.TrimSpace(*p.Category)
		}
		if p.PricePaise != nil {
			next.PricePaise = *p.PricePaise
		}
		if p.Veg != nil {
			next.Veg = *p.Veg
		}
		if p.Available != nil {
			next.Available = *p.Available
		}
		if err := validateMenuItem(next); err != nil {
			return err
		}
		if err := updateMenuItem(ctx, tx, next); err != nil {
			return err
		}
		if next.PricePaise != cur.PricePaise {
			if err := audit.Record(ctx, tx, staff.ID, "menu.price", "menu_item", id, map[string]any{
				"name": next.Name, "oldPaise": cur.PricePaise, "newPaise": next.PricePaise,
			}); err != nil {
				return err
			}
		}
		out = next
		return nil
	})
	return out, err
}
