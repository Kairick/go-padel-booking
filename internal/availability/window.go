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
	today := utcMidnight(now.In(loc))
	day := utcMidnight(date)
	switch {
	case day.Before(today):
		return ErrDateInPast
	case day.After(today.AddDate(0, 0, DaysAhead)):
		return ErrDateTooFarAway
	}
	return nil
}

// utcMidnight keeps only t's calendar date (read in t's own location) and
// puts it at midnight UTC. UTC has no clock changes, so two such values
// compare as plain calendar dates. No subtraction: Time.Sub saturates at
// about 292 years (Codex review of PR #30).
func utcMidnight(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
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
