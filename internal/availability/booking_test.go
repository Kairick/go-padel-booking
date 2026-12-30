package availability

import (
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestBookingTime(t *testing.T) {
	loc := tbilisi(t)
	s := Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour}
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 12, day, hour, minute, 0, 0, loc) }
	now := at(24, 12, 30)
	tests := []struct {
		name  string
		start time.Time
		hours int
		end   time.Time // of an accepted booking
		want  error
	}{
		{"one hour", at(25, 10, 0), 1, at(25, 11, 0), nil},
		{"three hours", at(25, 10, 0), 3, at(25, 13, 0), nil},
		{"same moment given in UTC", at(25, 10, 0).UTC(), 2, at(25, 12, 0), nil},
		{"first slot", at(25, 8, 0), 1, at(25, 9, 0), nil},
		{"up to closing", at(25, 20, 0), 3, at(25, 23, 0), nil},
		{"next slot today", at(24, 13, 0), 1, at(24, 14, 0), nil},
		{"last day of the window", at(30, 10, 0), 1, at(30, 11, 0), nil},

		{"zero hours", at(25, 10, 0), 0, time.Time{}, ErrBadHours},
		{"negative hours", at(25, 10, 0), -1, time.Time{}, ErrBadHours},
		{"four hours", at(25, 10, 0), 4, time.Time{}, ErrBadHours},
		{"runs past closing", at(25, 21, 0), 3, time.Time{}, ErrPastClosing},
		{"at closing", at(25, 23, 0), 1, time.Time{}, ErrNotSlotStart},
		{"before opening", at(25, 3, 0), 1, time.Time{}, ErrNotSlotStart},
		{"off the grid", at(25, 10, 30), 1, time.Time{}, ErrNotSlotStart},
		{"a second late", at(25, 10, 0).Add(time.Second), 1, time.Time{}, ErrNotSlotStart},
		{"slot in progress", at(24, 12, 0), 1, time.Time{}, ErrAlreadyStarted},
		{"yesterday", at(23, 10, 0), 1, time.Time{}, ErrDateInPast},
		{"a week ahead", at(31, 10, 0), 1, time.Time{}, ErrDateTooFarAway},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BookingTime(s, tt.start, tt.hours, now)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got error %v, want %v", err, tt.want)
			}
			want := Interval{}
			if tt.want == nil {
				want = Interval{Start: tt.start, End: tt.end}
			}
			if !sameSlot(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

// The day is the club's day: 20:00 in Los Angeles is already tomorrow in UTC.
func TestBookingTimeOtherZoneDate(t *testing.T) {
	loc := loadLocation(t, "America/Los_Angeles")
	s := Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour}
	start := time.Date(2026, 12, 30, 20, 0, 0, 0, loc) // the last day of the window
	got, err := BookingTime(s, start.UTC(), 1, time.Date(2026, 12, 24, 12, 30, 0, 0, loc))
	if err != nil || !sameSlot(got, Interval{Start: start, End: start.Add(time.Hour)}) {
		t.Errorf("got %v, %v", got, err)
	}
}

// A slot that starts exactly now has started, as in NotStarted.
func TestBookingTimeStartsNow(t *testing.T) {
	s := Schedule{Location: tbilisi(t), Open: 8 * time.Hour, Close: 23 * time.Hour}
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, s.Location)
	if _, err := BookingTime(s, now, 1, now); !errors.Is(err, ErrAlreadyStarted) {
		t.Errorf("got %v, want ErrAlreadyStarted", err)
	}
}

// A bad schedule is our mistake: an error, but none of the client's ones.
func TestBookingTimeBadSchedule(t *testing.T) {
	loc := prague(t)
	start := time.Date(2026, 3, 29, 10, 0, 0, 0, loc)
	for name, s := range map[string]Schedule{
		"no time zone":                {Open: 8 * time.Hour, Close: 23 * time.Hour},
		"opening time does not exist": {Location: loc, Open: 2*time.Hour + 30*time.Minute, Close: 12*time.Hour + 30*time.Minute},
	} {
		_, err := BookingTime(s, start, 1, start.Add(-24*time.Hour))
		if err == nil {
			t.Errorf("%s: no error", name)
		}
		for _, clientErr := range []error{ErrBadHours, ErrAlreadyStarted, ErrNotSlotStart, ErrPastClosing, ErrDateInPast, ErrDateTooFarAway} {
			if errors.Is(err, clientErr) {
				t.Errorf("%s: got the client's error %v", name, err)
			}
		}
	}
}

