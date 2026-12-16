package frontdesk

import (
	"context"
	"database/sql"
	"fmt"
	"github.com/kiwileaf/pandawan-hms/internal/hoteltime"
	"github.com/kiwileaf/pandawan-hms/internal/inventory"
	"strings"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/modules/audit"
	"github.com/kiwileaf/pandawan-hms/internal/roomstate"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

// Service holds the front-desk rules. Every write runs in one transaction and
// publishes live events only after commit.
type Service struct {
	st  *store.Store
	pub events.Publisher
	now func() time.Time // injectable so tests can pin "today" (IST)
}

func NewService(st *store.Store, pub events.Publisher) *Service {
	return &Service{st: st, pub: pub, now: time.Now}
}

func invalid(msg string) error { return fmt.Errorf("%w: %s", domain.ErrInvalid, msg) }

// ---- Rooms ----

func (s *Service) Board(ctx context.Context) ([]RoomBoardItem, error) {
	return listBoard(ctx, s.st.DB, hotelToday())
}

// PatchRoom applies a manual status move and/or (owner only) a tariff change.
func (s *Service) PatchRoom(ctx context.Context, by domain.Staff, roomID int64, p RoomPatch) (domain.Room, error) {
	if p.Status == nil && p.TariffPaise == nil {
		return domain.Room{}, invalid("nothing to change")
	}
	if p.TariffPaise != nil {
		if by.Role != domain.RoleOwner {
			return domain.Room{}, fmt.Errorf("%w: only the owner can change tariffs", domain.ErrForbidden)
		}
		if *p.TariffPaise <= 0 {
			return domain.Room{}, invalid("tariffPaise must be > 0")
		}
	}
	if p.Status != nil && !domain.CanTransition(manualRoomMoves, p.Status.From, p.Status.To) {
		return domain.Room{}, invalid(fmt.Sprintf("cannot move a room from %s to %s by hand", p.Status.From, p.Status.To))
	}
	var room domain.Room
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		cur, err := getRoom(ctx, tx, roomID)
		if err != nil {
			return err
		}
		if p.Status != nil {
			if err := roomstate.SetStatus(ctx, tx, roomID, p.Status.From, p.Status.To); err != nil {
				return err
			}
		}
		if p.TariffPaise != nil && *p.TariffPaise != cur.TariffPaise {
			if err := setTariff(ctx, tx, roomID, *p.TariffPaise); err != nil {
				return err
			}
			if err := audit.Record(ctx, tx, by.ID, "tariff.change", "room", roomID, map[string]any{
				"roomNumber": cur.Number, "oldPaise": cur.TariffPaise, "newPaise": *p.TariffPaise,
			}); err != nil {
				return err
			}
		}
		room, err = getRoom(ctx, tx, roomID)
		return err
	})
	if err != nil {
		return domain.Room{}, err
	}
	if p.Status != nil {
		roomstate.Publish(s.pub, roomID, room.Status)
	}
	return room, nil
}

// ---- Reservations ----

func (s *Service) ListReservations(ctx context.Context, from, to string, all bool) ([]Reservation, error) {
	for _, d := range []string{from, to} {
		if d != "" {
			if _, err := time.Parse(dateFmt, d); err != nil {
				return nil, invalid("from/to must be YYYY-MM-DD")
			}
		}
	}
	return listReservations(ctx, s.st.DB, from, to, all)
}

func validateDates(in, out string) error {
	ci, err1 := time.Parse(dateFmt, in)
	co, err2 := time.Parse(dateFmt, out)
	if err1 != nil || err2 != nil {
		return invalid("checkInDate/checkOutDate must be YYYY-MM-DD")
	}
	nights := int(co.Sub(ci).Hours() / 24)
	if nights < 1 {
		return invalid("checkOutDate must be after checkInDate")
	}
	if nights > maxNights {
		return invalid(fmt.Sprintf("at most %d nights", maxNights))
	}
	return nil
}

// checkRoomFree verifies roomID is of roomType and not held by another reservation for the range.
func checkRoomFree(ctx context.Context, q store.Querier, roomID int64, roomType, in, out string, exceptID int64) error {
	rm, err := getRoom(ctx, q, roomID)
	if err != nil {
		return err
	}
	if rm.Type != roomType {
		return invalid(fmt.Sprintf("room %s is %s, not %s", rm.Number, rm.Type, roomType))
	}
	booked, err := roomBooked(ctx, q, roomID, in, out, exceptID)
	if err != nil {
		return err
	}
	if booked {
		return fmt.Errorf("%w: room %s is already booked for these dates", domain.ErrConflict, rm.Number)
	}
	return nil
}

