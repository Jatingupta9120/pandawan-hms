package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	gst "github.com/kiwileaf/pandawan-hms/internal/billing"
	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/modules/audit"
	"github.com/kiwileaf/pandawan-hms/internal/modules/folio"
	"github.com/kiwileaf/pandawan-hms/internal/modules/guests"
	"github.com/kiwileaf/pandawan-hms/internal/roomstate"
	"github.com/kiwileaf/pandawan-hms/internal/servicereq"
)

type CheckoutInput struct {
	BillToName  string `json:"billToName"`
	BillToGSTIN string `json:"billToGstin"`
	PaymentMode string `json:"paymentMode"`
}

type BanquetInvoiceInput struct {
	PaymentMode string `json:"paymentMode"`
}

type NewBanquet struct {
	CustomerName  string       `json:"customerName"`
	CustomerPhone string       `json:"customerPhone"`
	CustomerGSTIN string       `json:"customerGstin"`
	EventDate     string       `json:"eventDate"`
	HallPaise     domain.Paise `json:"hallPaise"`
	Plates        int64        `json:"plates"`
	PerPlatePaise domain.Paise `json:"perPlatePaise"`
	ExtrasPaise   domain.Paise `json:"extrasPaise"`
}

// Checkout freezes the stay's GST invoice and closes the stay in one
// transaction. Idempotent: if the stay already has an invoice it is returned
// with created=false and nothing else changes.
func (s *Service) Checkout(ctx context.Context, staffID, stayID int64, in CheckoutInput) (Invoice, bool, error) {
	if id, err := invoiceIDByStay(ctx, s.st.DB, stayID); err == nil {
		inv, err := getInvoice(ctx, s.st.DB, id)
		return inv, false, err
	} else if !errors.Is(err, domain.ErrNotFound) {
		return Invoice{}, false, err
	}
	if err := validPaymentMode(in.PaymentMode); err != nil {
		return Invoice{}, false, err
	}
	billGSTIN, err := normalizeGSTIN(in.BillToGSTIN)
	if err != nil {
		return Invoice{}, false, err
	}
	billName := strings.TrimSpace(in.BillToName)
	if len([]rune(billName)) > maxTextLen {
		return Invoice{}, false, invalid("billToName is too long")
	}

	var (
		invID, roomID, requestID int64
		created, requestCreated  bool
	)
	err = s.st.InTx(ctx, func(tx *sql.Tx) error {
		if id, err := invoiceIDByStay(ctx, tx, stayID); err == nil { // lost a race with another checkout
			invID = id
			return nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		st, err := loadStay(ctx, tx, stayID)
		if err != nil {
			return err
		}
		if st.Status != stayActive {
			return conflict("stay is already closed")
		}
		pending, err := countPendingOrders(ctx, tx, stayID)
		if err != nil {
			return err
		}
		if pending > 0 {
			return conflict("deliver or cancel pending kitchen orders first (%d open)", pending)
		}
		nights, err := s.pendingNights(st)
		if err != nil {
			return err
		}
		for _, n := range nights {
			if _, err := folio.Post(ctx, tx, n, st.TariffPaise); err != nil {
				return err
			}
		}
		lines, err := folio.List(ctx, tx, stayID)
		if err != nil {
			return err
		}
		name, gstin := billName, billGSTIN
		if name == "" {
			name = st.GuestName
			if gstin == "" {
				gstin = st.GuestGSTIN
			}
		}
		now := s.now()
		totals := gst.Compute(lines)
		invID, err = insertInvoice(ctx, tx, newInvoice{
			StayID: &st.ID, BillToName: name, BillToGSTIN: gstin, PaymentMode: in.PaymentMode,
			Lines: lines, Totals: totals, CreatedAt: utcStamp(now), FY: financialYear(now),
		})
		if err != nil {
			return err
		}
		if err := recordInvoice(ctx, tx, staffID, invID, totals, in.PaymentMode, "stayId", st.ID); err != nil {
			return err
		}
		if err := closeStay(ctx, tx, st.ID, utcStamp(now)); err != nil {
			return err
		}
		if err := roomstate.SetStatus(ctx, tx, st.RoomID, domain.RoomOccupied, domain.RoomDirty); err != nil {
			return err
		}
		// The next guest must not inherit this guest's do-not-disturb.
		if err := roomstate.SetDND(ctx, tx, st.RoomID, false); err != nil {
			return err
		}
		if st.ReservationID != nil {
			if err := markReservationCheckedOut(ctx, tx, *st.ReservationID); err != nil {
				return err
			}
		}
		roomID = st.RoomID
		requestID, requestCreated, err = servicereq.Create(ctx, tx, servicereq.New{
			IdempotencyKey: "checkout:" + strconv.FormatInt(st.ID, 10),
			RoomID:         &st.RoomID,
			Type:           "checkout_clean",
			Note:           "Checkout clean — Room " + st.RoomNumber,
		})
		created = true
		return err
	})
	if err != nil {
		return Invoice{}, false, err
	}
	if created {
		s.pub.Publish(events.Event{Topic: events.TopicRooms, Type: "stay.checked_out",
			Data: map[string]any{"stayId": stayID, "roomId": roomID, "invoiceId": invID}})
		roomstate.Publish(s.pub, roomID, domain.RoomDirty)
		if requestCreated {
			servicereq.Publish(s.pub, requestID)
		}
	}
	inv, err := getInvoice(ctx, s.st.DB, invID)
	return inv, created, err
}

// CreateBanquet validates and stores a banquet booking once per idempotency key.
func (s *Service) CreateBanquet(ctx context.Context, staffID int64, key string, in NewBanquet) (Banquet, bool, error) {
	name, err := requiredText("customerName", in.CustomerName, maxTextLen)
	if err != nil {
		return Banquet{}, false, err
	}
	phone := guests.NormalizePhone(in.CustomerPhone)
	if phone == "" {
		return Banquet{}, false, invalid("customerPhone must be a valid 10-digit mobile number")
	}
	gstin, err := normalizeGSTIN(in.CustomerGSTIN)
	if err != nil {
		return Banquet{}, false, err
	}
	if _, err := parseISTDate(in.EventDate); err != nil {
		return Banquet{}, false, err
	}
	if in.Plates < 0 || in.Plates > maxPlates {
		return Banquet{}, false, invalid("plates must be between 0 and %d", maxPlates)
	}
	for _, a := range []struct {
		field string
		v     domain.Paise
	}{{"hallPaise", in.HallPaise}, {"perPlatePaise", in.PerPlatePaise}, {"extrasPaise", in.ExtrasPaise}} {
		if err := validAmount(a.field, a.v, true); err != nil {
			return Banquet{}, false, err
		}
	}
	if total := in.HallPaise + in.Plates*in.PerPlatePaise + in.ExtrasPaise; total <= 0 {
		return Banquet{}, false, invalid("banquet total must be greater than 0")
	}
	var (
		b       Banquet
		created bool
	)
	err = s.st.InTx(ctx, func(tx *sql.Tx) error {
		var err error
		b, created, err = insertBanquet(ctx, tx, key, Banquet{
			CustomerName: name, CustomerPhone: phone, CustomerGSTIN: gstin, EventDate: in.EventDate,
			HallPaise: in.HallPaise, Plates: in.Plates, PerPlatePaise: in.PerPlatePaise, ExtrasPaise: in.ExtrasPaise,
		})
		if err != nil || !created {
			return err
		}
		return audit.Record(ctx, tx, staffID, "banquet.create", "banquet", b.ID, b)
	})
	return b, created, err
}

// banquetLines turns a banquet into synthetic invoice lines (kind banquet).
func banquetLines(b Banquet, createdAt string) []domain.FolioLine {
	rate := gst.RateFor(domain.FolioBanquet, 0)
	parts := []struct {
		ref, desc string
		amount    domain.Paise
	}{
		{"hall", "Hall rental — " + displayEventDate(b.EventDate), b.HallPaise},
		{"plates", fmt.Sprintf("%d plates × ₹%s", b.Plates, formatRupees(b.PerPlatePaise)), b.Plates * b.PerPlatePaise},
		{"extras", "Extras", b.ExtrasPaise},
	}
	out := []domain.FolioLine{}
	for _, p := range parts {
		if p.amount <= 0 {
			continue
		}
		out = append(out, domain.FolioLine{
			ID: int64(len(out) + 1), Ref: fmt.Sprintf("banquet:%d:%s", b.ID, p.ref), Kind: domain.FolioBanquet,
			Description: p.desc, AmountPaise: p.amount, GSTRateBP: rate.BP, HSNSAC: rate.HSNSAC, CreatedAt: createdAt,
		})
	}
	return out
}

func displayEventDate(d string) string {
	t, err := parseISTDate(d)
	if err != nil {
		return d
	}
	return t.Format(displayDate)
}

// InvoiceBanquet freezes a banquet's invoice and marks it billed (booked→billed
// CAS). Idempotent via UNIQUE banquet_id: a repeat returns the same invoice.
func (s *Service) InvoiceBanquet(ctx context.Context, staffID, banquetID int64, in BanquetInvoiceInput) (Invoice, bool, error) {
	if id, err := invoiceIDByBanquet(ctx, s.st.DB, banquetID); err == nil {
		inv, err := getInvoice(ctx, s.st.DB, id)
		return inv, false, err
	} else if !errors.Is(err, domain.ErrNotFound) {
		return Invoice{}, false, err
	}
	if err := validPaymentMode(in.PaymentMode); err != nil {
		return Invoice{}, false, err
	}
	var invID int64
	created := false
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		if id, err := invoiceIDByBanquet(ctx, tx, banquetID); err == nil {
			invID = id
			return nil
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		b, err := getBanquet(ctx, tx, banquetID)
		if err != nil {
			return err
		}
		if err := setBanquetStatus(ctx, tx, b.ID, "booked", "billed"); err != nil {
			return err
		}
		now := s.now()
		stamp := utcStamp(now)
		lines := banquetLines(b, stamp)
		totals := gst.Compute(lines)
		invID, err = insertInvoice(ctx, tx, newInvoice{
			BanquetID: &b.ID, BillToName: b.CustomerName, BillToGSTIN: b.CustomerGSTIN, PaymentMode: in.PaymentMode,
			Lines: lines, Totals: totals, CreatedAt: stamp, FY: financialYear(now),
		})
		if err != nil {
			return err
		}
		created = true
		return recordInvoice(ctx, tx, staffID, invID, totals, in.PaymentMode, "banquetId", b.ID)
	})
	if err != nil {
		return Invoice{}, false, err
	}
	inv, err := getInvoice(ctx, s.st.DB, invID)
	return inv, created, err
}

