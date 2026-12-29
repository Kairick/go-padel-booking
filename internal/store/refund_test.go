package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

// refundState reads the two marks of a booking.
func refundState(t *testing.T, id int64) (needed, done *time.Time) {
	t.Helper()
	err := testStore.pool.QueryRow(context.Background(),
		`SELECT refund_needed_at, refunded_at FROM bookings WHERE id = $1`, id).Scan(&needed, &done)
	if err != nil {
		t.Fatal(err)
	}
	return needed, done
}

func TestRefundsNeeded(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Refund", "Asia/Tbilisi", "06:00", "22:00")
	court := insertCourt(t, club, "Court 1")
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	// Other tests leave refunds behind; without them the lists below are exact.
	if _, err := testStore.pool.Exec(ctx, `UPDATE bookings SET refunded_at = now() WHERE refund_needed_at IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	pay := func(id int64, now time.Time, want error) {
		t.Helper()
		if err := testStore.ConfirmBooking(ctx, id, "cs_1", now); !errors.Is(err, want) {
			t.Errorf("pay booking %d: got %v, want %v", id, err, want)
		}
	}
	check := func(limit int, want ...int64) {
		t.Helper()
		pages, err := testStore.RefundsNeeded(ctx, limit)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, p := range pages {
			got = append(got, p.BookingID)
			if p.PageID != "cs_1" {
				t.Errorf("booking %d: page %q", p.BookingID, p.PageID)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}

	taken := lateBooking(t, anna, club, 8, 9, court)
	other := hold(t, boris, club, 8, 9, at(7, 16), court)
	cancelled := lateBooking(t, anna, club, 10, 11, court)
	if err := setStatus(cancelled, StatusCancelled); err != nil {
		t.Fatal(err)
	}
	givenBack := lateBooking(t, anna, club, 12, 13, court)
	lateBooking(t, anna, club, 14, 15, court) // nobody has paid
	pay(taken, at(7, 20), ErrLost)
	pay(cancelled, at(7, 20), ErrLost)
	pay(givenBack, at(7, 20), nil)
	// The same event at the same moment has confirmed the booking: there is no debt.
	if err := testStore.markRefundNeeded(ctx, givenBack, at(7, 20)); err != nil {
		t.Fatal(err)
	}
	check(10, taken, cancelled)
	if pages, err := testStore.RefundsNeeded(ctx, 1); err != nil || len(pages) != 1 {
		t.Errorf("limit 1: got %v, %v", pages, err)
	}

	// Boris cancels and the court is free, but the decision to refund is final.
	if _, err := testStore.CancelBooking(ctx, boris, other, at(7, 21)); err != nil {
		t.Fatal(err)
	}
	pay(taken, at(7, 22), ErrLost)
	updatedAt(t, taken, StatusExpired)
	if needed, _ := refundState(t, taken); needed == nil || !needed.Equal(at(7, 20)) {
		t.Errorf("the mark is %v, want the first one, 7:20", needed)
	}

	if err := testStore.MarkRefunded(ctx, taken, at(7, 23)); err != nil {
		t.Fatal(err)
	}
	pay(taken, at(7, 24), ErrLost) // the same event once more: not a new debt
	check(10, cancelled)
	if _, done := refundState(t, taken); done == nil || !done.Equal(at(7, 23)) {
		t.Errorf("refunded at %v, want 7:23", done)
	}
	// The pages are paid, the worker has nothing to close.
	pages, err := testStore.PagesToClose(ctx, at(7, 0), 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		if p.BookingID == taken || p.BookingID == cancelled {
			t.Errorf("the worker is asked to close the paid page of booking %d", p.BookingID)
		}
	}
}
