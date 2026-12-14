// Package hoteltime is the single source of truth for the hotel's local time
// (Asia/Kolkata, fixed +05:30 so the binary needs no tzdata). Every "today"
// decision — arrivals, KOT/request "today" scopes, room nights, invoice FY —
// goes through here.
package hoteltime

import "time"

// Zone is the hotel's time zone.
var Zone = time.FixedZone("IST", 5*3600+30*60)

// DateFormat is the YYYY-MM-DD layout used for calendar dates in the API and DB.
const DateFormat = "2006-01-02"

// Today returns the hotel-local calendar date of t as YYYY-MM-DD.
func Today(t time.Time) string { return t.In(Zone).Format(DateFormat) }

// StartOfDay returns hotel-local midnight of t's hotel-local date.
func StartOfDay(t time.Time) time.Time {
	y, m, d := t.In(Zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, Zone)
}

// DayBoundsUTC returns [start, end) of the hotel-local day containing t,
// formatted like store.Now() (RFC3339 UTC) so they compare with created_at columns.
func DayBoundsUTC(t time.Time) (string, string) {
	s := StartOfDay(t)
	return s.UTC().Format(time.RFC3339), s.AddDate(0, 0, 1).UTC().Format(time.RFC3339)
}

// ParseDate parses YYYY-MM-DD as a hotel-local date.
func ParseDate(s string) (time.Time, error) { return time.ParseInLocation(DateFormat, s, Zone) }
