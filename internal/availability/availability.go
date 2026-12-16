// Package availability computes free court slots for one day.
//
// A day is cut into a fixed grid from opening time: slots of one length,
// back to back (option A of the 1-1 brief). A slot that does not fit before
// closing is dropped. There is no database here: busy intervals are an input.
package availability

import (
	"errors"
	"time"
)

// Interval is the time range [Start, End): Start is included, End is not.
// So 10:00–11:00 and 11:00–12:00 do not overlap.
type Interval struct {
	Start time.Time
	End   time.Time
}

// Overlaps reports whether a and b share at least one moment.
func (a Interval) Overlaps(b Interval) bool {
	return a.Start.Before(b.End) && b.Start.Before(a.End)
}

// Schedule is a club's working day.
type Schedule struct {
	// Location is the club's time zone; opening hours are local wall-clock time.
	Location *time.Location
	// Open and Close are wall-clock times as an offset from midnight,
	// e.g. 8*time.Hour for 08:00. Close must be after Open, on the same day.
	Open  time.Duration
	Close time.Duration
	// SlotLength is the length of every slot, e.g. 60 or 90 minutes.
	SlotLength time.Duration
}

// FreeSlots returns the grid slots of the given date that overlap no busy
// interval, in time order. Only the year, month and day of date are used:
// they are read as a date in the club's time zone.
func FreeSlots(s Schedule, date time.Time, busy []Interval) ([]Interval, error) {
	if err := s.validate(); err != nil {
		return nil, err
	}
	y, m, d := date.Date()
	// time.Date normalizes overflow: minute 480 becomes 08:00. Built from the
	// wall clock, so a DST change at night does not move opening hours.
	open := time.Date(y, m, d, 0, int(s.Open/time.Minute), 0, 0, s.Location)
	closing := time.Date(y, m, d, 0, int(s.Close/time.Minute), 0, 0, s.Location)

	var free []Interval
	for start := open; !start.Add(s.SlotLength).After(closing); start = start.Add(s.SlotLength) {
		slot := Interval{Start: start, End: start.Add(s.SlotLength)}
		if !overlapsAny(slot, busy) {
			free = append(free, slot)
		}
	}
	return free, nil
}

func overlapsAny(slot Interval, busy []Interval) bool {
	for _, b := range busy {
		if slot.Overlaps(b) {
			return true
		}
	}
	return false
}

func (s Schedule) validate() error {
	switch {
	case s.Location == nil:
		return errors.New("schedule: no time zone")
	case s.SlotLength < time.Minute:
		return errors.New("schedule: slot length must be at least a minute")
	case s.Open < 0 || s.Close > 24*time.Hour:
		return errors.New("schedule: opening hours must be within one day")
	case s.Close <= s.Open:
		return errors.New("schedule: close must be after open")
	}
	return nil
}
