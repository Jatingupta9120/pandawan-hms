package portal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/kiwileaf/pandawan-hms/internal/roomstate"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/orders"
	"github.com/kiwileaf/pandawan-hms/internal/servicereq"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// Order / request limits for guest input.
const (
	MaxOrderLines = 30
	MaxLineQty    = 20
	MaxNoteRunes  = 300
)

// reasonNoStay is shown when a room has nobody checked in.
const reasonNoStay = "Please contact reception"

// staffOnlyRequestTypes are raised by the system/staff, never by guests.
var staffOnlyRequestTypes = []string{"checkout_clean"}

// roomOnlyRequestTypes make no sense at a garden table.
var roomOnlyRequestTypes = []string{"towels", "laundry"}

// guestRequestTypes is derived from domain.RequestTypes (single source of truth).
var guestRequestTypes = except(domain.RequestTypes, staffOnlyRequestTypes)

// gardenRequestTypes is what a garden table can ask for.
var gardenRequestTypes = except(guestRequestTypes, roomOnlyRequestTypes)

func except(all, drop []string) []string {
	out := []string{}
	for _, t := range all {
		if !slices.Contains(drop, t) {
			out = append(out, t)
		}
	}
	return out
}

// requestTypesFor is what a location may raise: garden tables a reduced set,
// rooms the full set only while a guest is checked in (a past guest's QR must
// not create work for an empty room).
func requestTypesFor(loc location, hasGuest bool) []string {
	switch {
	case loc.Kind == KindGarden:
		return gardenRequestTypes
	case hasGuest:
		return guestRequestTypes
	}
	return []string{}
}

// ist is the hotel's local zone ("today" for hotel logic). Fixed offset so we
// don't depend on tzdata being installed.
var ist = time.FixedZone("IST", 5*3600+30*60)

// Service holds the portal's business rules.
type Service struct {
	st        *store.Store
	pub       events.Publisher
	hotelName string
	now       func() time.Time
}

func NewService(st *store.Store, pub events.Publisher, hotelName string) *Service {
	return &Service{st: st, pub: pub, hotelName: hotelName, now: time.Now}
}

// Resolve maps a QR token to its room / garden table (domain.ErrNotFound otherwise).
func (s *Service) Resolve(ctx context.Context, token string) (location, error) {
	if token == "" || len(token) > 64 {
		return location{}, domain.ErrNotFound
	}
	return resolveToken(ctx, s.st.DB, token)
}

// canOrder: garden tables always; rooms only with an active stay.
func (s *Service) canOrder(ctx context.Context, q store.Querier, loc location) (stayID *int64, ok bool, reason string, err error) {
	if loc.Kind == KindGarden {
		return nil, true, "", nil
	}
	stayID, err = activeStayID(ctx, q, loc.ID)
	if err != nil || stayID == nil {
		return nil, false, reasonNoStay, err
	}
	return stayID, true, "", nil
}

func (s *Service) Info(ctx context.Context, loc location) (Info, error) {
	menu, err := availableMenu(ctx, s.st.DB)
	if err != nil {
		return Info{}, err
	}
	_, ok, reason, err := s.canOrder(ctx, s.st.DB, loc)
	if err != nil {
		return Info{}, err
	}
	info := Info{
		Kind: loc.Kind, Label: loc.Label(), HotelName: s.hotelName, Menu: menu,
		RequestTypes: requestTypesFor(loc, ok), CanOrder: ok, Reason: reason,
	}
	if loc.Kind == KindRoom && ok {
		dnd := loc.DND
		info.DND = &dnd
	}
	return info, nil
}

// idemKey namespaces a client key per location so one table's key can never
// return another room's order.
func idemKey(loc location, clientKey string) string {
	return fmt.Sprintf("portal:%s:%d:%s", loc.Kind, loc.ID, clientKey)
}

func invalid(msg string) error { return errors.Join(domain.ErrInvalid, errors.New(msg)) }

func validateNote(note string) error {
	if utf8.RuneCountInString(note) > MaxNoteRunes {
		return invalid(fmt.Sprintf("note must be at most %d characters", MaxNoteRunes))
	}
	return nil
}

// validateLines checks shape and merges repeated menu ids. Returns ids in first-seen order.
func validateLines(lines []OrderLine) ([]int64, map[int64]int, error) {
	if len(lines) == 0 || len(lines) > MaxOrderLines {
		return nil, nil, invalid(fmt.Sprintf("order must have 1-%d items", MaxOrderLines))
	}
	ids := []int64{}
	qty := map[int64]int{}
	for _, l := range lines {
		if l.MenuItemID <= 0 {
			return nil, nil, invalid("bad menuItemId")
		}
		if l.Qty < 1 || l.Qty > MaxLineQty {
			return nil, nil, invalid(fmt.Sprintf("quantity must be 1-%d", MaxLineQty))
		}
		if _, seen := qty[l.MenuItemID]; !seen {
			ids = append(ids, l.MenuItemID)
		}
		qty[l.MenuItemID] += l.Qty
	}
	return ids, qty, nil
}

