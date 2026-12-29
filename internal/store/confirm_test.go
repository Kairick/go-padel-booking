package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"
)

func TestConfirmBooking(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Confirm", "Asia/Tbilisi", "08:00", "22:00")
	court, user := insertCourt(t, club, "Court 1"), insertUser(t, "Anna")
	hour := 8
	book := func(status string) int64 { // held until 7:15, with the page cs_1
		t.Helper()
		id := hold(t, user, club, hour, hour+1, at(7, 0), court)
		hour++
		if err := testStore.SavePaymentPage(ctx, id, PaymentPage{ID: "cs_1", URL: "https://pay"}); err != nil {
			t.Fatal(err)
		}
		if err := setStatus(id, status); err != nil {
			t.Fatal(err)
		}
		return id
	}
	held, overdue, expired, cancelled := book(StatusHeld), book(StatusHeld), book(StatusExpired), book(StatusCancelled)
	check := func(name string, id int64, page string, now time.Time, want error, wantStatus string) time.Time {
		t.Helper()
		if err := testStore.ConfirmBooking(ctx, id, page, now); !errors.Is(err, want) {
			t.Errorf("%s: got %v, want %v", name, err, want)
		}
		return updatedAt(t, id, wantStatus)
	}
	check("another page", held, "cs_2", at(7, 10), ErrNotFound, StatusHeld)
	first := check("paid", held, "cs_1", at(7, 10), nil, StatusConfirmed)
	updatedAt(t, overdue, StatusHeld) // the neighbour is not touched
	if again := check("the same event again", held, "cs_1", at(7, 11), nil, StatusConfirmed); !again.Equal(first) {
		t.Error("the same event again has changed the booking")
	}
	check("overdue, but still held", overdue, "cs_1", at(7, 16), nil, StatusConfirmed)
	check("expired, the court is free", expired, "cs_1", at(7, 16), nil, StatusConfirmed)
	check("cancelled", cancelled, "cs_1", at(7, 10), ErrLost, StatusCancelled)
	if err := testStore.ConfirmBooking(ctx, 1<<40, "cs_1", at(7, 10)); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such booking: got %v, want ErrNotFound", err)
	}

	// Cancelled after the payment: the paid page is not in the worker's list.
	if err := setStatus(held, StatusCancelled); err != nil {
		t.Fatal(err)
	}
	pages, err := testStore.PagesToClose(ctx, at(7, 0), 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		if p.BookingID == held {
			t.Error("the worker is asked to close a paid page")
		}
	}
}

// lateBooking makes an expired booking with the page cs_1.
func lateBooking(t *testing.T, user, club int64, from, to int, courts ...int64) int64 {
	t.Helper()
	id := hold(t, user, club, from, to, at(7, 0), courts...)
	if err := testStore.SavePaymentPage(context.Background(), id, PaymentPage{ID: "cs_1", URL: "https://pay"}); err != nil {
		t.Fatal(err)
	}
	if err := setStatus(id, StatusExpired); err != nil {
		t.Fatal(err)
	}
	return id
}

// Anna's payment comes at 7:20, five minutes after her hold.
func TestConfirmExpired(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Late", "Asia/Tbilisi", "06:00", "22:00")
	one, two := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	tests := []struct {
		name     string
		from     int       // Anna has both courts for two hours
		borisAt  time.Time // zero: Boris does not book; he takes court 2 for the second hour
		now      time.Time
		want     error
		anna     string
		borisHas string
	}{
		{"one court is held by Boris", 8, at(7, 16), at(7, 20), ErrLost, StatusExpired, StatusHeld},
		{"the hold of Boris is overdue", 10, at(7, 5), at(7, 20), nil, StatusConfirmed, StatusExpired},
		{"starts in a second", 12, time.Time{}, at(12, 0).Add(-time.Second), nil, StatusConfirmed, ""},
		{"starts now", 14, time.Time{}, at(14, 0), ErrLost, StatusExpired, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id := lateBooking(t, anna, club, tt.from, tt.from+2, one, two)
			var other int64
			if !tt.borisAt.IsZero() {
				other = hold(t, boris, club, tt.from+1, tt.from+2, tt.borisAt, two)
			}
			if err := testStore.ConfirmBooking(ctx, id, "cs_1", tt.now); !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
			updatedAt(t, id, tt.anna) // on both courts
			if other != 0 {
				updatedAt(t, other, tt.borisHas)
			}
		})
	}
	// Given back, and the worker has nothing to close.
	var closed bool
	err := testStore.pool.QueryRow(ctx, `SELECT bool_and(payment_page_closed_at IS NOT NULL) FROM bookings
		WHERE club_id = $1 AND user_id = $2 AND status = 'confirmed'`, club, anna).Scan(&closed)
	if err != nil || !closed {
		t.Errorf("the page of a confirmed booking is not marked: %v", err)
	}
}

// The late payment, sent twice, and new bookings of the same courts come together:
// one of them gets the courts, nobody deadlocks, and both events get the same answer.
func TestParallelLatePayment(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Late race", "Asia/Tbilisi", "06:00", "22:00")
	one, two := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	for round := range 14 {
		from := 8 + round
		id := lateBooking(t, anna, club, from, from+1, two, one)
		var paid [2]error
		var booked [6]error
		var wg sync.WaitGroup
		for i := range booked {
			wg.Go(func() {
				_, booked[i] = testStore.CreateBooking(ctx,
					NewBooking{boris, uuid.New(), club, []int64{two, one}, at(from, 0), at(from+1, 0)}, at(7, 20))
			})
			if i < len(paid) {
				wg.Go(func() { paid[i] = testStore.ConfirmBooking(ctx, id, "cs_1", at(7, 20)) })
			}
		}
		wg.Wait()
		// The court or the money, never both and never neither.
		if needed, _ := refundState(t, id); (needed == nil) != (paid[0] == nil) {
			t.Errorf("round %d: paid %v, refund needed at %v", round, paid[0], needed)
		}
		winners := 0
		for _, err := range booked {
			if err == nil {
				winners++
			} else if !errors.Is(err, ErrTimeTaken) {
				t.Errorf("round %d: book: %v", round, err)
			}
		}
		if paid[0] == nil {
			winners++
		}
		for _, err := range paid {
			if err != nil && !errors.Is(err, ErrLost) || (err == nil) != (paid[0] == nil) {
				t.Errorf("round %d: payments: %v", round, paid)
			}
		}
		if winners != 1 {
			t.Errorf("round %d: %d got the courts, want 1", round, winners)
		}
	}
}

// The customer cancels the expired booking while its late payment is being handled: the
// payment has read "expired", but must not confirm what is cancelled by then.
func TestCancelDuringLatePayment(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	club := insertClub(t, "Late cancel", "Asia/Tbilisi", "08:00", "22:00")
	court, user := insertCourt(t, club, "Court 1"), insertUser(t, "Anna")
	id := lateBooking(t, user, club, 10, 11, court)
	tx, err := testStore.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `UPDATE bookings SET status = 'cancelled' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	var paid error
	var wg sync.WaitGroup
	wg.Go(func() { paid = testStore.ConfirmBooking(ctx, id, "cs_1", at(7, 20)) })
	waitBlockedBy(ctx, t, tx)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if !errors.Is(paid, ErrLost) {
		t.Errorf("got %v, want ErrLost", paid)
	}
	updatedAt(t, id, StatusCancelled)
}
