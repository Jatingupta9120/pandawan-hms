package guests

// JSON shapes mirror app/src/lib/types.ts (Guest, NewGuest, GuestDetail, Stay, OcrResult).

// Guest is the API view of a guest. The KYC file path is never exposed:
// only HasIdImage tells the client an image exists.
type Guest struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	Email      string `json:"email"`
	Address    string `json:"address"`
	IDType     string `json:"idType"`
	IDNumber   string `json:"idNumber"`
	HasIDImage bool   `json:"hasIdImage"`
	GSTIN      string `json:"gstin"`
	CreatedAt  string `json:"createdAt"`
}

// GuestDetail is a guest plus their stays, newest first.
type GuestDetail struct {
	Guest
	Stays []Stay `json:"stays"`
}

// Stay is one row of a guest's stay history.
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

// GuestInput is NewGuest (create) or a partial NewGuest (PATCH): nil = not sent.
type GuestInput struct {
	Name     *string `json:"name"`
	Phone    *string `json:"phone"`
	Email    *string `json:"email"`
	Address  *string `json:"address"`
	IDType   *string `json:"idType"`
	IDNumber *string `json:"idNumber"`
	GSTIN    *string `json:"gstin"`
}

// OcrResult is the best-effort KYC extraction returned by POST /api/kyc/ocr.
type OcrResult struct {
	Name     string `json:"name"`
	IDType   string `json:"idType"`
	IDNumber string `json:"idNumber"`
	Address  string `json:"address"`
	RawText  string `json:"rawText"`
}

// record is the persisted guest row (includes the private image name).
type record struct {
	ID        int64
	Name      string
	Phone     string
	Email     string
	Address   string
	IDType    string
	IDNumber  string
	IDImage   string
	GSTIN     string
	CreatedAt string
}

func (r record) view() Guest {
	return Guest{
		ID: r.ID, Name: r.Name, Phone: r.Phone, Email: r.Email, Address: r.Address,
		IDType: r.IDType, IDNumber: r.IDNumber, HasIDImage: r.IDImage != "",
		GSTIN: r.GSTIN, CreatedAt: r.CreatedAt,
	}
}