// ListInvoices returns invoices whose IST creation date is in [from, to]
// (YYYY-MM-DD; to defaults to today IST, from to `to`).
func (s *Service) ListInvoices(ctx context.Context, from, to string) ([]InvoiceSummary, error) {
	if to == "" {
		to = istDay(s.now()).Format(isoDate)
	}
	if from == "" {
		from = to
	}
	f, err := parseISTDate(from)
	if err != nil {
		return nil, err
	}
	t, err := parseISTDate(to)
	if err != nil {
		return nil, err
	}
	if t.Before(f) {
		return nil, invalid("to must not be before from")
	}
	if t.Sub(f) > 366*24*time.Hour {
		return nil, invalid("date range is limited to one year")
	}
	return listInvoices(ctx, s.st.DB, utcStamp(f), utcStamp(t.AddDate(0, 0, 1)))
}

// recordInvoice writes the owner-visible audit entry for a newly issued invoice.
func recordInvoice(ctx context.Context, tx *sql.Tx, staffID, invID int64, t gst.Totals, mode, sourceKey string, sourceID int64) error {
	number, err := invoiceNumber(ctx, tx, invID)
	if err != nil {
		return err
	}
	return audit.Record(ctx, tx, staffID, "invoice.issue", "invoice", invID, map[string]any{
		"number": number, sourceKey: sourceID, "totalPaise": t.TotalPaise, "paymentMode": mode,
	})
}
