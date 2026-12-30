package availability

import (
	"errors"
	"slices"
	"time"
)

// MaxHours is the longest single booking. Owner's decision: enough for an
// americano, and nobody takes a court for the whole day in one go.
const MaxHours = 3

// CancelBefore is how long before its start a booking can still be cancelled.
// Owner's decision: later the club has no time to sell the court again.
const CancelBefore = time.Hour

// HoldFor is how long a new booking keeps its courts while it waits for payment.
// Owner's decision: a court must not stand idle for long.
const HoldFor = 15 * time.Minute

// Errors of BookingTime, together with those of CheckDate: the client's mistake.
var (
	ErrBadHours       = errors.New("a booking is 1 to 3 hours long")
	ErrAlreadyStarted = errors.New("this time has already started")
	ErrNotSlotStart   = errors.New("no slot starts at this time")
	ErrPastClosing    = errors.New("the booking would end after closing time")
)

// ErrTooLateToWait is the one more error of WaitingTime.
var ErrTooLateToWait = errors.New("too late to wait for a court: the time starts in less than an hour")

// BookingTime returns the interval of a booking that starts at start and lasts
// the given number of hours, or an error if it cannot be booked. It looks the
// time up in the grid of FreeSlots, so what can be booked is what is shown.
// Whether the court is free is not checked here: the database decides that.
//
// Any other error means the schedule is wrong for that date, not the request.
func BookingTime(s Schedule, start time.Time, hours int, now time.Time) (Interval, error) {
	if err := s.validate(); err != nil {
		return Interval{}, err
	}
	if hours < 1 || hours > MaxHours {
		return Interval{}, ErrBadHours
	}
	// The same moment on the club's clock: its date is the club's date.
	start = start.In(s.Location)
	if err := CheckDate(s.Location, start, now); err != nil {
		return Interval{}, err
	}
	if !start.After(now) {
		return Interval{}, ErrAlreadyStarted
	}

	grid, err := FreeSlots(s, start, nil)
	if err != nil {
		return Interval{}, err
	}
	first := slices.IndexFunc(grid, func(slot Interval) bool { return slot.Start.Equal(start) })
	if first == -1 {
		return Interval{}, ErrNotSlotStart
	}
	last := first + hours - 1
	if last >= len(grid) {
		return Interval{}, ErrPastClosing
	}
	return Interval{Start: grid[first].Start, End: grid[last].End}, nil
}

// WaitingTime is BookingTime for the waiting list. The time must also be at least
// CancelBefore away: later nobody can cancel a paid booking, so a court hardly
// becomes free. Owner's decision.
func WaitingTime(s Schedule, start time.Time, hours int, now time.Time) (Interval, error) {
	slot, err := BookingTime(s, start, hours, now)
	if err != nil {
		return Interval{}, err
	}
	if slot.Start.Before(now.Add(CancelBefore)) {
		return Interval{}, ErrTooLateToWait
	}
	return slot, nil
}
