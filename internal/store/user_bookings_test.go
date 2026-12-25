package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"
)

func TestListUserBookings(t *testing.T) {
	ctx := context.Background()
	batumi := insertClub(t, "Batumi Padel", "Asia/Tbilisi", "08:00", "22:00")
	praha := insertClub(t, "Praha Padel", "Europe/Prague", "08:00", "22:00")
	c1, c2 := insertCourt(t, batumi, "Court 1"), insertCourt(t, praha, "Court 2")
	c0 := insertCourt(t, batumi, "Court 0") // by name before Court 1, by id after it
	anna, boris, vera := insertUser(t, "Anna"), insertUser(t, "Boris"), insertUser(t, "Vera")
	book := func(user, club int64, from, to int, courts ...int64) int64 {
		t.Helper()
		made, err := testStore.CreateBooking(ctx, NewBooking{user, uuid.New(), club, courts, at(from, 0), at(to, 0)}, at(11, 50))
		if err != nil {
			t.Fatal(err)
		}
		return made.ID
	}
	// Now is 12:00. Booked out of time order.
	late := book(anna, batumi, 18, 20, c0, c1) // one booking, not two
	next := book(anna, praha, 13, 14, c2)
	running := book(anna, batumi, 11, 13, c1)
	if err := setStatus(running, StatusConfirmed); err != nil {
		t.Fatal(err)
	}
	// Held from 11:45 to exactly now: overdue.
	overdue := NewBooking{anna, uuid.New(), batumi, []int64{c1}, at(20, 0), at(21, 0)}
	if _, err := testStore.CreateBooking(ctx, overdue, at(11, 45)); err != nil {
		t.Fatal(err)
	}
	book(anna, batumi, 10, 11, c1) // over
	book(anna, praha, 11, 12, c2)  // ends exactly now: over
	book(boris, batumi, 15, 16, c1)
	if err := setStatus(book(anna, batumi, 16, 17, c1), "cancelled"); err != nil {
		t.Fatal(err)
	}

	got, err := testStore.ListUserBookings(ctx, anna, at(12, 0))
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		id, club         int64
		status           string
		clubName, zone   string
		courts           []Court
		startsAt, endsAt time.Time
	}{
		{running, batumi, StatusConfirmed, "Batumi Padel", "Asia/Tbilisi", []Court{{c1, batumi, "Court 1"}}, at(11, 0), at(13, 0)},
		{next, praha, StatusHeld, "Praha Padel", "Europe/Prague", []Court{{c2, praha, "Court 2"}}, at(13, 0), at(14, 0)},
		{late, batumi, StatusHeld, "Batumi Padel", "Asia/Tbilisi", []Court{{c1, batumi, "Court 1"}, {c0, batumi, "Court 0"}}, at(18, 0), at(20, 0)},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d bookings %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.ID != w.id || g.Status != w.status || g.ClubID != w.club || g.ClubName != w.clubName ||
			g.Location.String() != w.zone || !slices.Equal(g.Courts, w.courts) ||
			!g.Start.Equal(w.startsAt) || !g.End.Equal(w.endsAt) {
			t.Errorf("booking %d: got %+v, want %+v", i, g, w)
		}
	}

	if u := got[1].HeldUntil; u == nil || !u.Equal(at(12, 5)) {
		t.Errorf("held until %v, want 12:05", u)
	}
	if got, err := testStore.ListUserBookings(ctx, vera, at(12, 0)); err != nil || got == nil || len(got) != 0 {
		t.Errorf("no bookings: got %v, %v, want an empty non-nil list", got, err)
	}
	if _, err := testStore.ListUserBookings(ctx, -1, at(12, 0)); !errors.Is(err, ErrUnknownUser) {
		t.Errorf("no such user: got %v, want ErrUnknownUser", err)
	}
}