// PlaceOrder creates the order once per (location, clientKey). On a repeat it
// returns the original order with created=false.
func (s *Service) PlaceOrder(ctx context.Context, loc location, clientKey string, in NewOrder) (domain.Order, bool, error) {
	key := idemKey(loc, clientKey)
	var id int64
	var created bool
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		// Repeat first: the original stands even if the menu or stay changed since.
		existing, found, err := orderIDByKey(ctx, tx, key)
		if err != nil || found {
			id = existing
			return err
		}
		ids, qty, err := validateLines(in.Items)
		if err != nil {
			return err
		}
		if err := validateNote(in.Note); err != nil {
			return err
		}
		stayID, ok, reason, err := s.canOrder(ctx, tx, loc)
		if err != nil {
			return err
		}
		if !ok {
			return errors.Join(domain.ErrConflict, errors.New("ordering is unavailable: "+reason))
		}
		menu, err := menuByIDs(ctx, tx, ids)
		if err != nil {
			return err
		}
		row := orderRow{Key: key, Source: domain.OrderSource(loc.Kind), RoomID: loc.roomID(), TableID: loc.tableID(), StayID: stayID, Note: in.Note}
		for _, mid := range ids {
			m, exists := menu[mid]
			if !exists {
				return invalid(fmt.Sprintf("menu item %d does not exist", mid))
			}
			if !m.Available {
				return invalid(m.Name + " is not available right now")
			}
			row.Items = append(row.Items, domain.OrderItem{MenuItemID: m.ID, Name: m.Name, PricePaise: m.PricePaise, Qty: qty[mid]})
			row.TotalPaise += m.PricePaise * int64(qty[mid])
		}
		id, created, err = insertOrder(ctx, tx, row)
		return err
	})
	if err != nil {
		return domain.Order{}, false, err
	}
	o, err := orders.Get(ctx, s.st.DB, id)
	if err != nil {
		return domain.Order{}, false, err
	}
	if created {
		s.pub.Publish(events.Event{Topic: events.TopicOrders, Type: "order.created", Data: o})
	}
	return o, created, nil
}

// Orders lists this location's orders: the active stay's for a room, today's (IST) for a table.
func (s *Service) Orders(ctx context.Context, loc location) ([]domain.Order, error) {
	if loc.Kind == KindRoom {
		stayID, err := activeStayID(ctx, s.st.DB, loc.ID)
		if err != nil || stayID == nil {
			return []domain.Order{}, err
		}
		return orders.List(ctx, s.st.DB, "o.room_id = ? AND o.stay_id = ?", loc.ID, *stayID)
	}
	from, to := istDayBounds(s.now())
	return orders.List(ctx, s.st.DB, "o.table_id = ? AND o.created_at >= ? AND o.created_at < ?", loc.ID, from, to)
}

// istDayBounds returns the UTC RFC3339 bounds of the IST calendar day containing t.
func istDayBounds(t time.Time) (string, string) {
	l := t.In(ist)
	start := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, ist)
	return start.UTC().Format(time.RFC3339), start.AddDate(0, 0, 1).UTC().Format(time.RFC3339)
}

// RaiseRequest creates a service request once per (location, clientKey).
func (s *Service) RaiseRequest(ctx context.Context, loc location, clientKey string, in NewRequest) (ServiceRequest, bool, error) {
	if err := validateNote(in.Note); err != nil {
		return ServiceRequest{}, false, err
	}
	_, hasGuest, reason, err := s.canOrder(ctx, s.st.DB, loc)
	if err != nil {
		return ServiceRequest{}, false, err
	}
	if !slices.Contains(requestTypesFor(loc, hasGuest), in.Type) {
		if loc.Kind == KindRoom && !hasGuest {
			return ServiceRequest{}, false, errors.Join(domain.ErrConflict, errors.New("requests are unavailable: "+reason))
		}
		return ServiceRequest{}, false, invalid("unknown request type")
	}
	id, created, err := servicereq.Create(ctx, s.st.DB, servicereq.New{
		IdempotencyKey: idemKey(loc, clientKey), RoomID: loc.roomID(), TableID: loc.tableID(), Type: in.Type, Note: in.Note,
	})
	if err != nil {
		return ServiceRequest{}, false, err
	}
	if created {
		servicereq.Publish(s.pub, id)
	}
	sr, err := getRequest(ctx, s.st.DB, id)
	return sr, created, err
}

// SetDND toggles do-not-disturb for a room and announces it.
func (s *Service) SetDND(ctx context.Context, loc location, dnd bool) error {
	if loc.Kind != KindRoom {
		return invalid("do not disturb is only available for rooms")
	}
	if _, hasGuest, reason, err := s.canOrder(ctx, s.st.DB, loc); err != nil {
		return err
	} else if !hasGuest {
		return errors.Join(domain.ErrConflict, errors.New("do not disturb is unavailable: "+reason))
	}
	if err := roomstate.SetDND(ctx, s.st.DB, loc.ID, dnd); err != nil {
		return err
	}
	s.pub.Publish(events.Event{Topic: events.TopicRooms, Type: "room.status",
		Data: map[string]any{"roomId": loc.ID, "status": loc.Status, "dnd": dnd}})
	return nil
}
