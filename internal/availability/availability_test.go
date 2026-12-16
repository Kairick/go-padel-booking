package availability

import (
	"testing"
	"time"
)

func prague(t testing.TB) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Prague")
	if err != nil {
		t.Fatalf("load time zone: %v", err)
	}
	return loc
}

func TestFreeSlots(t *testing.T) {
	loc := prague(t)
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 16, h, m, 0, 0, loc) }
	hourly := Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour, SlotLength: time.Hour}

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
			name:      "90 min fits exactly",
			schedule:  Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour, SlotLength: 90 * time.Minute},
			wantCount: 10, wantFirst: at(8, 0), wantLast: at(21, 30),
		},
		{
			name:      "last 90 min slot does not fit before closing",
			schedule:  Schedule{Location: loc, Open: 8 * time.Hour, Close: 22 * time.Hour, SlotLength: 90 * time.Minute},
			wantCount: 9, wantFirst: at(8, 0), wantLast: at(20, 0),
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
	s := Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour, SlotLength: time.Hour}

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
			t.Errorf("%s: got %d slots, want 15", tc.date.Format(time.DateOnly), len(got))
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
	loc := prague(t)
	day := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		schedule Schedule
	}{
		{"no time zone", Schedule{Open: 8 * time.Hour, Close: 23 * time.Hour, SlotLength: time.Hour}},
		{"zero slot length", Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour}},
		{"close before open", Schedule{Location: loc, Open: 23 * time.Hour, Close: 8 * time.Hour, SlotLength: time.Hour}},
		{"close equals open", Schedule{Location: loc, Open: 8 * time.Hour, Close: 8 * time.Hour, SlotLength: time.Hour}},
		{"close after midnight", Schedule{Location: loc, Open: 8 * time.Hour, Close: 25 * time.Hour, SlotLength: time.Hour}},
	}
	for _, tt := range tests {
		if _, err := FreeSlots(tt.schedule, day, nil); err == nil {
			t.Errorf("%s: want an error, got nil", tt.name)
		}
	}
}
