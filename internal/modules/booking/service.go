package booking

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/modules"
	"github.com/kiwileaf/pandawan-hms/internal/modules/guests"
	"github.com/kiwileaf/pandawan-hms/internal/store"
	"github.com/skip2/go-qrcode"
)

// ---- JSON shapes (mirror app/src/lib/types.ts) ----

type Availability struct {
	RoomType    string       `json:"roomType"`
	TariffPaise domain.Paise `json:"tariffPaise"`
	Available   int          `json:"available"`
}

// PublicBooking is the body of POST /api/public/bookings (booking widget).
type PublicBooking struct {
	Name         string `json:"name"`
	Phone        string `json:"phone"`
	Email        string `json:"email,omitempty"`
	RoomType     string `json:"roomType"`
	CheckInDate  string `json:"checkInDate"`
	CheckOutDate string `json:"checkOutDate"`
	Adults       int    `json:"adults"`
	Note         string `json:"note,omitempty"`
}

type BookingResult struct {
	ReservationID int64  `json:"reservationId"`
	Status        string `json:"status"`
}

type QrCode struct {
	Kind  string `json:"kind"` // room | garden
	Label string `json:"label"`
	Token string `json:"token"`
	URL   string `json:"url"`
}

type RoomCounts struct {
	Total       int `json:"total"`
	Occupied    int `json:"occupied"`
	Vacant      int `json:"vacant"`
	Dirty       int `json:"dirty"`
	Maintenance int `json:"maintenance"`
}

type TodayReport struct {
	Date               string       `json:"date"`
	Rooms              RoomCounts   `json:"rooms"`
	Arrivals           int          `json:"arrivals"`
	Departures         int          `json:"departures"`
	PendingWebBookings int          `json:"pendingWebBookings"`
	OpenOrders         int          `json:"openOrders"`
	OpenRequests       int          `json:"openRequests"`
	RevenueTodayPaise  domain.Paise `json:"revenueTodayPaise"`
	InvoicesToday      int          `json:"invoicesToday"`
}

// ---- Rules ----

const (
	maxAdults   = 4
	maxNameLen  = 100
	maxEmailLen = 120
	maxNoteLen  = 500
	qrPNGSize   = 512
	webKeyNS    = "web:" // namespaces widget keys inside reservations.idempotency_key
)

var errSoldOut = fmt.Errorf("%w: sold out for these dates, please pick other dates or another room type", domain.ErrConflict)

// computeAvailability is the pure inventory arithmetic:
// sellable rooms − overlapping reservations − walk-in stays (only counted when
// the range starts today, since walk-ins have no planned departure). Never negative.
func computeAvailability(types []typeStat, reserved, walkIns map[string]int) []Availability {
	out := make([]Availability, 0, len(types))
	for _, t := range types {
		n := t.Sellable - reserved[t.Type] - walkIns[t.Type]
		out = append(out, Availability{RoomType: t.Type, TariffPaise: t.MinTariff, Available: max(n, 0)})
	}
	return out
}

// Service holds the booking, QR and report rules.
type Service struct {
	d   modules.Deps
	now func() time.Time
}

func NewService(d modules.Deps) *Service { return &Service{d: d, now: time.Now} }

func (s *Service) availability(ctx context.Context, q store.Querier, rng stayRange) ([]Availability, error) {
	types, err := roomTypeStats(ctx, q)
	if err != nil {
		return nil, err
	}
	reserved, err := reservedByType(ctx, q, rng.CheckIn, rng.CheckOut)
	if err != nil {
		return nil, err
	}
	var walkIns map[string]int
	if rng.StartsToday {
		if walkIns, err = walkInsByType(ctx, q); err != nil {
			return nil, err
		}
	}
	return computeAvailability(types, reserved, walkIns), nil
}

// Availability lists every room type with its from-price and free count for the range.
func (s *Service) Availability(ctx context.Context, checkIn, checkOut string) ([]Availability, error) {
	rng, err := parseStayRange(checkIn, checkOut, s.now())
	if err != nil {
		return nil, err
	}
	return s.availability(ctx, s.d.Store.DB, rng)
}

