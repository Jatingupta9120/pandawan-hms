package billing

import (
	"testing"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
)

func TestRateFor(t *testing.T) {
	cases := []struct {
		kind   domain.FolioKind
		tariff domain.Paise
		bp     int
		sac    string
	}{
		{domain.FolioRoom, 7500_00, 500, "996311"},
		{domain.FolioRoom, 7500_01, 1800, "996311"},
		{domain.FolioDiscount, 3500_00, 500, "996311"},
		{domain.FolioDiscount, 8500_00, 1800, "996311"},
		{domain.FolioFood, 8500_00, 500, "996331"},
		{domain.FolioBanquet, 0, 1800, "996334"},
		{domain.FolioService, 0, 1800, "999799"},
	}
	for _, c := range cases {
		if r := RateFor(c.kind, c.tariff); r.BP != c.bp || r.HSNSAC != c.sac {
			t.Errorf("RateFor(%s, %d) = %+v", c.kind, c.tariff, r)
		}
	}
}

func TestCompute(t *testing.T) {
	lines := []domain.FolioLine{
		{AmountPaise: 3500_00, GSTRateBP: 500},
		{AmountPaise: 3500_00, GSTRateBP: 500},
		{AmountPaise: 333_33, GSTRateBP: 1800},
		{AmountPaise: -1000_00, GSTRateBP: 500},
	}
	got := Compute(lines)
	// 5%: 6000.00 -> 150.00 each; 18%: 333.33 -> 29.99997 -> 30.00 each (half-up)
	if got.SubtotalPaise != 6333_33 || got.CGSTPaise != 180_00 || got.SGSTPaise != 180_00 || got.TotalPaise != 6693_33 {
		t.Fatalf("totals %+v", got)
	}
	if len(got.Slabs) != 2 || got.Slabs[0].RateBP != 500 || got.Slabs[1].RateBP != 1800 {
		t.Fatalf("slabs %+v", got.Slabs)
	}
	// A discount larger than its slab clamps the slab to zero.
	clamped := Compute([]domain.FolioLine{{AmountPaise: 100_00, GSTRateBP: 500}, {AmountPaise: -200_00, GSTRateBP: 500}})
	if clamped.TotalPaise != 0 || clamped.Slabs[0].TaxablePaise != 0 {
		t.Fatalf("clamp %+v", clamped)
	}
	if empty := Compute(nil); empty.TotalPaise != 0 || empty.Slabs == nil {
		t.Fatalf("empty %+v", empty)
	}
}
