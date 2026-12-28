package store

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"
)

func TestCreateBooking(t *testing.T) {
	club := insertClub(t, "Book", "Asia/Tbilisi", "08:00", "22:00")
	first, second := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	insertCourt(t, club, "Court 3") // not asked for
	insertUser(t, "Someone else")
	user := insertUser(t, "Anna")
	asked := []int64{second, first}
	made, err := testStore.CreateBooking(context.Background(), NewBooking{user, uuid.New(), club, asked, at(10, 0), at(12, 0)}, at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	id := made.ID
	if !slices.Equal(asked, []int64{second, first}) {
		t.Errorf("the caller's list was changed: %v", asked)
	}

	var gotUser, gotClub int64
	var courts []int64
	var status string
	var start, end time.Time
	err = testStore.pool.QueryRow(context.Background(),
		// More than one group if the courts differ in status or time; the courts would not match then.
		`SELECT b.user_id, b.club_id, array_agg(bc.court_id ORDER BY bc.court_id), bc.status, bc.starts_at, bc.ends_at
		 FROM bookings b JOIN booking_courts bc ON bc.booking_id = b.id WHERE b.id = $1
		 GROUP BY b.id, bc.status, bc.starts_at, bc.ends_at`, id,
	).Scan(&gotUser, &gotClub, &courts, &status, &start, &end)
	if err != nil {
		t.Fatal(err)
	}
	if gotUser != user || gotClub != club || !slices.Equal(courts, []int64{first, second}) || status != StatusHeld ||
		!start.Equal(at(10, 0)) || !end.Equal(at(12, 0)) {
		t.Errorf("got user %d, club %d, courts %v, %s, %v–%v", gotUser, gotClub, courts, status, start, end)
	}
}

// A refused booking says why, leaves no row in bookings and holds no connection.
func TestCreateBookingRefused(t *testing.T) {
	club := insertClub(t, "Refuse", "Asia/Tbilisi", "08:00", "22:00")
	court := insertCourt(t, club, "Court 1")
	free := insertCourt(t, club, "Court 2")
	foreign := insertCourt(t, insertClub(t, "Other", "Asia/Tbilisi", "08:00", "22:00"), "Court 1")
	user := insertUser(t, "Anna")
	if _, err := testStore.CreateBooking(context.Background(), NewBooking{user, uuid.New(), club, []int64{court}, at(10, 0), at(12, 0)}, at(9, 0)); err != nil {
		t.Fatal(err)
	}

	other := insertClub(t, "Busy", "Asia/Tbilisi", "08:00", "22:00")
	foreignBusy := insertCourt(t, other, "Court 1")
	if _, err := testStore.CreateBooking(context.Background(), NewBooking{user, uuid.New(), other, []int64{foreignBusy}, at(15, 0), at(16, 0)}, at(9, 0)); err != nil {
		t.Fatal(err)
	}

	errOther := errors.New("none of our errors")
	tests := []struct {
		name string
		req  NewBooking
		want error
	}{
		{"time taken", NewBooking{user, uuid.New(), club, []int64{court}, at(11, 0), at(13, 0)}, ErrTimeTaken},
		{"one of two courts taken", NewBooking{user, uuid.New(), club, []int64{free, court}, at(11, 0), at(13, 0)}, ErrTimeTaken},
		{"one of two courts of another club", NewBooking{user, uuid.New(), club, []int64{free, foreign}, at(15, 0), at(16, 0)}, ErrNotFound},
		{"no courts", NewBooking{user, uuid.New(), club, nil, at(15, 0), at(16, 0)}, ErrBadCourts},
		{"a court twice", NewBooking{user, uuid.New(), club, []int64{free, court, free}, at(15, 0), at(16, 0)}, ErrBadCourts},
		{"no such court", NewBooking{user, uuid.New(), club, []int64{-1}, at(15, 0), at(16, 0)}, ErrNotFound},
		{"court of another club", NewBooking{user, uuid.New(), club, []int64{foreign}, at(15, 0), at(16, 0)}, ErrNotFound},
		{"court of another club, busy there", NewBooking{user, uuid.New(), club, []int64{foreignBusy}, at(15, 0), at(16, 0)}, ErrNotFound},
		{"no such club", NewBooking{user, uuid.New(), -1, []int64{court}, at(15, 0), at(16, 0)}, ErrNotFound},
		{"no such user", NewBooking{-1, uuid.New(), club, []int64{court}, at(15, 0), at(16, 0)}, ErrUnknownUser},
		{"no such user, time taken", NewBooking{-1, uuid.New(), club, []int64{court}, at(11, 0), at(13, 0)}, ErrUnknownUser},
		{"90 minutes", NewBooking{user, uuid.New(), club, []int64{court}, at(15, 0), at(16, 30)}, errOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := countBookings(t)
			_, err := testStore.CreateBooking(context.Background(), tt.req, at(9, 0))
			got := err
			switch {
			case errors.Is(err, ErrTimeTaken):
				got = ErrTimeTaken
			case errors.Is(err, ErrNotFound):
				got = ErrNotFound
			case errors.Is(err, ErrUnknownUser):
				got = ErrUnknownUser
			case errors.Is(err, ErrBadCourts):
				got = ErrBadCourts
			case err != nil:
				got = errOther
			}
			if got != tt.want {
				t.Errorf("got %v, want %v", err, tt.want)
			}
			if after := countBookings(t); after != before {
				t.Errorf("bookings: %d rows before, %d after", before, after)
			}
			if n := testStore.pool.Stat().AcquiredConns(); n != 0 {
				t.Errorf("%d connections not returned to the pool", n)
			}
		})
	}
}

