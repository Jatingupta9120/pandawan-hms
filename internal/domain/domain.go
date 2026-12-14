// Package domain holds the shared types, status lists and state machines.
// It is the single source of truth for statuses: the DB CHECK constraints in
// store/schema.sql and the TypeScript types in app/lib/types.ts mirror it.
package domain

import "errors"

// Paise is money in the smallest INR unit. Never use float for money.
type Paise = int64

// ---- Errors (mapped to HTTP status codes by httpapi.WriteError) ----

var (
	ErrNotFound     = errors.New("not found")
	ErrConflict     = errors.New("conflict")      // 409: state changed under you / already exists
	ErrInvalid      = errors.New("invalid input") // 400
	ErrUnauthorized = errors.New("unauthorized")  // 401
	ErrForbidden    = errors.New("forbidden")     // 403
)

// ---- Staff ----

type Role string

const (
	RoleOwner        Role = "owner"
	RoleFrontDesk    Role = "frontdesk"
	RoleKitchen      Role = "kitchen"
	RoleHousekeeping Role = "housekeeping"
)

type Staff struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role Role   `json:"role"`
}

// ---- Rooms ----

type RoomStatus string

const (
	RoomVacant      RoomStatus = "vacant"
	RoomOccupied    RoomStatus = "occupied"
	RoomDirty       RoomStatus = "dirty"
	RoomMaintenance RoomStatus = "maintenance"
)

type Room struct {
	ID          int64      `json:"id"`
	Number      string     `json:"number"`
	Type        string     `json:"type"`
	TariffPaise Paise      `json:"tariffPaise"`
	Status      RoomStatus `json:"status"`
	DND         bool       `json:"dnd"`
	QRToken     string     `json:"qrToken,omitempty"`
}

type GardenTable struct {
	ID      int64  `json:"id"`
	Label   string `json:"label"`
	QRToken string `json:"qrToken,omitempty"`
}

// ---- Orders (KOT) ----

type OrderStatus string

const (
	OrderNew       OrderStatus = "new"
	OrderPreparing OrderStatus = "preparing"
	OrderReady     OrderStatus = "ready"
	OrderDelivered OrderStatus = "delivered"
	OrderCancelled OrderStatus = "cancelled"
)

// OrderTransitions is the KOT state machine. Extend here, not in handlers.
var OrderTransitions = map[OrderStatus][]OrderStatus{
	OrderNew:       {OrderPreparing, OrderCancelled},
	OrderPreparing: {OrderReady, OrderCancelled},
	OrderReady:     {OrderDelivered},
}

type OrderSource string

const (
	SourceRoom   OrderSource = "room"
	SourceGarden OrderSource = "garden"
	SourceStaff  OrderSource = "staff"
)

type OrderItem struct {
	MenuItemID int64  `json:"menuItemId"`
	Name       string `json:"name"`
	PricePaise Paise  `json:"pricePaise"`
	Qty        int    `json:"qty"`
}

type Order struct {
	ID         int64       `json:"id"`
	Source     OrderSource `json:"source"`
	RoomID     *int64      `json:"roomId,omitempty"`
	RoomNumber string      `json:"roomNumber,omitempty"`
	TableID    *int64      `json:"tableId,omitempty"`
	TableLabel string      `json:"tableLabel,omitempty"`
	StayID     *int64      `json:"stayId,omitempty"`
	Status     OrderStatus `json:"status"`
	Note       string      `json:"note"`
	TotalPaise Paise       `json:"totalPaise"`
	Items      []OrderItem `json:"items"`
	CreatedAt  string      `json:"createdAt"`
	UpdatedAt  string      `json:"updatedAt"`
}

// ---- Service requests / housekeeping ----

type RequestStatus string

const (
	RequestOpen       RequestStatus = "open"
	RequestInProgress RequestStatus = "in_progress"
	RequestDone       RequestStatus = "done"
)

var RequestTransitions = map[RequestStatus][]RequestStatus{
	RequestOpen:       {RequestInProgress, RequestDone},
	RequestInProgress: {RequestDone},
}

// RequestTypes lists what a guest (or the system) can raise.
var RequestTypes = []string{"housekeeping", "maintenance", "towels", "water", "laundry", "checkout_clean", "other"}

// CanTransition reports whether `to` is a legal next state from `from`.
func CanTransition[S comparable](machine map[S][]S, from, to S) bool {
	for _, s := range machine[from] {
		if s == to {
			return true
		}
	}
	return false
}

// ---- Folio ----

type FolioKind string

const (
	FolioRoom     FolioKind = "room"
	FolioFood     FolioKind = "food"
	FolioService  FolioKind = "service"
	FolioBanquet  FolioKind = "banquet"
	FolioDiscount FolioKind = "discount"
)

type FolioLine struct {
	ID          int64     `json:"id"`
	StayID      int64     `json:"stayId"`
	Ref         string    `json:"ref"`
	Kind        FolioKind `json:"kind"`
	Description string    `json:"description"`
	AmountPaise Paise     `json:"amountPaise"`
	GSTRateBP   int       `json:"gstRateBp"`
	HSNSAC      string    `json:"hsnSac"`
	CreatedAt   string    `json:"createdAt"`
}
