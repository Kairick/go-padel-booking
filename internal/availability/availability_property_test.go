package availability

import (
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// TestFreeSlotsProperties checks invariants on random schedules, dates (Prague,
// DST days included) and busy intervals. rapid shrinks a failing case to a small one.
func TestFreeSlotsProperties(t *testing.T) {
	loc := prague(t)
	rapid.Check(t, func(t *rapid.T) {
		openMin := rapid.IntRange(0, 12*60).Draw(t, "openMin")
		hours := rapid.IntRange(1, (24*60-openMin)/60).Draw(t, "hours")
		s := Schedule{
			Location: loc,
			Open:     time.Duration(openMin) * time.Minute,
			Close:    time.Duration(openMin)*time.Minute + time.Duration(hours)*SlotLength,
		}
		date := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, rapid.IntRange(0, 364).Draw(t, "dayOfYear"))
		y, m, d := date.Date()
		midnight := time.Date(y, m, d, 0, 0, 0, 0, loc)

		n := rapid.IntRange(0, 6).Draw(t, "busyCount")
		busy := make([]Interval, 0, n)
		for range n {
			start := midnight.Add(time.Duration(rapid.IntRange(-120, 24*60).Draw(t, "busyStartMin")) * time.Minute)
			length := time.Duration(rapid.IntRange(1, 240).Draw(t, "busyLenMin")) * time.Minute
			busy = append(busy, Interval{Start: start, End: start.Add(length)})
		}

		free, err := FreeSlots(s, date, busy)
		if err != nil {
			t.Fatalf("FreeSlots: %v", err)
		}
		all, err := FreeSlots(s, date, nil)
		if err != nil {
			t.Fatalf("FreeSlots without busy: %v", err)
		}

		open := time.Date(y, m, d, 0, int(s.Open/time.Minute), 0, 0, loc)
		closing := time.Date(y, m, d, 0, int(s.Close/time.Minute), 0, 0, loc)
		for i, slot := range free {
			if slot.End.Sub(slot.Start) != SlotLength {
				t.Fatalf("slot %v is %v long, want %v", slot, slot.End.Sub(slot.Start), SlotLength)
			}
			if slot.Start.Before(open) || slot.End.After(closing) {
				t.Fatalf("slot %v is outside opening hours %v–%v", slot, open, closing)
			}
			for _, b := range busy {
				if slot.Overlaps(b) {
					t.Fatalf("free slot %v overlaps busy %v", slot, b)
				}
			}
			if i > 0 && free[i-1].End.After(slot.Start) {
				t.Fatalf("slots %v and %v overlap or are out of order", free[i-1], slot)
			}
		}
		// No time is lost: without busy intervals the slots cover the whole
		// opening hours, back to back.
		if len(all) == 0 || !all[0].Start.Equal(open) || !all[len(all)-1].End.Equal(closing) {
			t.Fatalf("slots %v do not cover %v–%v", all, open, closing)
		}
		for i := 1; i < len(all); i++ {
			if !all[i].Start.Equal(all[i-1].End) {
				t.Fatalf("gap between %v and %v", all[i-1], all[i])
			}
		}
		// Nothing free is lost: every grid slot that touches no busy interval is returned.
		for _, slot := range all {
			if !overlapsAny(slot, busy) && !slices.ContainsFunc(free, func(f Interval) bool {
				return f.Start.Equal(slot.Start) && f.End.Equal(slot.End)
			}) {
				t.Fatalf("grid slot %v touches no busy interval but is missing", slot)
			}
		}
	})
}
