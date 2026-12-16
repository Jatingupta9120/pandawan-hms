package frontdesk

import (
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/hoteltime"
)

// ---- Rule tables (extend here, not in handlers) ----

// manualRoomMoves are the room status changes staff may make by hand.
// Check-in (vacant→occupied), checkout (occupied→dirty) and cleaning
// (dirty→vacant via housekeeping) go through their own flows.
var manualRoomMoves = map[domain.RoomStatus][]domain.RoomStatus{
	domain.RoomVacant:      {domain.RoomMaintenance},
	domain.RoomMaintenance: {domain.RoomVacant},
	domain.RoomDirty:       {domain.RoomVacant},
}

// ReservationStatus mirrors RESERVATION_STATUSES in app/src/lib/types.ts and the schema CHECK.
type ReservationStatus string

const (
	ResPending    ReservationStatus = "pending"
	ResBooked     ReservationStatus = "booked"
	ResCheckedIn  ReservationStatus = "checked_in"
	ResCheckedOut ReservationStatus = "checked_out"
	ResCancelled  ReservationStatus = "cancelled"
)

// reservationAuditActions are the status changes written to the owner's audit log.
var reservationAuditActions = map[ReservationStatus]string{
	ResBooked:    "reservation.confirm",
	ResCancelled: "reservation.cancel",
}

// reservationTransitions are the moves PATCH /api/reservations/{id} allows.
// checked_in / checked_out are set by check-in and checkout only.
var reservationTransitions = map[ReservationStatus][]ReservationStatus{
	ResPending: {ResBooked, ResCancelled},
	ResBooked:  {ResCancelled},
}

// blockingStatuses are reservation statuses that hold a room for their dates.
var blockingStatuses = []any{string(ResPending), string(ResBooked), string(ResCheckedIn)}

// reservationSources mirrors RESERVATION_SOURCES.
var reservationSources = map[string]bool{"walkin": true, "phone": true, "direct_web": true, "ota": true}

const (
	maxNights = 60
	maxAdults = 20
	maxNote   = 500
	dateFmt   = hoteltime.DateFormat
)

func hotelToday() string { return hoteltime.Today(time.Now()) }

// ---- JSON shapes (app/src/lib/types.ts) ----

type StaySummary struct {
	ID          int64  `json:"id"`
	GuestID     int64  `json:"guestId"`
	GuestName   string `json:"guestName"`
	GuestPhone  string `json:"guestPhone"`
	CheckedInAt string `json:"checkedInAt"`
	Adults      int    `json:"adults"`
}

type Arrival struct {
	ReservationID int64  `json:"reservationId"`
	GuestName     string `json:"guestName"`
}

type RoomBoardItem struct {
	domain.Room
	Stay         *StaySummary `json:"stay,omitempty"`
	Arrival      *Arrival     `json:"arrival,omitempty"`
	OpenRequests int          `json:"openRequests"`
}

type Reservation struct {
	ID           int64             `json:"id"`
	GuestID      int64             `json:"guestId"`
	GuestName    string            `json:"guestName"`
	GuestPhone   string            `json:"guestPhone"`
	RoomID       *int64            `json:"roomId,omitempty"`
	RoomNumber   string            `json:"roomNumber,omitempty"`
	RoomType     string            `json:"roomType"`
	CheckInDate  string            `json:"checkInDate"`
	CheckOutDate string            `json:"checkOutDate"`
	Adults       int               `json:"adults"`
	Source       string            `json:"source"`
	Status       ReservationStatus `json:"status"`
	Note         string            `json:"note"`
	CreatedAt    string            `json:"createdAt"`
}

type NewReservation struct {
	GuestID      int64  `json:"guestId"`
	RoomType     string `json:"roomType"`
	RoomID       *int64 `json:"roomId,omitempty"`
	CheckInDate  string `json:"checkInDate"`
	CheckOutDate string `json:"checkOutDate"`
	Adults       int    `json:"adults"`
	Source       string `json:"source"`
	Note         string `json:"note"`
}

type Stay struct {
	ID            int64   `json:"id"`
	RoomID        int64   `json:"roomId"`
	RoomNumber    string  `json:"roomNumber"`
	GuestID       int64   `json:"guestId"`
	GuestName     string  `json:"guestName"`
	ReservationID *int64  `json:"reservationId,omitempty"`
	TariffPaise   int64   `json:"tariffPaise"`
	Adults        int     `json:"adults"`
	Status        string  `json:"status"`
	CheckedInAt   string  `json:"checkedInAt"`
	CheckedOutAt  *string `json:"checkedOutAt,omitempty"`
}

type NewStay struct {
	RoomID        int64  `json:"roomId"`
	GuestID       int64  `json:"guestId"`
	ReservationID *int64 `json:"reservationId,omitempty"`
	Adults        int    `json:"adults"`
}

type RoomTransition struct {
	From domain.RoomStatus `json:"from"`
	To   domain.RoomStatus `json:"to"`
}

type RoomPatch struct {
	Status      *RoomTransition `json:"status,omitempty"`
	TariffPaise *int64          `json:"tariffPaise,omitempty"`
}

type ReservationTransition struct {
	From ReservationStatus `json:"from"`
	To   ReservationStatus `json:"to"`
}

type ReservationPatch struct {
	Status *ReservationTransition `json:"status,omitempty"`
	RoomID *int64                 `json:"roomId,omitempty"`
}
