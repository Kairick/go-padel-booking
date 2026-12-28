package store

import (
	"context"
	"testing"
	"uuid"

	"github.com/Kairick/go-padel-booking/internal/availability"
)

func TestListBusy(t *testing.T) {
	club := insertClub(t, "Busy", "Asia/Tbilisi", "08:00", "22:00")
	c1, c2 := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	insertCourt(t, club, "Court 3") // no bookings: not in the map
	other := insertClub(t, "Other", "Asia/Tbilisi", "08:00", "22:00")
	otherCourt := insertCourt(t, other, "Court 1")

	user := insertUser(t, "Anna")
	book := func(club, court int64, from, to int) int64 {
		t.Helper()
		made, err := testStore.CreateBooking(context.Background(), NewBooking{user, uuid.New(), club, []int64{court}, at(from, 0), at(to, 0)}, at(9, 0))
		if err != nil {
			t.Fatal(err)
		}
		return made.ID
	}
	// Asked for 10:00–20:00. Court 1 is booked out of time order.
	book(club, c1, 15, 17)
	book(club, c1, 12, 13)
	book(club, c1, 9, 10)  // ends when the interval starts: out
	book(club, c1, 20, 21) // starts when it ends: out
	book(club, c2, 8, 11)  // partly inside: in, with its full time
	book(club, c2, 19, 22)
	book(other, otherCourt, 12, 13)
	if err := setStatus(book(club, c2, 14, 15), "cancelled"); err != nil {
		t.Fatal(err)
	}

	got, err := testStore.ListBusy(context.Background(), club, availability.Interval{Start: at(10, 0), End: at(20, 0)}, at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	want := map[int64][][2]int{c1: {{12, 13}, {15, 17}}, c2: {{8, 11}, {19, 22}}}
	if len(got) != len(want) {
		t.Errorf("got %d courts %v, want %d", len(got), got, len(want))
	}
	for court, hours := range want {
		if len(got[court]) != len(hours) {
			t.Errorf("court %d: got %v, want %v", court, got[court], hours)
			continue
		}
		for i, h := range hours {
			if b := got[court][i]; !b.Start.Equal(at(h[0], 0)) || !b.End.Equal(at(h[1], 0)) {
				t.Errorf("court %d, booking %d: got %v, want %v", court, i, b, h)
			}
		}
	}
}
