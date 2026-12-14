// Package billing holds pure GST / invoice math (no I/O). Unit-tested.
//
// Rates reflect GST 2.0 (effective 22-Sep-2025) for hotels:
//   - Room tariff <= ₹7,500/night: 5% (without ITC)   SAC 996311
//   - Room tariff  > ₹7,500/night: 18%                 SAC 996311
//   - Restaurant/room-service food in a hotel whose room tariffs are <= ₹7,500: 5%   SAC 996331
//   - Banquet / outdoor catering: 18%                  SAC 996334
//
// CONFIRM WITH THE RESORT'S CA BEFORE GO-LIVE. Change rates only here.
package billing

import "github.com/kiwileaf/pandawan-hms/internal/domain"

// RoomTariffThreshold is the per-night tariff above which rooms attract 18%.
const RoomTariffThreshold domain.Paise = 7500_00

type Rate struct {
	BP     int    // basis points: 500 = 5%
	HSNSAC string // SAC code printed on invoice
}

var (
	rateRoomLow  = Rate{BP: 500, HSNSAC: "996311"}
	rateRoomHigh = Rate{BP: 1800, HSNSAC: "996311"}
	rateFood     = Rate{BP: 500, HSNSAC: "996331"}
	rateBanquet  = Rate{BP: 1800, HSNSAC: "996334"}
	rateService  = Rate{BP: 1800, HSNSAC: "999799"}
)

// RateFor returns the GST rate for a folio line kind. Discounts inherit the
// room rate so they reduce taxable value at the same slab.
func RateFor(kind domain.FolioKind, roomTariffPaise domain.Paise) Rate {
	switch kind {
	case domain.FolioRoom, domain.FolioDiscount:
		if roomTariffPaise > RoomTariffThreshold {
			return rateRoomHigh
		}
		return rateRoomLow
	case domain.FolioFood:
		return rateFood
	case domain.FolioBanquet:
		return rateBanquet
	default:
		return rateService
	}
}

// SlabTotal is the tax breakup for one GST rate.
type SlabTotal struct {
	RateBP       int          `json:"rateBp"`
	TaxablePaise domain.Paise `json:"taxablePaise"`
	CGSTPaise    domain.Paise `json:"cgstPaise"`
	SGSTPaise    domain.Paise `json:"sgstPaise"`
}

type Totals struct {
	SubtotalPaise domain.Paise `json:"subtotalPaise"`
	CGSTPaise     domain.Paise `json:"cgstPaise"`
	SGSTPaise     domain.Paise `json:"sgstPaise"`
	TotalPaise    domain.Paise `json:"totalPaise"`
	Slabs         []SlabTotal  `json:"slabs"`
}

// Compute groups lines by GST rate and splits tax into CGST + SGST
// (intra-state supply, Uttar Pradesh). Tax is computed per slab on the
// aggregate taxable value and rounded half-up to the paisa, as on a GST invoice.
func Compute(lines []domain.FolioLine) Totals {
	byRate := map[int]domain.Paise{}
	order := []int{}
	for _, l := range lines {
		if _, ok := byRate[l.GSTRateBP]; !ok {
			order = append(order, l.GSTRateBP)
		}
		byRate[l.GSTRateBP] += l.AmountPaise
	}
	var t Totals
	t.Slabs = []SlabTotal{}
	for _, bp := range order {
		taxable := byRate[bp]
		if taxable < 0 {
			taxable = 0 // discount can't make a slab negative
		}
		half := roundDiv(taxable*int64(bp), 2*10000)
		t.Slabs = append(t.Slabs, SlabTotal{RateBP: bp, TaxablePaise: taxable, CGSTPaise: half, SGSTPaise: half})
		t.SubtotalPaise += taxable
		t.CGSTPaise += half
		t.SGSTPaise += half
	}
	t.TotalPaise = t.SubtotalPaise + t.CGSTPaise + t.SGSTPaise
	return t
}

// roundDiv divides non-negative a by b rounding half up.
func roundDiv(a, b int64) int64 { return (a + b/2) / b }
