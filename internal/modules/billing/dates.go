package billing

import (
	"errors"
	"fmt"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
)

// ist is Asia/Kolkata (no DST), fixed so the binary needs no tzdata.
var ist = time.FixedZone("IST", 5*3600+30*60)

const (
	isoDate     = "2006-01-02"
	displayDate = "2 Jan 2006"
)

// istDay returns midnight IST of t's IST calendar date.
func istDay(t time.Time) time.Time {
	y, m, d := t.In(ist).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, ist)
}

// financialYear returns the Indian FY (Apr–Mar, IST) of t, e.g. "2026-27".
func financialYear(t time.Time) string {
	t = t.In(ist)
	y := t.Year()
	if t.Month() < time.April {
		y--
	}
	return fmt.Sprintf("%d-%02d", y, (y+1)%100)
}

// stayNights lists the IST nights to bill: from the check-in date up to but
// excluding today's IST date, minimum one night (same-day checkout).
func stayNights(checkedInAt, now time.Time) []time.Time {
	start, end := istDay(checkedInAt), istDay(now)
	out := []time.Time{}
	for d := start; d.Before(end); d = d.AddDate(0, 0, 1) {
		out = append(out, d)
	}
	if len(out) == 0 {
		out = append(out, start)
	}
	return out
}

// parseISTDate parses YYYY-MM-DD as an IST calendar date.
func parseISTDate(s string) (time.Time, error) {
	t, err := time.ParseInLocation(isoDate, s, ist)
	if err != nil {
		return time.Time{}, errors.Join(domain.ErrInvalid, fmt.Errorf("bad date %q (want YYYY-MM-DD)", s))
	}
	return t, nil
}

// utcStamp formats t like store.Now() so stored timestamps compare lexically.
func utcStamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// displayISTDate renders an RFC3339 timestamp as its IST date, e.g. "14 Dec 2026".
func displayISTDate(ts string) string {
	t, err := time.Parse(time.RFC3339, ts)
	if err != nil {
		return ts
	}
	return t.In(ist).Format(displayDate)
}
