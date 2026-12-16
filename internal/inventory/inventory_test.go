package inventory

import "testing"

func TestCompute(t *testing.T) {
	types := []TypeStat{{Type: "Deluxe", MinTariff: 350000, Sellable: 8}, {Type: "Suite", MinTariff: 850000, Sellable: 3}, {Type: "Hut", MinTariff: 100000, Sellable: 0}}
	got := Compute(types, map[string]int{"Deluxe": 2, "Suite": 5}, map[string]int{"Deluxe": 1})
	want := map[string]int{"Deluxe": 5, "Suite": 0, "Hut": 0}
	for _, a := range got {
		if a.Available != want[a.RoomType] {
			t.Errorf("%s: available %d, want %d", a.RoomType, a.Available, want[a.RoomType])
		}
	}
	if got[0].TariffPaise != 350000 {
		t.Errorf("tariff = %d", got[0].TariffPaise)
	}
}