func (b *PublicBooking) normalize() error {
	b.Name = strings.TrimSpace(b.Name)
	b.Email = strings.TrimSpace(b.Email)
	b.Note = strings.TrimSpace(b.Note)
	b.RoomType = strings.TrimSpace(b.RoomType)
	switch {
	case b.Name == "" || len(b.Name) > maxNameLen:
		return invalid("please enter your name")
	case guests.NormalizePhone(b.Phone) == "":
		return invalid("please enter a valid 10-digit mobile number")
	case len(b.Email) > maxEmailLen || (b.Email != "" && !strings.Contains(b.Email, "@")):
		return invalid("please enter a valid email or leave it blank")
	case len(b.Note) > maxNoteLen:
		return invalid(fmt.Sprintf("note must be at most %d characters", maxNoteLen))
	case b.Adults < 1 || b.Adults > maxAdults:
		return invalid(fmt.Sprintf("adults must be between 1 and %d", maxAdults))
	case b.RoomType == "":
		return invalid("roomType is required")
	}
	return nil
}

// CreateBooking records a pending direct-web reservation. Idempotent on key:
// a repeat returns the original reservation with created=false.
func (s *Service) CreateBooking(ctx context.Context, key string, in PublicBooking) (BookingResult, bool, error) {
	key = webKeyNS + key
	if err := in.normalize(); err != nil {
		return BookingResult{}, false, err
	}
	var (
		res     BookingResult
		created bool
		event   map[string]any
	)
	err := s.d.Store.InTx(ctx, func(tx *sql.Tx) error {
		// Repeat of an earlier request: return it before re-validating dates/stock.
		existing, err := reservationByKey(ctx, tx, key)
		if err == nil {
			res = existing
			return nil
		}
		if !isNotFound(err) {
			return err
		}
		rng, err := parseStayRange(in.CheckInDate, in.CheckOutDate, s.now())
		if err != nil {
			return err
		}
		// Re-check stock inside the tx (SQLite serialises writers, so this is race-free).
		avail, err := s.availability(ctx, tx, rng)
		if err != nil {
			return err
		}
		free, known := 0, false
		for _, a := range avail {
			if a.RoomType == in.RoomType {
				free, known = a.Available, true
			}
		}
		if !known {
			return invalid("unknown room type")
		}
		if free <= 0 {
			return errSoldOut
		}
		guestID, err := guests.FindOrCreateByPhone(ctx, tx, guests.Basic{Name: in.Name, Phone: in.Phone, Email: in.Email})
		if err != nil {
			return err
		}
		if created, err = insertReservation(ctx, tx, newReservation{
			Key: key, GuestID: guestID, RoomType: in.RoomType, CheckIn: rng.CheckIn, CheckOut: rng.CheckOut,
			Adults: in.Adults, Note: in.Note,
		}); err != nil {
			return err
		}
		if res, err = reservationByKey(ctx, tx, key); err != nil {
			return err
		}
		if created {
			event, err = reservationEvent(ctx, tx, res.ReservationID)
		}
		return err
	})
	if err != nil {
		return BookingResult{}, false, err
	}
	if created {
		s.d.Events.Publish(events.Event{Topic: events.TopicRooms, Type: "reservation.created", Data: event})
	}
	return res, created, nil
}

// ---- QR ----

func (s *Service) portalURL(token string) string {
	return strings.TrimRight(s.d.Config.PublicBaseURL, "/") + "/q/" + token
}

// QRCodes lists every room and garden table with its guest-portal URL.
func (s *Service) QRCodes(ctx context.Context) ([]QrCode, error) {
	list, err := qrTargets(ctx, s.d.Store.DB)
	if err != nil {
		return nil, err
	}
	for i := range list {
		list[i].URL = s.portalURL(list[i].Token)
	}
	if list == nil {
		list = []QrCode{}
	}
	return list, nil
}

// QRPNG renders the portal URL of a known token as a 512px PNG.
func (s *Service) QRPNG(ctx context.Context, token string) ([]byte, error) {
	ok, err := qrTokenExists(ctx, s.d.Store.DB, token)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.ErrNotFound
	}
	return qrcode.Encode(s.portalURL(token), qrcode.Medium, qrPNGSize)
}

// ---- Report ----

// TodayReport is the owner's at-a-glance snapshot for the current IST day.
func (s *Service) TodayReport(ctx context.Context) (TodayReport, error) {
	today := todayIST(s.now())
	start, end, err := istDayRangeUTC(today)
	if err != nil {
		return TodayReport{}, err
	}
	return todayReport(ctx, s.d.Store.DB, today, start, end)
}
