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
