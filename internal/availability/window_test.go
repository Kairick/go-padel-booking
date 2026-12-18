package availability

import (
	"errors"
	"testing"
	"time"

	"pgregory.net/rapid"
)

func TestCheckDate(t *testing.T) {
	loc := tbilisi(t) // UTC+4
	date := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }
	// 2026-12-17 21:30 UTC is already 2026-12-18 01:30 in Batumi: "today" is the 18th.
	now := time.Date(2026, 12, 17, 21, 30, 0, 0, time.UTC)

	tests := []struct {
		name string
		date time.Time
		want error
	}{
		{"yesterday in Batumi (today in UTC)", date(12, 17), ErrDateInPast},
		{"today in Batumi", date(12, 18), nil},
		{"today + 6, last day shown", date(12, 24), nil},
		{"today + 7", date(12, 25), ErrDateTooFarAway},
		{"long ago (historical zone offsets)", time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC), ErrDateInPast},
		{"far away", time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC), ErrDateTooFarAway},
		{"across the new year", time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), ErrDateTooFarAway},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := CheckDate(loc, tt.date, now); !errors.Is(err, tt.want) {
				t.Fatalf("CheckDate(%s) = %v, want %v", tt.date.Format("2006-01-02"), err, tt.want)
			}
		})
	}

	// Weeks that contain a clock change: days are counted on the calendar,
	// not as 24-hour periods. Spring: Prague, now = 2026-03-23 23:30, change on the 29th.
	pragueNow := time.Date(2026, 3, 23, 23, 30, 0, 0, prague(t))
	if err := CheckDate(prague(t), date(3, 29), pragueNow); err != nil {
		t.Errorf("Prague, clock change day is today + 6: %v", err)
	}
	if err := CheckDate(prague(t), date(3, 30), pragueNow); !errors.Is(err, ErrDateTooFarAway) {
		t.Errorf("Prague, today + 7: got %v, want ErrDateTooFarAway", err)
	}
	// Autumn: the night of 25 October has 25 hours, so six 24-hour steps from
	// 20 October midnight end at 23:00 on the 25th and would wrongly reject the 26th.
	autumnNow := time.Date(2026, 10, 20, 10, 0, 0, 0, prague(t))
	if err := CheckDate(prague(t), date(10, 26), autumnNow); err != nil {
		t.Errorf("Prague autumn, today + 6: %v", err)
	}
	if err := CheckDate(prague(t), date(10, 27), autumnNow); !errors.Is(err, ErrDateTooFarAway) {
		t.Errorf("Prague autumn, today + 7: got %v, want ErrDateTooFarAway", err)
	}
}

func TestNotStarted(t *testing.T) {
	loc := tbilisi(t)
	day := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	at := func(h, m int) time.Time { return time.Date(2026, 12, 18, h, m, 0, 0, loc) }
	s := Schedule{Location: loc, Open: 8 * time.Hour, Close: 23 * time.Hour}
	all, err := FreeCourts(s, day, []CourtBusy{{CourtID: 1}})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name      string
		now       time.Time
		wantCount int
		wantFirst time.Time
	}{
		{"before opening: all", at(7, 0), 15, at(8, 0)},
		{"12:30: the 12:00 slot is in progress, hidden", at(12, 30), 10, at(13, 0)},
		{"exactly 12:00: the 12:00 slot has started, hidden", at(12, 0), 10, at(13, 0)},
		{"11:59: the 12:00 slot not yet", at(11, 59), 11, at(12, 0)},
		{"same moment in UTC: 08:30 UTC = 12:30 Batumi", time.Date(2026, 12, 18, 8, 30, 0, 0, time.UTC), 10, at(13, 0)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := NotStarted(all, tt.now)
			if len(got) != tt.wantCount || !got[0].Slot.Start.Equal(tt.wantFirst) {
				t.Fatalf("got %d slots from %v, want %d from %v", len(got), got[0].Slot.Start, tt.wantCount, tt.wantFirst)
			}
		})
	}
	t.Run("after the last slot started: empty, not nil", func(t *testing.T) {
		if got := NotStarted(all, at(22, 30)); got == nil || len(got) != 0 {
			t.Fatalf("got %v, want an empty non-nil list", got)
		}
	})
}

// TestWindowProperties: for any moment and any club zone, a date k calendar
// days after the club's today is accepted if and only if 0 <= k <= DaysAhead;
// NotStarted keeps exactly the slots that start after now. The expected date
// is built with AddDate, not with the code's day counting.
func TestWindowProperties(t *testing.T) {
	zones := []*time.Location{tbilisi(t), prague(t), loadLocation(t, "America/New_York"), loadLocation(t, "Pacific/Kiritimati"), time.UTC}
	rapid.Check(t, func(t *rapid.T) {
		loc := zones[rapid.IntRange(0, len(zones)-1).Draw(t, "zone")]
		now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(rapid.Int64Range(0, 365*24*60).Draw(t, "minute")) * time.Minute)
		k := rapid.IntRange(-10, 15).Draw(t, "k")

		y, m, d := now.In(loc).Date()
		date := time.Date(y, m, d, 12, 0, 0, 0, time.UTC).AddDate(0, 0, k)
		err := CheckDate(loc, date, now)
		if accepted := err == nil; accepted != (k >= 0 && k <= DaysAhead) {
			t.Fatalf("now %v in %v, today+%d: CheckDate = %v", now, loc, k, err)
		}

		if k < 0 || k > DaysAhead {
			return
		}
		all, err := FreeCourts(Schedule{Location: loc, Open: 0, Close: 24 * time.Hour}, date, []CourtBusy{{CourtID: 1}})
		if err != nil {
			t.Skip("clock-change day:", err)
		}
		got := NotStarted(all, now)
		want := 0
		for _, sc := range all {
			if sc.Slot.Start.After(now) {
				want++
			}
		}
		if len(got) != want {
			t.Fatalf("NotStarted kept %d slots, %d start after %v", len(got), want, now)
		}
		for _, sc := range got {
			if !sc.Slot.Start.After(now) {
				t.Fatalf("slot %v has started at %v but is kept", sc.Slot, now)
			}
		}
	})
}
