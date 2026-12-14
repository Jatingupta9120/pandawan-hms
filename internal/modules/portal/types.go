package portal

import "github.com/kiwileaf/pandawan-hms/internal/domain"

// MenuItem mirrors `MenuItem` in app/src/lib/types.ts.
type MenuItem struct {
	ID         int64        `json:"id"`
	Name       string       `json:"name"`
	Category   string       `json:"category"`
	PricePaise domain.Paise `json:"pricePaise"`
	Veg        bool         `json:"veg"`
	Available  bool         `json:"available"`
}

// Info is the `PortalInfo` JSON served at GET /api/portal/{token}.
type Info struct {
	Kind         string     `json:"kind"` // room | garden
	Label        string     `json:"label"`
	DND          *bool      `json:"dnd,omitempty"` // rooms only
	HotelName    string     `json:"hotelName"`
	Menu         []MenuItem `json:"menu"`
	RequestTypes []string   `json:"requestTypes"`
	CanOrder     bool       `json:"canOrder"`
	Reason       string     `json:"reason,omitempty"` // why ordering is unavailable
}

// ServiceRequest mirrors `ServiceRequest` in app/src/lib/types.ts, minus the
// staff assignment fields (not shown to guests).
type ServiceRequest struct {
	ID         int64                `json:"id"`
	RoomID     *int64               `json:"roomId,omitempty"`
	RoomNumber string               `json:"roomNumber,omitempty"`
	TableID    *int64               `json:"tableId,omitempty"`
	TableLabel string               `json:"tableLabel,omitempty"`
	Type       string               `json:"type"`
	Note       string               `json:"note"`
	Status     domain.RequestStatus `json:"status"`
	CreatedAt  string               `json:"createdAt"`
	UpdatedAt  string               `json:"updatedAt"`
}

// OrderLine / NewOrder are the POST /orders body. There is deliberately no
// price field: prices come from the menu at order time.
type OrderLine struct {
	MenuItemID int64 `json:"menuItemId"`
	Qty        int   `json:"qty"`
}

type NewOrder struct {
	Items []OrderLine `json:"items"`
	Note  string      `json:"note"`
}

type NewRequest struct {
	Type string `json:"type"`
	Note string `json:"note"`
}
