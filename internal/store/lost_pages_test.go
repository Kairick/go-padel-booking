package store

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

func TestPagesToClose(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Lost", "Asia/Tbilisi", "08:00", "22:00")
	court, user := insertCourt(t, club, "Court 1"), insertUser(t, "Anna")
	// Other tests leave pages behind; without them the lists below are exact.
	if _, err := testStore.pool.Exec(ctx, `UPDATE bookings SET payment_page_closed_at = now() WHERE payment_page_id IS NOT NULL`); err != nil {
		t.Fatal(err)
	}
	hour := 8
	// book makes a booking held until 15 minutes after from, with a page.
	book := func(status string, from time.Time) int64 {
		t.Helper()
		id := hold(t, user, club, hour, hour+1, from, court)
		hour++
		if err := testStore.SavePaymentPage(ctx, id, PaymentPage{ID: fmt.Sprint("cs_", id), URL: "https://pay"}); err != nil {
			t.Fatal(err)
		}
		if err := setStatus(id, status); err != nil {
			t.Fatal(err)
		}
		return id
	}
	since := at(7, 0)
	cancelled := book(StatusCancelled, at(6, 50))
	expired := book(StatusExpired, at(6, 46)) // before the other one: held until 7:01
	book(StatusHeld, at(6, 50))
	book(StatusConfirmed, at(6, 50))
	book(StatusExpired, at(6, 45)) // until exactly since: Stripe has closed it
	noPage := hold(t, user, club, hour, hour+1, at(6, 50), court)
	if err := setStatus(noPage, StatusExpired); err != nil {
		t.Fatal(err)
	}

	check := func(limit int, want ...int64) {
		t.Helper()
		pages, err := testStore.PagesToClose(ctx, since, limit)
		if err != nil {
			t.Fatal(err)
		}
		var got []int64
		for _, p := range pages {
			got = append(got, p.BookingID)
			if p.PageID != fmt.Sprint("cs_", p.BookingID) {
				t.Errorf("booking %d: page %q", p.BookingID, p.PageID)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}
	check(10, expired, cancelled)
	check(1, expired)
	if err := testStore.MarkPageClosed(ctx, expired, at(7, 1)); err != nil {
		t.Fatal(err)
	}
	check(10, cancelled)
}
