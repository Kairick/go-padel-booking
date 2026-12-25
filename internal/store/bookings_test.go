package store

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCreateBooking(t *testing.T) {
	club := insertClub(t, "Book", "Asia/Tbilisi", "08:00", "22:00")
	court := insertCourt(t, club, "Court 1")
	insertUser(t, "Someone else")
	user := insertUser(t, "Anna")
	id, err := testStore.CreateBooking(context.Background(), NewBooking{user, club, court, at(10, 0), at(12, 0)})
	if err != nil {
		t.Fatal(err)
	}

	var gotUser, gotClub, gotCourt int64
	var status string
	var start, end time.Time
	err = testStore.pool.QueryRow(context.Background(),
		`SELECT b.user_id, b.club_id, bc.court_id, bc.status, bc.starts_at, bc.ends_at
		 FROM bookings b JOIN booking_courts bc ON bc.booking_id = b.id WHERE b.id = $1`, id,
	).Scan(&gotUser, &gotClub, &gotCourt, &status, &start, &end)
	if err != nil {
		t.Fatal(err)
	}
	if gotUser != user || gotClub != club || gotCourt != court || status != "confirmed" ||
		!start.Equal(at(10, 0)) || !end.Equal(at(12, 0)) {
		t.Errorf("got user %d, club %d, court %d, %s, %v–%v", gotUser, gotClub, gotCourt, status, start, end)
	}
}

// A refused booking says why, leaves no row in bookings and holds no connection.
func TestCreateBookingRefused(t *testing.T) {
	club := insertClub(t, "Refuse", "Asia/Tbilisi", "08:00", "22:00")
	court := insertCourt(t, club, "Court 1")
	foreign := insertCourt(t, insertClub(t, "Other", "Asia/Tbilisi", "08:00", "22:00"), "Court 1")
	user := insertUser(t, "Anna")
	if _, err := testStore.CreateBooking(context.Background(), NewBooking{user, club, court, at(10, 0), at(12, 0)}); err != nil {
		t.Fatal(err)
	}

	other := insertClub(t, "Busy", "Asia/Tbilisi", "08:00", "22:00")
	foreignBusy := insertCourt(t, other, "Court 1")
	if _, err := testStore.CreateBooking(context.Background(), NewBooking{user, other, foreignBusy, at(15, 0), at(16, 0)}); err != nil {
		t.Fatal(err)
	}

	errOther := errors.New("none of our errors")
	tests := []struct {
		name string
		req  NewBooking
		want error
	}{
		{"time taken", NewBooking{user, club, court, at(11, 0), at(13, 0)}, ErrTimeTaken},
		{"no such court", NewBooking{user, club, -1, at(15, 0), at(16, 0)}, ErrNotFound},
		{"court of another club", NewBooking{user, club, foreign, at(15, 0), at(16, 0)}, ErrNotFound},
		{"court of another club, busy there", NewBooking{user, club, foreignBusy, at(15, 0), at(16, 0)}, ErrNotFound},
		{"no such club", NewBooking{user, -1, court, at(15, 0), at(16, 0)}, ErrNotFound},
		{"no such user", NewBooking{-1, club, court, at(15, 0), at(16, 0)}, ErrUnknownUser},
		{"no such user, time taken", NewBooking{-1, club, court, at(11, 0), at(13, 0)}, ErrUnknownUser},
		{"90 minutes", NewBooking{user, club, court, at(15, 0), at(16, 30)}, errOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := countBookings(t)
			_, err := testStore.CreateBooking(context.Background(), tt.req)
			got := err
			switch {
			case errors.Is(err, ErrTimeTaken):
				got = ErrTimeTaken
			case errors.Is(err, ErrNotFound):
				got = ErrNotFound
			case errors.Is(err, ErrUnknownUser):
				got = ErrUnknownUser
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
