package store

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"
)

// updatedAt also checks that all courts have the same status as the booking.
func updatedAt(t *testing.T, id int64, status string) time.Time {
	t.Helper()
	var got string
	var same bool
	var at time.Time
	err := testStore.pool.QueryRow(context.Background(),
		`SELECT b.status, bool_and(bc.status = b.status), b.updated_at
		 FROM bookings b JOIN booking_courts bc ON bc.booking_id = b.id WHERE b.id = $1 GROUP BY b.id`, id,
	).Scan(&got, &same, &at)
	if err != nil {
		t.Fatal(err)
	}
	if got != status || !same {
		t.Errorf("booking %d is %s (its courts too: %t), want %s", id, got, same, status)
	}
	return at
}

func TestCancelBooking(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Cancel", "Asia/Tbilisi", "08:00", "22:00")
	court, second := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	key := uuid.New()
	made, err := testStore.CreateBooking(ctx, NewBooking{anna, key, club, []int64{court, second}, at(12, 0), at(14, 0)}, at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	id := made.ID
	if err := setStatus(id, StatusConfirmed); err != nil {
		t.Fatal(err)
	}
	created := updatedAt(t, id, StatusConfirmed)

	for _, tt := range []struct {
		name       string
		user, id   int64
		startsFrom time.Time
		want       error
	}{
		{"somebody else's", boris, id, at(10, 0), ErrNotFound},
		{"no such booking", anna, -1, at(10, 0), ErrNotFound},
		{"no such user", -1, id, at(10, 0), ErrUnknownUser},
		{"a second too late", anna, id, at(12, 0).Add(time.Second), ErrTooLate},
	} {
		if _, err := testStore.CancelBooking(ctx, tt.user, tt.id, tt.startsFrom); !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, err, tt.want)
		}
		if !updatedAt(t, id, StatusConfirmed).Equal(created) {
			t.Errorf("%s: the booking was changed", tt.name)
		}
	}

	// Exactly on the limit it is still allowed.
	b, err := testStore.CancelBooking(ctx, anna, id, at(12, 0))
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != id || b.Status != StatusCancelled || b.ClubName != "Cancel" ||
		!slices.Equal(b.Courts, []Court{{court, club, "Court 1"}, {second, club, "Court 2"}}) ||
		b.Location.String() != "Asia/Tbilisi" || !b.Start.Equal(at(12, 0)) || !b.End.Equal(at(14, 0)) {
		t.Errorf("got %+v", b)
	}
	cancelled := updatedAt(t, id, StatusCancelled)
	if !cancelled.After(created) {
		t.Errorf("updated_at %v is not after %v", cancelled, created)
	}

	// A repeat, also a late one, changes nothing.
	for _, startsFrom := range []time.Time{at(11, 0), at(20, 0)} {
		b, err := testStore.CancelBooking(ctx, anna, id, startsFrom)
		if err != nil || b.Status != StatusCancelled || !updatedAt(t, id, StatusCancelled).Equal(cancelled) {
			t.Errorf("repeat: got %+v, %v, want it unchanged", b, err)
		}
	}
	// The key of the cancelled booking still finds it, with its status.
	if made, err := testStore.BookingByKey(ctx, anna, key, at(9, 0)); err != nil || made.ID != id || made.Status != StatusCancelled {
		t.Errorf("by key: got %+v, %v", made, err)
	}
	// The time is free for others, on both courts.
	if _, err := testStore.CreateBooking(ctx, NewBooking{boris, uuid.New(), club, []int64{court, second}, at(13, 0), at(15, 0)}, at(9, 0)); err != nil {
		t.Errorf("book the freed time: %v", err)
	}
}

// Anna cancels many times at once while others want her time: every cancel
// succeeds, at most one of the others gets the court, nobody sees a deadlock.
func TestParallelCancelAndBook(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Swap", "Asia/Tbilisi", "08:00", "22:00")
	court := insertCourt(t, club, "Court 1")
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	for round := range 10 {
		start, end := at(10+round, 0), at(11+round, 0)
		made, err := testStore.CreateBooking(ctx, NewBooking{anna, uuid.New(), club, []int64{court}, start, end}, at(9, 0))
		if err != nil {
			t.Fatal(err)
		}
		id := made.ID
		var cancels, books [10]error
		var wg sync.WaitGroup
		for i := range 10 {
			wg.Go(func() { _, cancels[i] = testStore.CancelBooking(ctx, anna, id, start) })
			wg.Go(func() {
				_, books[i] = testStore.CreateBooking(ctx, NewBooking{boris, uuid.New(), club, []int64{court}, start, end}, at(9, 0))
			})
		}
		wg.Wait()
		booked := 0
		for i := range 10 {
			if cancels[i] != nil {
				t.Errorf("round %d: cancel: %v", round, cancels[i])
			}
			if books[i] == nil {
				booked++
			} else if !errors.Is(books[i], ErrTimeTaken) {
				t.Errorf("round %d: book: %v", round, books[i])
			}
		}
		if booked > 1 {
			t.Errorf("round %d: %d bookings of one time", round, booked)
		}
		updatedAt(t, id, StatusCancelled)
	}
}
