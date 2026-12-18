package availability

import (
	"testing"
	"time"
)

// tbilisi is the time zone of our base clubs in Batumi (Georgia has no DST).
func tbilisi(t testing.TB) *time.Location { return loadLocation(t, "Asia/Tbilisi") }

// prague has DST: it checks that clock changes do not move opening hours.
func prague(t testing.TB) *time.Location { return loadLocation(t, "Europe/Prague") }

func loadLocation(t testing.TB, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load time zone %s: %v", name, err)
	}
	return loc
}

func TestFreeSlots(t *testing.T) {
	loc := tbilisi(t)
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 16, h, m, 0, 0, loc) }
	hourly := Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour}

	tests := []struct {
		name      string
		schedule  Schedule
		busy      []Interval
		wantCount int
		wantFirst time.Time
		wantLast  time.Time   // start of the last slot
		wantGone  []time.Time // slot starts that must be missing
	}{
		{
			name:      "whole day free, 60 min",
			schedule:  hourly,
			wantCount: 15, wantFirst: at(8, 0), wantLast: at(22, 0),
		},
		{
			name:      "club opening on the half hour",
			schedule:  Schedule{Location: loc, Open: 8*time.Hour + 30*time.Minute, Close: 22*time.Hour + 30*time.Minute},
			wantCount: 14, wantFirst: at(8, 30), wantLast: at(21, 30),
		},
		{
			name:      "busy slot removed",
			schedule:  hourly,
			busy:      []Interval{{Start: at(10, 0), End: at(11, 0)}},
			wantCount: 14, wantFirst: at(8, 0), wantLast: at(22, 0),
			wantGone: []time.Time{at(10, 0)},
		},
		{
			name:      "busy interval across two slots removes both",
			schedule:  hourly,
			busy:      []Interval{{Start: at(10, 30), End: at(11, 30)}},
			wantCount: 13, wantFirst: at(8, 0), wantLast: at(22, 0),
			wantGone: []time.Time{at(10, 0), at(11, 0)},
		},
		{
			name:      "busy interval inside a slot removes it",
			schedule:  hourly,
			busy:      []Interval{{Start: at(9, 30), End: at(9, 45)}},
			wantCount: 14, wantFirst: at(8, 0), wantLast: at(22, 0),
			wantGone: []time.Time{at(9, 0)},
		},
		{
			name:      "empty and inverted busy intervals block nothing",
			schedule:  hourly,
			busy:      []Interval{{Start: at(9, 30), End: at(9, 30)}, {Start: at(11, 0), End: at(10, 0)}},
			wantCount: 15, wantFirst: at(8, 0), wantLast: at(22, 0),
		},
		{
			name:      "busy interval ending at a slot start does not touch that slot",
			schedule:  hourly,
			busy:      []Interval{{Start: at(7, 0), End: at(8, 0)}},
			wantCount: 15, wantFirst: at(8, 0), wantLast: at(22, 0),
		},
		{
			name:      "busy interval on another day is ignored",
			schedule:  hourly,
			busy:      []Interval{{Start: at(10, 0).AddDate(0, 0, 1), End: at(11, 0).AddDate(0, 0, 1)}},
			wantCount: 15, wantFirst: at(8, 0), wantLast: at(22, 0),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := FreeSlots(tt.schedule, day, tt.busy)
			if err != nil {
				t.Fatalf("FreeSlots: %v", err)
			}
			if len(got) != tt.wantCount {
				t.Fatalf("got %d slots, want %d: %v", len(got), tt.wantCount, got)
			}
			if !got[0].Start.Equal(tt.wantFirst) {
				t.Errorf("first slot starts at %v, want %v", got[0].Start, tt.wantFirst)
			}
			if last := got[len(got)-1]; !last.Start.Equal(tt.wantLast) {
				t.Errorf("last slot starts at %v, want %v", last.Start, tt.wantLast)
			}
			for _, gone := range tt.wantGone {
				for _, s := range got {
					if s.Start.Equal(gone) {
						t.Errorf("slot at %v is busy but returned as free", gone)
					}
				}
			}
		})
	}
}