// CreateReservation is idempotent on key: a repeat returns the original (created=false).
func (s *Service) CreateReservation(ctx context.Context, key string, in NewReservation) (Reservation, bool, error) {
	in.RoomType = strings.TrimSpace(in.RoomType)
	in.Note = strings.TrimSpace(in.Note)
	if in.Source == "" {
		in.Source = "walkin"
	}
	switch {
	case in.GuestID <= 0:
		return Reservation{}, false, invalid("guestId required")
	case in.RoomType == "":
		return Reservation{}, false, invalid("roomType required")
	case in.Adults < 1 || in.Adults > maxAdults:
		return Reservation{}, false, invalid("adults must be 1-20")
	case !reservationSources[in.Source]:
		return Reservation{}, false, invalid("unknown source")
	case len(in.Note) > maxNote:
		return Reservation{}, false, invalid("note too long")
	case in.RoomID != nil && *in.RoomID <= 0:
		return Reservation{}, false, invalid("bad roomId")
	}
	if err := validateDates(in.CheckInDate, in.CheckOutDate); err != nil {
		return Reservation{}, false, err
	}
	today := hoteltime.Today(s.now())
	var (
		res     Reservation
		created bool
	)
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		// Repeat first: the original would otherwise "overlap" with itself.
		id, err := reservationIDByKey(ctx, tx, key)
		if err != nil {
			return err
		}
		if id == 0 {
			// Checked here, not above, so a retry of yesterday's request still
			// returns the original reservation.
			if in.CheckInDate < today {
				return invalid("checkInDate is in the past")
			}
			if err := guestExists(ctx, tx, in.GuestID); err != nil {
				return err
			}
			ok, err := roomTypeExists(ctx, tx, in.RoomType)
			if err != nil {
				return err
			}
			if !ok {
				return invalid("unknown roomType")
			}
			if in.RoomID != nil {
				if err := checkRoomFree(ctx, tx, *in.RoomID, in.RoomType, in.CheckInDate, in.CheckOutDate, 0); err != nil {
					return err
				}
			}
			// Room-type stock, shared with the booking widget: a specific free
			// room is not enough if unassigned reservations already hold the type.
			if err := inventory.Hold(ctx, tx, in.RoomType, in.CheckInDate, in.CheckOutDate, in.CheckInDate == today); err != nil {
				return err
			}
			if id, created, err = insertReservation(ctx, tx, key, in, ResBooked); err != nil {
				return err
			}
		}
		res, err = getReservation(ctx, tx, id)
		return err
	})
	if err != nil {
		return Reservation{}, false, err
	}
	if created {
		s.pub.Publish(events.Event{Topic: events.TopicRooms, Type: "reservation.created",
			Data: map[string]any{"id": res.ID, "status": res.Status}})
	}
	return res, created, nil
}

// PatchReservation confirms/cancels (CAS) and/or assigns a room.
func (s *Service) PatchReservation(ctx context.Context, by domain.Staff, id int64, p ReservationPatch) (Reservation, error) {
	if p.Status == nil && p.RoomID == nil {
		return Reservation{}, invalid("nothing to change")
	}
	if p.Status != nil && !domain.CanTransition(reservationTransitions, p.Status.From, p.Status.To) {
		return Reservation{}, invalid(fmt.Sprintf("cannot move a reservation from %s to %s", p.Status.From, p.Status.To))
	}
	if p.RoomID != nil && *p.RoomID <= 0 {
		return Reservation{}, invalid("bad roomId")
	}
	var res Reservation
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		cur, err := getReservation(ctx, tx, id)
		if err != nil {
			return err
		}
		if p.RoomID != nil {
			if err := checkRoomFree(ctx, tx, *p.RoomID, cur.RoomType, cur.CheckInDate, cur.CheckOutDate, id); err != nil {
				return err
			}
			if err := assignReservationRoom(ctx, tx, id, *p.RoomID); err != nil {
				return err
			}
		}
		if p.Status != nil {
			if err := setReservationStatus(ctx, tx, id, p.Status.From, p.Status.To); err != nil {
				return err
			}
			if action, ok := reservationAuditActions[p.Status.To]; ok {
				if err := audit.Record(ctx, tx, by.ID, action, "reservation", id, map[string]any{
					"from": p.Status.From, "guestName": cur.GuestName, "roomType": cur.RoomType,
					"checkInDate": cur.CheckInDate, "checkOutDate": cur.CheckOutDate,
				}); err != nil {
					return err
				}
			}
		}
		res, err = getReservation(ctx, tx, id)
		return err
	})
	return res, err
}

// ---- Stays (check-in) ----

// CheckIn is idempotent on key: a repeat returns the original stay (created=false).
func (s *Service) CheckIn(ctx context.Context, key string, in NewStay) (Stay, bool, error) {
	switch {
	case in.RoomID <= 0:
		return Stay{}, false, invalid("roomId required")
	case in.GuestID <= 0:
		return Stay{}, false, invalid("guestId required")
	case in.Adults < 1 || in.Adults > maxAdults:
		return Stay{}, false, invalid("adults must be 1-20")
	case in.ReservationID != nil && *in.ReservationID <= 0:
		return Stay{}, false, invalid("bad reservationId")
	}
	var (
		stay    Stay
		created bool
	)
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		id, err := stayIDByKey(ctx, tx, key)
		if err != nil {
			return err
		}
		if id == 0 {
			if err := guestExists(ctx, tx, in.GuestID); err != nil {
				return err
			}
			room, err := getRoom(ctx, tx, in.RoomID)
			if err != nil {
				return err
			}
			if err := roomstate.SetStatus(ctx, tx, in.RoomID, domain.RoomVacant, domain.RoomOccupied); err != nil {
				return err
			}
			if in.ReservationID != nil {
				if err := checkInReservation(ctx, tx, *in.ReservationID, in.GuestID, in.RoomID); err != nil {
					return err
				}
			}
			if id, err = insertStay(ctx, tx, key, in, room.TariffPaise); err != nil {
				return err
			}
			created = true
		}
		stay, err = getStay(ctx, tx, id)
		return err
	})
	if err != nil {
		return Stay{}, false, err
	}
	if created {
		s.pub.Publish(events.Event{Topic: events.TopicRooms, Type: "stay.checked_in",
			Data: map[string]any{"id": stay.ID, "roomId": stay.RoomID}})
		roomstate.Publish(s.pub, stay.RoomID, domain.RoomOccupied)
	}
	return stay, created, nil
}

func (s *Service) ListStays(ctx context.Context, status string) ([]Stay, error) {
	if status != "" && status != "active" && status != "closed" {
		return nil, invalid("status must be active or closed")
	}
	return listStays(ctx, s.st.DB, status)
}

func (s *Service) GetStay(ctx context.Context, id int64) (Stay, error) {
	return getStay(ctx, s.st.DB, id)
}
