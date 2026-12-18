package availability

import (
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestFreeCourts(t *testing.T) {
	loc := tbilisi(t)
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 18, h, m, 0, 0, loc) }
	hourly := Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour}

	// Court 3 is listed before court 1 on purpose: the order of courts is kept.
	// 09:00 both busy, 10:00 only court 1 busy (court 3's booking ends at 10:00).
	courts := []CourtBusy{
		{CourtID: 3, Busy: []Interval{{Start: at(9, 0), End: at(10, 0)}}},
		{CourtID: 1, Busy: []Interval{{Start: at(9, 30), End: at(11, 0)}}},
	}
	got, err := FreeCourts(hourly, day, courts)
	if err != nil {
		t.Fatalf("FreeCourts: %v", err)
	}
	if len(got) != 14 { // 15 grid slots, 09:00 left out
		t.Fatalf("got %d slots, want 14: %v", len(got), got)
	}
	want := []struct {
		start time.Time
		ids   []int64
	}{{at(8, 0), []int64{3, 1}}, {at(10, 0), []int64{3}}, {at(11, 0), []int64{3, 1}}, {at(22, 0), []int64{3, 1}}}
	for _, sc := range got {
		if sc.Slot.Start.Equal(at(9, 0)) {
			t.Fatalf("09:00 is busy on every court but listed: %v", sc)
		}
	}
	for _, w := range want {
		i := slices.IndexFunc(got, func(sc SlotCourts) bool { return sc.Slot.Start.Equal(w.start) })
		if i < 0 || !slices.Equal(got[i].CourtIDs, w.ids) {
			t.Errorf("%s: got %v, want courts %v", w.start.Format("15:04"), got, w.ids)
		}
	}

	t.Run("no courts", func(t *testing.T) {
		got, err := FreeCourts(hourly, day, nil)
		if err != nil || got == nil || len(got) != 0 {
			t.Fatalf("got %v, %v; want an empty non-nil list, no error", got, err)
		}
	})
	t.Run("invalid schedule", func(t *testing.T) {
		bad := Schedule{Location: loc, Open: 8 * time.Hour, Close: 22*time.Hour + 30*time.Minute}
		if _, err := FreeCourts(bad, day, courts); err == nil {
			t.Fatal("want an error for 08:00–22:30")
		}
	})
}

// TestFreeCourtsProperties checks FreeCourts against FreeSlots run for each
// court on its own: a court is listed at a slot if and only if that slot is
// free for it. Prague, so clock-change days are included.
func TestFreeCourtsProperties(t *testing.T) {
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

		courts := make([]CourtBusy, rapid.IntRange(0, 4).Draw(t, "courtCount"))
		for i := range courts {
			courts[i].CourtID = int64(i + 1)
			for range rapid.IntRange(0, 4).Draw(t, "busyCount") {
				start := midnight.Add(time.Duration(rapid.IntRange(-120, 24*60).Draw(t, "busyStartMin")) * time.Minute)
				length := time.Duration(rapid.IntRange(1, 240).Draw(t, "busyLenMin")) * time.Minute
				courts[i].Busy = append(courts[i].Busy, Interval{Start: start, End: start.Add(length)})
			}
		}

		got, err := FreeCourts(s, date, courts)
		grid, gridErr := FreeSlots(s, date, nil)
		if (err == nil) != (gridErr == nil) {
			t.Fatalf("FreeCourts error %v, FreeSlots error %v", err, gridErr)
		}
		if err != nil {
			t.Skip("hours rejected on this date:", err)
		}

		for i, sc := range got {
			if len(sc.CourtIDs) == 0 {
				t.Fatalf("slot %v listed with no courts", sc.Slot)
			}
			if i > 0 && !got[i-1].Slot.Start.Before(sc.Slot.Start) {
				t.Fatalf("slots %v and %v out of order", got[i-1].Slot, sc.Slot)
			}
		}
		// Every grid slot, every court: listed if and only if free on its own.
		for _, slot := range grid {
			idx := slices.IndexFunc(got, func(sc SlotCourts) bool { return sameSlot(sc.Slot, slot) })
			for _, c := range courts {
				free, err := FreeSlots(s, date, c.Busy)
				if err != nil {
					t.Fatalf("FreeSlots for court %d: %v", c.CourtID, err)
				}
				wantFree := slices.ContainsFunc(free, func(f Interval) bool { return sameSlot(f, slot) })
				listed := idx >= 0 && slices.Contains(got[idx].CourtIDs, c.CourtID)
				if wantFree != listed {
					t.Fatalf("court %d at %v: free on its own %v, listed %v", c.CourtID, slot, wantFree, listed)
				}
			}
		}
		// Nothing else is listed: every returned slot is a grid slot.
		for _, sc := range got {
			if !slices.ContainsFunc(grid, func(g Interval) bool { return sameSlot(g, sc.Slot) }) {
				t.Fatalf("slot %v is not on the grid", sc.Slot)
			}
		}
	})
}

// sameSlot compares two intervals as moments. Not ==: for time.Time it also
// compares the time zone pointer, so the same moment can be "not equal".
func sameSlot(a, b Interval) bool {
	return a.Start.Equal(b.Start) && a.End.Equal(b.End)
}
