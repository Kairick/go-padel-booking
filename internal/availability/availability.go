// Package availability computes free court slots for one day.
//
// A day is cut into a fixed grid of one-hour slots from opening time, back to
// back (option A of the 1-1 brief). Opening hours must be a whole number of
// slots, so no time is lost at the end of the day. There is no database here:
// busy intervals are an input.
package availability

import (
	"errors"
	"time"
)

// SlotLength is the length of every slot. Owner's decision: one hour, as in
// the Batumi clubs; two slots in a row make two hours, enough for an americano.
const SlotLength = time.Hour

// Interval is the time range [Start, End): Start is included, End is not.
// So 10:00–11:00 and 11:00–12:00 do not overlap.
type Interval struct {
	Start time.Time
	End   time.Time
}

// Overlaps reports whether a and b share at least one moment. An empty or
// inverted interval (End not after Start) contains no time and overlaps nothing.
func (a Interval) Overlaps(b Interval) bool {
	return a.Start.Before(a.End) && b.Start.Before(b.End) &&
		a.Start.Before(b.End) && b.Start.Before(a.End)
}

// Schedule is a club's working day.
type Schedule struct {
	// Location is the club's time zone; opening hours are local wall-clock time.
	Location *time.Location
	// Open and Close are wall-clock times as an offset from midnight,
	// e.g. 8*time.Hour for 08:00. Close must be after Open, on the same day,
	// and Close - Open must be a whole number of slots.
	Open  time.Duration
	Close time.Duration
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
	// On a clock-change day the real time between them can differ from the
	// wall-clock hours, or be zero if the hours do not exist that day.
	if span := closing.Sub(open); span <= 0 || span%SlotLength != 0 {
		return nil, errors.New("schedule: on this date, after the clock change, opening hours are not a whole number of one-hour slots")
	}

	var free []Interval
	for start := open; !start.Add(SlotLength).After(closing); start = start.Add(SlotLength) {
		slot := Interval{Start: start, End: start.Add(SlotLength)}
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
	case s.Open < 0 || s.Close > 24*time.Hour:
		return errors.New("schedule: opening hours must be within one day")
	case s.Open%time.Minute != 0 || s.Close%time.Minute != 0:
		return errors.New("schedule: opening hours must be whole minutes")
	case s.Close <= s.Open:
		return errors.New("schedule: close must be after open")
	case (s.Close-s.Open)%SlotLength != 0:
		return errors.New("schedule: opening hours must be a whole number of one-hour slots")
	}
	return nil
}

// CourtBusy is one court's busy time on the day. Courts are identified by id
// only: this package cannot use store.Court, because store imports it and Go
// forbids import cycles.
type CourtBusy struct {
	CourtID int64
	Busy    []Interval
}

// SlotCourts is a grid slot and the courts that are free for all of it.
type SlotCourts struct {
	Slot     Interval
	CourtIDs []int64
}

// FreeCourts returns the day's grid slots in time order, each with the ids of
// the courts free for the whole slot, in the order of courts. Slots where no
// court is free are left out (owner's choice: the client sees only what can be
// booked). No slots at all gives an empty, non-nil list.
//
// The grid is built once for the club: all courts of a club share its opening
// hours (option A of the 1-5a brief), so a slot is the same for every court.
func FreeCourts(s Schedule, date time.Time, courts []CourtBusy) ([]SlotCourts, error) {
	grid, err := FreeSlots(s, date, nil)
	if err != nil {
		return nil, err
	}
	out := []SlotCourts{}
	for _, slot := range grid {
		var free []int64
		for _, c := range courts {
			if !overlapsAny(slot, c.Busy) {
				free = append(free, c.CourtID)
			}
		}
		if len(free) > 0 {
			out = append(out, SlotCourts{Slot: slot, CourtIDs: free})
		}
	}
	return out, nil
}
