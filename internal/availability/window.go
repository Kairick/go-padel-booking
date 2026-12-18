package availability

import (
	"errors"
	"time"
)

// DaysAhead is how far ahead slots are shown: today plus 6 days, so on Monday
// a client sees Monday to Sunday (owner's decision, task 1-5c).
const DaysAhead = 6

// Errors of CheckDate. Both are the client's mistake (HTTP 400).
var (
	ErrDateInPast     = errors.New("date is in the past")
	ErrDateTooFarAway = errors.New("date is more than 6 days ahead")
)

// CheckDate reports whether date (only its year, month and day are used) is
// within the window: from today to today + DaysAhead, where "today" is now's
// date in the club's time zone, not the server's. At 01:00 in Batumi the
// server (UTC) still has yesterday's date.
func CheckDate(loc *time.Location, date, now time.Time) error {
	days := daysBetween(now.In(loc), date)
	switch {
	case days < 0:
		return ErrDateInPast
	case days > DaysAhead:
		return ErrDateTooFarAway
	}
	return nil
}

// daysBetween counts calendar days from a's date to b's date, each read in its
// own location. Both dates are moved to UTC midnight, where every day is
// exactly 24 hours long (no clock changes), so the division is exact.
func daysBetween(a, b time.Time) int {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	from := time.Date(ay, am, ad, 0, 0, 0, 0, time.UTC)
	to := time.Date(by, bm, bd, 0, 0, 0, 0, time.UTC)
	return int(to.Sub(from) / (24 * time.Hour))
}

// NotStarted returns the slots that start after now. A slot already in
// progress is left out too (owner's decision: at 12:30 the 12:00–13:00 slot
// is too late to book). The input is not changed.
func NotStarted(slots []SlotCourts, now time.Time) []SlotCourts {
	out := []SlotCourts{}
	for _, sc := range slots {
		if sc.Slot.Start.After(now) {
			out = append(out, sc)
		}
	}
	return out
}
