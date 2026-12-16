package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	gst "github.com/kiwileaf/pandawan-hms/internal/billing"
	"slices"
	"strconv"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
	"github.com/kiwileaf/pandawan-hms/internal/events"
	"github.com/kiwileaf/pandawan-hms/internal/modules/audit"
	"github.com/kiwileaf/pandawan-hms/internal/modules/folio"
	"github.com/kiwileaf/pandawan-hms/internal/store"
)

const stayActive = "active"

// Service holds the billing rules. now is injectable so tests can pin the
// IST date (nights, financial year).
type Service struct {
	st  *store.Store
	pub events.Publisher
	now func() time.Time
}

type ChargeInput struct {
	Kind        domain.FolioKind `json:"kind"`
	Description string           `json:"description"`
	AmountPaise domain.Paise     `json:"amountPaise"`
}

type DiscountInput struct {
	AmountPaise domain.Paise `json:"amountPaise"`
	Reason      string       `json:"reason"`
}

// AddCharge posts a manual service charge once per idempotency key.
func (s *Service) AddCharge(ctx context.Context, staffID, stayID int64, key string, in ChargeInput) (domain.FolioLine, bool, error) {
	if in.Kind != domain.FolioService {
		return domain.FolioLine{}, false, invalid("kind must be 'service'")
	}
	desc, err := requiredText("description", in.Description, maxTextLen)
	if err != nil {
		return domain.FolioLine{}, false, err
	}
	if err := validAmount("amountPaise", in.AmountPaise, false); err != nil {
		return domain.FolioLine{}, false, err
	}
	l := folio.Line{StayID: stayID, Ref: "charge:" + key, Kind: domain.FolioService, Description: desc, AmountPaise: in.AmountPaise}
	return s.postManualLine(ctx, staffID, l, "folio.charge", map[string]any{}, nil)
}

// AddDiscount posts a negative line at the room's GST slab, capped at the
// stay's room charges net of earlier discounts. Discounts share the room slab,
// so a larger discount would be clamped away by billing.Compute and the
// invoice would no longer match the folio.
func (s *Service) AddDiscount(ctx context.Context, staffID, stayID int64, key string, in DiscountInput) (domain.FolioLine, bool, error) {
	reason, err := requiredText("reason", in.Reason, maxReasonLength)
	if err != nil {
		return domain.FolioLine{}, false, err
	}
	if err := validAmount("amountPaise", in.AmountPaise, false); err != nil {
		return domain.FolioLine{}, false, err
	}
	l := folio.Line{StayID: stayID, Ref: "discount:" + key, Kind: domain.FolioDiscount,
		Description: "Discount: " + reason, AmountPaise: -in.AmountPaise}
	capCheck := func(tx *sql.Tx, st stayRow) error {
		limit, err := s.discountableSubtotal(ctx, tx, st)
		if err != nil {
			return err
		}
		if in.AmountPaise > limit {
			return invalid("discount ₹%s exceeds the room charges of ₹%s", formatINR(in.AmountPaise), formatINR(max(limit, 0)))
		}
		return nil
	}
	return s.postManualLine(ctx, staffID, l, "discount.add", map[string]any{"reason": reason}, capCheck)
}

// discountableSubtotal is room charges (including room nights to date that
// checkout will post) plus earlier (negative) discounts.
func (s *Service) discountableSubtotal(ctx context.Context, q store.Querier, st stayRow) (domain.Paise, error) {
	lines, err := folio.List(ctx, q, st.ID)
	if err != nil {
		return 0, err
	}
	refs := map[string]bool{}
	var sum domain.Paise
	for _, l := range lines {
		refs[l.Ref] = true
		switch l.Kind {
		case domain.FolioRoom, domain.FolioDiscount:
			sum += l.AmountPaise
		}
	}
	nights, err := s.pendingNights(st)
	if err != nil {
		return 0, err
	}
	for _, n := range nights {
		if !refs[n.Ref] {
			sum += n.AmountPaise
		}
	}
	return sum, nil
}

