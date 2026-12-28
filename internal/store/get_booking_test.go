package store

import (
	"context"
	"errors"
	"testing"
	"uuid"
)

func TestGetUserBooking(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Get", "Asia/Tbilisi", "08:00", "22:00")
	court, anna, boris := insertCourt(t, club, "Court 1"), insertUser(t, "Anna"), insertUser(t, "Boris")
	made, err := testStore.CreateBooking(ctx, NewBooking{anna, uuid.New(), club, []int64{court}, at(10, 0), at(12, 0)}, at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	b, err := testStore.GetUserBooking(ctx, anna, made.ID)
	if err != nil || b.ID != made.ID || b.Status != StatusHeld || b.HeldUntil == nil || !b.HeldUntil.Equal(at(9, 15)) ||
		b.ClubName != "Get" || !sameMoney(b.Price, &Money{80, "GEL"}) {
		t.Errorf("got %+v, price %v, %v", b, b.Price, err)
	}
	if _, err := testStore.GetUserBooking(ctx, boris, made.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("somebody else's: got %v, want ErrNotFound", err)
	}
	if _, err := testStore.GetUserBooking(ctx, 1<<40, made.ID); !errors.Is(err, ErrUnknownUser) {
		t.Errorf("unknown user: got %v, want ErrUnknownUser", err)
	}
}

func TestSavePaymentPage(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Page", "Asia/Tbilisi", "08:00", "22:00")
	court, anna := insertCourt(t, club, "Court 1"), insertUser(t, "Anna")
	id, other := hold(t, anna, club, 10, 11, at(9, 0), court), hold(t, anna, club, 11, 12, at(9, 0), court)
	url := func(booking int64) string {
		t.Helper()
		b, err := testStore.GetUserBooking(ctx, anna, booking)
		if err != nil {
			t.Fatal(err)
		}
		return b.PageURL
	}
	if got := url(id); got != "" {
		t.Errorf("before: got %q, want none", got)
	}
	// Cancelled while Stripe was making the page: stored all the same.
	if err := setStatus(id, StatusCancelled); err != nil {
		t.Fatal(err)
	}
	if err := testStore.SavePaymentPage(ctx, id, PaymentPage{ID: "cs_1", URL: "https://pay/1"}); err != nil {
		t.Fatal(err)
	}
	var pageID string
	if err := testStore.pool.QueryRow(ctx, `SELECT payment_page_id FROM bookings WHERE id = $1`, id).Scan(&pageID); err != nil {
		t.Fatal(err)
	}
	if url(id) != "https://pay/1" || pageID != "cs_1" || url(other) != "" {
		t.Errorf("got %q %q, the other booking %q", pageID, url(id), url(other))
	}
	if err := testStore.SavePaymentPage(ctx, 1<<40, PaymentPage{ID: "cs_2", URL: "https://pay/2"}); !errors.Is(err, ErrNotFound) {
		t.Errorf("no such booking: got %v, want ErrNotFound", err)
	}
	_, err := testStore.pool.Exec(ctx, `UPDATE bookings SET payment_page_id = NULL WHERE id = $1`, id)
	if got := violated(t, err); got != "bookings_payment_page_both_or_none" {
		t.Errorf("a link without the id: violated %q", got)
	}
}
