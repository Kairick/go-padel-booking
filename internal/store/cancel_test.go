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

// A paid booking is cancelled with a debt, everything else without one.
func TestCancelRefund(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Money back", "Asia/Tbilisi", "06:00", "22:00")
	court, user := insertCourt(t, club, "Court 1"), insertUser(t, "Anna")
	cancel := func(name string, id int64, want string) {
		t.Helper()
		b, err := testStore.CancelBooking(ctx, user, id, at(7, 0))
		if err != nil || b.Status != StatusCancelled || b.Refund != want {
			t.Errorf("%s: got %+v, %v, want refund %q", name, b, err, want)
		}
		if needed, _ := refundState(t, id); (needed != nil) != (want != "") {
			t.Fatalf("%s: refund needed at %v", name, needed)
		}
	}
	book := func(from int, page bool) int64 {
		t.Helper()
		id := hold(t, user, club, from, from+1, at(7, 0), court)
		if page {
			if err := testStore.SavePaymentPage(ctx, id, PaymentPage{ID: "cs_1", URL: "https://pay"}); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	paid := book(8, true)
	if err := testStore.ConfirmBooking(ctx, paid, "cs_1", at(7, 10)); err != nil {
		t.Fatal(err)
	}
	// Too late to cancel: no debt either.
	if _, err := testStore.CancelBooking(ctx, user, paid, at(9, 0)); !errors.Is(err, ErrTooLate) {
		t.Errorf("too late: got %v", err)
	}
	if needed, _ := refundState(t, paid); needed != nil {
		t.Error("too late: refund needed")
	}
	cancel("paid", paid, RefundPending)
	first, _ := refundState(t, paid)
	cancel("paid, a repeat", paid, RefundPending)
	if again, _ := refundState(t, paid); !again.Equal(*first) {
		t.Errorf("a repeat has moved the mark from %v to %v", first, again)
	}
	if err := testStore.MarkRefunded(ctx, paid, at(7, 20)); err != nil {
		t.Fatal(err)
	}
	cancel("refunded, a repeat", paid, RefundDone)

	cancel("a hold with a page, not paid", book(9, true), "")
	noPage := book(10, false) // as before payments existed
	if err := setStatus(noPage, StatusConfirmed); err != nil {
		t.Fatal(err)
	}
	cancel("confirmed without a payment", noPage, "")

	lost := lateBooking(t, user, club, 11, 12, court)
	if err := testStore.ConfirmBooking(ctx, lost, "cs_1", at(11, 0)); !errors.Is(err, ErrLost) {
		t.Fatal(err)
	}
	cancel("expired, paid too late", lost, RefundPending)
}

// The customer cancels at the very moment when the payment comes. Whichever is first,
// the booking is cancelled and the money is returned.
func TestParallelCancelAndPay(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Cancel race", "Asia/Tbilisi", "06:00", "22:00")
	court, user := insertCourt(t, club, "Court 1"), insertUser(t, "Anna")
	for round := range 14 {
		id := hold(t, user, club, 8+round, 9+round, at(7, 0), court)
		if err := testStore.SavePaymentPage(ctx, id, PaymentPage{ID: "cs_1", URL: "https://pay"}); err != nil {
			t.Fatal(err)
		}
		var cancelled, paid error
		var wg sync.WaitGroup
		wg.Go(func() { _, cancelled = testStore.CancelBooking(ctx, user, id, at(7, 0)) })
		wg.Go(func() { paid = testStore.ConfirmBooking(ctx, id, "cs_1", at(7, 5)) })
		wg.Wait()
		if cancelled != nil || paid != nil && !errors.Is(paid, ErrLost) {
			t.Errorf("round %d: cancel %v, pay %v", round, cancelled, paid)
		}
		updatedAt(t, id, StatusCancelled)
		if needed, _ := refundState(t, id); needed == nil {
			t.Errorf("round %d: paid (%v) and cancelled, but no debt", round, paid)
		}
	}
}

// The payment is being written when the customer cancels. The cancel must wait and see
// "confirmed", not decide by the old "held": then the money would not be returned.
func TestCancelWaitsForPayment(t *testing.T) {
	ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
	defer stop()
	club := insertClub(t, "Cancel waits", "Asia/Tbilisi", "06:00", "22:00")
	user := insertUser(t, "Anna")
	id := hold(t, user, club, 10, 11, at(9, 0), insertCourt(t, club, "Court 1"))
	if err := testStore.SavePaymentPage(ctx, id, PaymentPage{ID: "cs_1", URL: "https://pay"}); err != nil {
		t.Fatal(err)
	}
	tx, err := testStore.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE bookings SET status = 'confirmed' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}

	var b UserBooking
	var cancelErr error
	var wg sync.WaitGroup
	wg.Go(func() { b, cancelErr = testStore.CancelBooking(ctx, user, id, at(9, 0)) })
	waitBlockedBy(ctx, t, tx)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if cancelErr != nil || b.Status != StatusCancelled || b.Refund != RefundPending {
		t.Errorf("got %+v, %v, want it cancelled with a refund", b, cancelErr)
	}
}
