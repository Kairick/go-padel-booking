package store

import (
	"context"
	"errors"
	"testing"
	"time"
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
	check("expired", expired, "cs_1", at(7, 16), ErrLost, StatusExpired)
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
