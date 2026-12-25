package store

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"pgregory.net/rapid"
)

type request struct {
	court      int64
	start, end time.Time
}

func (a request) overlaps(b request) bool {
	return a.court == b.court && a.start.Before(b.end) && b.start.Before(a.end)
}

func (a request) equal(b request) bool {
	return a.court == b.court && a.start.Equal(b.start) && a.end.Equal(b.end)
}

// bookAll sends all requests at once, each in its own goroutine, and returns
// their errors: errs[i] is the answer to reqs[i], nil means booked.
func bookAll(user, club int64, reqs []request) []error {
	errs := make([]error, len(reqs))
	var wg sync.WaitGroup
	for i, r := range reqs {
		wg.Go(func() {
			_, errs[i] = testStore.CreateBooking(context.Background(), NewBooking{user, club, r.court, r.start, r.end})
		})
	}
	wg.Wait()
	return errs
}

// Many clients want one time: exactly one gets it, the others hear "time taken"
// and nothing else. Several rounds, because one may pass by luck.
func TestParallelSameTime(t *testing.T) {
	user, club := insertUser(t, "Anna"), insertClub(t, "Race", "Asia/Tbilisi", "08:00", "22:00")
	court := insertCourt(t, club, "Court 1")
	for round := range 10 {
		reqs := make([]request, 20)
		for i := range reqs {
			reqs[i] = request{court, at(10+2*round, 0), at(12+2*round, 0)}
		}
		booked := 0
		for _, err := range bookAll(user, club, reqs) {
			switch {
			case err == nil:
				booked++
			case !errors.Is(err, ErrTimeTaken):
				t.Errorf("round %d: %v", round, err)
			}
		}
		if booked != 1 {
			t.Errorf("round %d: %d bookings, want 1", round, booked)
		}
	}
}

// CreateBooking waits while another transaction holds the court, even for another
// time, and does not wait for other courts. Checked directly: without the lock
// the deadlocks do not show up in every run of TestParallelSameTime.
func TestCreateBookingWaitsForCourt(t *testing.T) {
	user, club := insertUser(t, "Anna"), insertClub(t, "Lock", "Asia/Tbilisi", "08:00", "22:00")
	held, free := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	tx, err := testStore.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(context.Background(),
		`SELECT 1 FROM courts WHERE id = $1 FOR NO KEY UPDATE`, held); err != nil {
		t.Fatal(err)
	}

	// Its own deadline: if it did wait for the held row, the test would hang.
	freeCtx, cancelFree := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelFree()
	if _, err := testStore.CreateBooking(freeCtx, NewBooking{user, club, free, at(10, 0), at(11, 0)}); err != nil {
		t.Fatalf("other court: %v", err)
	}
	heldCtx, cancelHeld := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancelHeld()
	_, err = testStore.CreateBooking(heldCtx, NewBooking{user, club, held, at(10, 0), at(11, 0)})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("held court: got %v, want to wait until the deadline", err)
	}
}

// Whatever is requested in parallel: the DB holds exactly the accepted requests,
// they do not overlap, and every refused one overlaps an accepted one.
func TestParallelBookingsProperties(t *testing.T) {
	user := insertUser(t, "Anna")
	rapid.Check(t, func(rt *rapid.T) {
		club := insertClub(t, "Random", "Asia/Tbilisi", "08:00", "22:00")
		courts := []int64{insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")}
		reqs := rapid.SliceOfN(rapid.Custom(func(rt *rapid.T) request {
			start := rapid.IntRange(8, 14).Draw(rt, "start")
			hours := rapid.IntRange(1, 3).Draw(rt, "hours")
			return request{rapid.SampledFrom(courts).Draw(rt, "court"), at(start, 0), at(start+hours, 0)}
		}), 2, 12).Draw(rt, "requests")

		var accepted, refused []request
		for i, err := range bookAll(user, club, reqs) {
			switch {
			case err == nil:
				accepted = append(accepted, reqs[i])
			case errors.Is(err, ErrTimeTaken):
				refused = append(refused, reqs[i])
			default:
				rt.Fatalf("request %d: %v", i, err)
			}
		}

		stored := storedBookings(t, club)
		if len(stored) != len(accepted) {
			rt.Fatalf("%d accepted, %d in the DB", len(accepted), len(stored))
		}
		// Accepted requests do not overlap, so they are all different; each has its
		// exact row and the counts are equal: the DB holds them and nothing else.
		for _, a := range accepted {
			if countOverlaps(a, accepted) != 1 { // only itself
				rt.Fatalf("accepted %v overlaps another accepted one: %v", a, accepted)
			}
			if !slices.ContainsFunc(stored, a.equal) {
				rt.Fatalf("accepted %v is not in the DB as it is: %v", a, stored)
			}
		}
		for _, r := range refused {
			if countOverlaps(r, stored) == 0 {
				rt.Fatalf("refused %v, but the time is free: %v", r, stored)
			}
		}
	})
}

func countOverlaps(r request, others []request) int {
	n := 0
	for _, o := range others {
		if r.overlaps(o) {
			n++
		}
	}
	return n
}

func storedBookings(t *testing.T, club int64) []request {
	t.Helper()
	rows, err := testStore.pool.Query(context.Background(),
		`SELECT court_id, starts_at, ends_at FROM booking_courts WHERE club_id = $1`, club)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []request
	for rows.Next() {
		var r request
		if err := rows.Scan(&r.court, &r.start, &r.end); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