// What can be booked is what is shown: a booking is accepted if and only if it
// is 1 to MaxHours long and each of its hours is a slot that GET /slots shows
// at that moment for a court without bookings.
func TestBookingTimeMatchesShownSlots(t *testing.T) {
	zones := []*time.Location{tbilisi(t), prague(t), loadLocation(t, "America/Los_Angeles"), loadLocation(t, "Pacific/Kiritimati")}
	rapid.Check(t, func(t *rapid.T) {
		loc := rapid.SampledFrom(zones).Draw(t, "zone")
		open := time.Duration(rapid.IntRange(8, 20).Draw(t, "open, half-hours")) * 30 * time.Minute // 04:00–10:00
		s := Schedule{Location: loc, Open: open, Close: open + time.Duration(rapid.IntRange(1, 14).Draw(t, "slots"))*time.Hour}
		day := rapid.IntRange(1, 365).Draw(t, "day of 2026")
		now := time.Date(2026, 1, day, 0, rapid.IntRange(0, 24*60-1).Draw(t, "now, minute"), 0, 0, loc)
		start := time.Date(2026, 1, day+rapid.IntRange(-1, 8).Draw(t, "days ahead"), 0,
			30*rapid.IntRange(0, 47).Draw(t, "start, half-hours"), 0, 0, loc)
		hours := rapid.IntRange(0, 5).Draw(t, "hours")

		var shown []Interval
		for ahead := range DaysAhead + 1 {
			free, err := FreeCourts(s, time.Date(2026, 1, day+ahead, 0, 0, 0, 0, time.UTC), []CourtBusy{{CourtID: 1}})
			if err != nil {
				t.Fatal(err)
			}
			for _, sc := range NotStarted(free, now) {
				shown = append(shown, sc.Slot)
			}
		}
		want := hours >= 1 && hours <= 3
		for h := range hours {
			hour := Interval{Start: start.Add(time.Duration(h) * time.Hour), End: start.Add(time.Duration(h+1) * time.Hour)}
			found := false
			for _, slot := range shown {
				found = found || sameSlot(slot, hour)
			}
			want = want && found
		}

		// The client may write the same moment in any zone.
		start = start.In(rapid.SampledFrom(zones).Draw(t, "client's zone"))
		got, err := BookingTime(s, start, hours, now)
		if (err == nil) != want {
			t.Fatalf("start %v, %d h, now %v: error %v, want accepted = %v", start, hours, now, err, want)
		}
		if want && !sameSlot(got, Interval{Start: start, End: start.Add(time.Duration(hours) * time.Hour)}) {
			t.Fatalf("start %v, %d h: got %v", start, hours, got)
		}
	})
}

// WaitingTime has the rules of BookingTime and one more: an hour before the start.
func TestWaitingTime(t *testing.T) {
	loc := tbilisi(t)
	s := Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour}
	start := time.Date(2026, 12, 24, 13, 0, 0, 0, loc)
	tests := []struct {
		name  string
		hours int
		now   time.Time
		want  error
	}{
		{"exactly an hour before", 2, start.Add(-time.Hour), nil},
		{"a second later", 2, start.Add(-time.Hour + time.Second), ErrTooLateToWait},
		{"started", 2, start, ErrAlreadyStarted},
		{"four hours", 4, start.Add(-3 * time.Hour), ErrBadHours},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := WaitingTime(s, start, tt.hours, tt.now)
			if !errors.Is(err, tt.want) {
				t.Fatalf("got error %v, want %v", err, tt.want)
			}
			want := Interval{}
			if tt.want == nil {
				want = Interval{Start: start, End: start.Add(2 * time.Hour)}
			}
			if !sameSlot(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}
