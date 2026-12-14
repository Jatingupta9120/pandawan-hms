package booking

import (
	"errors"
	"fmt"
	"time"

	"github.com/kiwileaf/pandawan-hms/internal/domain"
)

// ist is the hotel's local zone. A fixed offset avoids depending on tzdata
// being installed on the server (India has no DST).
var ist = time.FixedZone("IST", 5*3600+30*60)

const (
	dateLayout = "2006-01-02"
	maxNights  = 30
)

// todayIST is the hotel-local date (YYYY-MM-DD) at instant now.
func todayIST(now time.Time) string { return now.In(ist).Format(dateLayout) }

// istDayRangeUTC returns [start, end) of an IST calendar day as RFC3339 UTC
// strings, comparable with created_at columns written by store.Now().
func istDayRangeUTC(day string) (string, string, error) {
	d, err := time.ParseInLocation(dateLayout, day, ist)
	if err != nil {
		return "", "", err
	}
	return d.UTC().Format(time.RFC3339), d.AddDate(0, 0, 1).UTC().Format(time.RFC3339), nil
}

// stayRange is a validated [checkIn, checkOut) date range.
type stayRange struct {
	CheckIn, CheckOut string
	Nights            int
	StartsToday       bool
}

func invalid(msg string) error { return errors.Join(domain.ErrInvalid, errors.New(msg)) }

// parseStayRange validates guest-entered dates: checkIn >= today (IST),
// checkOut > checkIn, at most maxNights nights.
func parseStayRange(checkIn, checkOut string, now time.Time) (stayRange, error) {
	in, err1 := time.ParseInLocation(dateLayout, checkIn, ist)
	out, err2 := time.ParseInLocation(dateLayout, checkOut, ist)
	if err1 != nil || err2 != nil {
		return stayRange{}, invalid("checkIn and checkOut must be dates (YYYY-MM-DD)")
	}
	today := todayIST(now)
	if checkIn < today {
		return stayRange{}, invalid("check-in date is in the past")
	}
	nights := int(out.Sub(in).Hours()+1) / 24 // +1h guards against any offset rounding
	if nights < 1 {
		return stayRange{}, invalid("check-out must be after check-in")
	}
	if nights > maxNights {
		return stayRange{}, invalid(fmt.Sprintf("stays longer than %d nights: please call the resort", maxNights))
	}
	return stayRange{CheckIn: checkIn, CheckOut: checkOut, Nights: nights, StartsToday: checkIn == today}, nil
}