// pendingNights builds the room-night folio lines for the stay up to today.
func (s *Service) pendingNights(st stayRow) ([]folio.Line, error) {
	in, err := time.Parse(time.RFC3339, st.CheckedInAt)
	if err != nil {
		return nil, fmt.Errorf("stay %d checked_in_at: %w", st.ID, err)
	}
	out := []folio.Line{}
	for _, d := range stayNights(in, s.now()) {
		out = append(out, folio.Line{
			StayID:      st.ID,
			Ref:         "room:" + strconv.FormatInt(st.ID, 10) + ":" + d.Format(isoDate),
			Kind:        domain.FolioRoom,
			Description: fmt.Sprintf("Room %s (%s) — night of %s", st.RoomNumber, st.RoomType, d.Format(displayDate)),
			AmountPaise: st.TariffPaise,
		})
	}
	return out, nil
}

// postManualLine claims the line's ref once, inside one tx with its audit
// entry. A repeat (same ref) returns the original line with created=false.
func (s *Service) postManualLine(ctx context.Context, staffID int64, l folio.Line, action string,
	detail map[string]any, check func(tx *sql.Tx, st stayRow) error) (domain.FolioLine, bool, error) {
	var out domain.FolioLine
	created := false
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		existing, err := lineByRef(ctx, tx, l.Ref)
		if err == nil {
			if existing.StayID != l.StayID {
				return conflict("Idempotency-Key was already used for another stay")
			}
			out = existing
			return nil
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if voided, err := folio.Voided(ctx, tx, l.Ref); err != nil {
			return err
		} else if voided {
			return conflict("this charge was deleted by the owner; send it as a new request to post it again")
		}
		st, err := loadStay(ctx, tx, l.StayID)
		if err != nil {
			return err
		}
		if st.Status != stayActive {
			return conflict("stay is closed")
		}
		if check != nil {
			if err := check(tx, st); err != nil {
				return err
			}
		}
		if _, err := folio.Post(ctx, tx, l, st.TariffPaise); err != nil {
			return err
		}
		if out, err = lineByRef(ctx, tx, l.Ref); err != nil {
			return err
		}
		detail["line"] = out
		created = true
		return audit.Record(ctx, tx, staffID, action, "stay", st.ID, detail)
	})
	return out, created, err
}

// DeleteLine removes a folio line from an active stay (owner only, audited).
func (s *Service) DeleteLine(ctx context.Context, staffID, lineID int64) (domain.FolioLine, error) {
	var line domain.FolioLine
	err := s.st.InTx(ctx, func(tx *sql.Tx) error {
		var err error
		if line, err = lineByID(ctx, tx, lineID); err != nil {
			return err
		}
		st, err := loadStay(ctx, tx, line.StayID)
		if err != nil {
			return err
		}
		if st.Status != stayActive {
			return conflict("stay is closed; its invoice is final")
		}
		if err := folio.Void(ctx, tx, line); err != nil {
			return err
		}
		return audit.Record(ctx, tx, staffID, "folio.delete", "stay", st.ID, map[string]any{"line": line})
	})
	return line, err
}

// FolioView is a stay's bill so far. For an active stay, PendingLines are the
// room nights checkout will post as of today, and Totals include them, so the
// totals match what the invoice would be if the guest checked out now.
type FolioView struct {
	Lines        []domain.FolioLine `json:"lines"`
	PendingLines []domain.FolioLine `json:"pendingLines"`
	Totals       gst.Totals         `json:"totals"`
}

// Folio returns the stay's posted lines plus, while it is active, the room
// nights not posted yet.
func (s *Service) Folio(ctx context.Context, stayID int64) (FolioView, error) {
	st, err := loadStay(ctx, s.st.DB, stayID)
	if err != nil {
		return FolioView{}, err
	}
	lines, err := folio.List(ctx, s.st.DB, stayID)
	if err != nil {
		return FolioView{}, err
	}
	view := FolioView{Lines: lines, PendingLines: []domain.FolioLine{}}
	if st.Status == stayActive {
		nights, err := s.pendingNights(st)
		if err != nil {
			return FolioView{}, err
		}
		posted := map[string]bool{}
		for _, l := range lines {
			posted[l.Ref] = true
		}
		for _, n := range nights {
			if posted[n.Ref] {
				continue
			}
			rate := gst.RateFor(n.Kind, st.TariffPaise)
			view.PendingLines = append(view.PendingLines, domain.FolioLine{StayID: n.StayID, Ref: n.Ref, Kind: n.Kind,
				Description: n.Description, AmountPaise: n.AmountPaise, GSTRateBP: rate.BP, HSNSAC: rate.HSNSAC})
		}
	}
	view.Totals = gst.Compute(append(slices.Clone(lines), view.PendingLines...))
	return view, nil
}