// On 2026-03-29 clocks in Prague jump from 02:00 to 03:00. The club still
// opens at 08:00 local time, which is 06:00 UTC instead of 07:00 UTC.
func TestFreeSlotsDSTDay(t *testing.T) {
	loc := prague(t)
	s := Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour}

	for _, tc := range []struct {
		date        time.Time
		wantOpenUTC int
	}{
		{time.Date(2026, 3, 28, 0, 0, 0, 0, time.UTC), 7}, // winter time, UTC+1
		{time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC), 6}, // summer time from 02:00, UTC+2
	} {
		got, err := FreeSlots(s, tc.date, nil)
		if err != nil {
			t.Fatalf("FreeSlots: %v", err)
		}
		if len(got) != 15 {
			t.Fatalf("%s: got %d slots, want 15", tc.date.Format(time.DateOnly), len(got))
		}
		first := got[0].Start
		if h, m, _ := first.Clock(); h != 8 || m != 0 {
			t.Errorf("%s: first slot at %02d:%02d local, want 08:00", tc.date.Format(time.DateOnly), h, m)
		}
		if h := first.UTC().Hour(); h != tc.wantOpenUTC {
			t.Errorf("%s: first slot at %02d:00 UTC, want %02d:00", tc.date.Format(time.DateOnly), h, tc.wantOpenUTC)
		}
	}
}

func TestFreeSlotsInvalidSchedule(t *testing.T) {
	loc := tbilisi(t)
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		schedule Schedule
	}{
		{"no time zone", Schedule{Open: 8 * time.Hour, Close: 23 * time.Hour}},
		{"hours not a whole number of slots", Schedule{Location: loc, Open: 8 * time.Hour, Close: 22*time.Hour + 30*time.Minute}},
		{"close before open", Schedule{Location: loc, Open: 23 * time.Hour, Close: 8 * time.Hour}},
		{"close equals open", Schedule{Location: loc, Open: 8 * time.Hour, Close: 8 * time.Hour}},
		{"open not on a whole minute", Schedule{Location: loc, Open: 8*time.Hour + 30*time.Second, Close: 9*time.Hour + 30*time.Second}},
		{"close after midnight", Schedule{Location: loc, Open: 8 * time.Hour, Close: 25 * time.Hour}},
	}
	for _, tt := range tests {
		if _, err := FreeSlots(tt.schedule, day, nil); err == nil {
			t.Errorf("%s: want an error, got nil", tt.name)
		}
	}
}

// On 2026-03-29 in Prague 02:00–03:00 does not exist: Go moves both 02:30 and
// 03:30 to 03:30 summer time, so this schedule has no time at all that day.
func TestFreeSlotsNonexistentHours(t *testing.T) {
	s := Schedule{Location: prague(t), Open: 2*time.Hour + 30*time.Minute, Close: 3*time.Hour + 30*time.Minute}
	got, err := FreeSlots(s, time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC), nil)
	if err == nil {
		t.Fatalf("want an error for opening hours that do not exist that day, got slots %v", got)
	}
	if _, err := FreeSlots(s, time.Date(2026, 3, 28, 0, 0, 0, 0, time.UTC), nil); err != nil {
		t.Errorf("the same hours on a normal day: %v", err)
	}

	// Only the closing time is skipped: 02:30 becomes 03:30 CEST, still two real
	// hours after 00:30 CET, so the span check alone let a slot run to 03:30.
	s = Schedule{Location: prague(t), Open: 30 * time.Minute, Close: 2*time.Hour + 30*time.Minute}
	if got, err := FreeSlots(s, time.Date(2026, 3, 29, 0, 0, 0, 0, time.UTC), nil); err == nil {
		t.Errorf("want an error when the closing time does not exist that day, got slots %v", got)
	}
}