func countBookings(t *testing.T) int {
	t.Helper()
	var n int
	if err := testStore.pool.QueryRow(context.Background(), `SELECT count(*) FROM bookings`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestIdempotencyKey(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Repeat", "Asia/Tbilisi", "08:00", "22:00")
	court, second := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	key := uuid.New()

	// Not used yet, also after a refusal: the key is free for another try.
	if _, err := testStore.CreateBooking(ctx, NewBooking{boris, uuid.New(), club, []int64{court}, at(10, 0), at(11, 0)}, at(9, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := testStore.CreateBooking(ctx, NewBooking{anna, key, club, []int64{court}, at(10, 0), at(11, 0)}, at(9, 0)); !errors.Is(err, ErrTimeTaken) {
		t.Fatalf("got %v, want ErrTimeTaken", err)
	}
	if _, err := testStore.BookingByKey(ctx, anna, key, at(9, 0)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after a refusal: got %v, want ErrNotFound", err)
	}

	made, err := testStore.CreateBooking(ctx, NewBooking{anna, key, club, []int64{second, court}, at(12, 0), at(14, 0)}, at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	id := made.ID
	if _, err := testStore.CreateBooking(ctx, NewBooking{anna, key, club, []int64{court}, at(12, 0), at(14, 0)}, at(9, 0)); !errors.Is(err, ErrKeyUsed) {
		t.Errorf("repeat: got %v, want ErrKeyUsed", err)
	}
	b, err := testStore.BookingByKey(ctx, anna, key, at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	if b.ID != id || b.ClubID != club || !slices.Equal(b.CourtIDs, []int64{court, second}) || !b.Start.Equal(at(12, 0)) || !b.End.Equal(at(14, 0)) {
		t.Errorf("got %+v, want booking %d", b, id)
	}

	// Another user's equal key is another booking.
	if _, err := testStore.BookingByKey(ctx, boris, key, at(9, 0)); !errors.Is(err, ErrNotFound) {
		t.Errorf("Boris sees Anna's booking: %v", err)
	}
	if _, err := testStore.CreateBooking(ctx, NewBooking{boris, key, club, []int64{court}, at(15, 0), at(16, 0)}, at(9, 0)); err != nil {
		t.Errorf("Boris with the same key: %v", err)
	}
}
