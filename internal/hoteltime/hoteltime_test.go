package hoteltime

import (
	"testing"
	"time"
)

func TestTodayCrossesUTCMidnight(t *testing.T) {
	// 20:00 UTC on 14 Dec = 01:30 IST on 15 Dec.
	now := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	if got := Today(now); got != "2026-12-15" {
		t.Fatalf("Today = %s", got)
	}
	from, to := DayBoundsUTC(now)
	if from != "2026-12-14T18:30:00Z" || to != "2026-12-15T18:30:00Z" {
		t.Fatalf("bounds = %s %s", from, to)
	}
}
