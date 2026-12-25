package store

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"pgregory.net/rapid"
)

type request struct {
	courts     []int64
	start, end time.Time
	key        uuid.UUID
}

func (a request) overlaps(b request) bool {
	shared := slices.ContainsFunc(a.courts, func(c int64) bool { return slices.Contains(b.courts, c) })
	return shared && a.start.Before(b.end) && b.start.Before(a.end)
}

// equal ignores the order of courts.
func (a request) equal(b request) bool {
	return slices.Equal(slices.Sorted(slices.Values(a.courts)), slices.Sorted(slices.Values(b.courts))) &&
		a.start.Equal(b.start) && a.end.Equal(b.end) && a.key == b.key
}

func (a request) sameKey(b request) bool { return a.key == b.key }

// bookAll sends all requests at once, each in its own goroutine, and returns
// their errors: errs[i] is the answer to reqs[i], nil means booked.
func bookAll(user, club int64, reqs []request) []error {
	errs := make([]error, len(reqs))
	var wg sync.WaitGroup
	for i, r := range reqs {
		wg.Go(func() {
			_, errs[i] = testStore.CreateBooking(context.Background(), NewBooking{user, r.key, club, r.courts, r.start, r.end}, at(9, 0))
		})
	}
	wg.Wait()
	return errs
}

// Many clients want one time: exactly one gets it, the others hear "time taken"
// and nothing else. Several rounds, because one may pass by luck.
func TestParallelSameTime(t *testing.T) {
	user, club := insertUser(t, "Anna"), insertClub(t, "Race", "Asia/Tbilisi", "08:00", "22:00")
	one, two := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	three := insertCourt(t, club, "Court 3")
	t.Run("one court", func(t *testing.T) { sameTime(t, user, club, []int64{one}) })
	t.Run("two courts, both orders", func(t *testing.T) { sameTime(t, user, club, []int64{two, three}, []int64{three, two}) })
}

// sameTime sends 20 requests at once, which take the lists of courts in turn.
func sameTime(t *testing.T, user, club int64, lists ...[]int64) {
	for round := range 10 {
		reqs := make([]request, 20)
		for i := range reqs {
			reqs[i] = request{lists[i%len(lists)], at(10+2*round, 0), at(12+2*round, 0), uuid.New()}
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
	if _, err := testStore.CreateBooking(freeCtx, NewBooking{user, uuid.New(), club, []int64{free}, at(10, 0), at(11, 0)}, at(9, 0)); err != nil {
		t.Fatalf("other court: %v", err)
	}
	heldCtx, cancelHeld := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancelHeld()
	_, err = testStore.CreateBooking(heldCtx, NewBooking{user, uuid.New(), club, []int64{held}, at(10, 0), at(11, 0)}, at(9, 0))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("held court: got %v, want to wait until the deadline", err)
	}
}

// Courts are locked from the smallest id up, whatever order they are asked in:
// while the first one is held by somebody else, the second one stays unlocked.
func TestCreateBookingLocksInOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	user, club := insertUser(t, "Anna"), insertClub(t, "Order", "Asia/Tbilisi", "08:00", "22:00")
	low, high := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	// Without ORDER BY the order depends on the plan. Renaming moves the row further
	// in the table (see TestListCourts); after ANALYZE PostgreSQL knows that the table
	// is small and reads it row by row, not by the index, which happens to be in id order.
	if _, err := testStore.pool.Exec(ctx, `UPDATE courts SET name = 'Court 0' WHERE id = $1`, low); err != nil {
		t.Fatal(err)
	}
	if _, err := testStore.pool.Exec(ctx, `ANALYZE courts`); err != nil {
		t.Fatal(err)
	}
	tx, err := testStore.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM courts WHERE id = $1 FOR NO KEY UPDATE`, low); err != nil {
		t.Fatal(err)
	}

	var bookErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		_, bookErr = testStore.CreateBooking(ctx, NewBooking{user, uuid.New(), club, []int64{high, low}, at(10, 0), at(11, 0)}, at(9, 0))
	})
	waitBlockedBy(ctx, t, tx)
	// NOWAIT: an error at once if the row is locked.
	if _, err := testStore.pool.Exec(ctx, `SELECT 1 FROM courts WHERE id = $1 FOR NO KEY UPDATE NOWAIT`, high); err != nil {
		t.Errorf("the second court is locked before the first one: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if bookErr != nil {
		t.Errorf("after the court was let go: %v", bookErr)
	}
}

// waitBlockedBy returns when some other session waits for a lock that tx holds.
func waitBlockedBy(ctx context.Context, t *testing.T, tx pgx.Tx) {
	t.Helper()
	holder := tx.Conn().PgConn().PID() // the server process of our transaction
	for waiting := false; !waiting; time.Sleep(10 * time.Millisecond) {
		if err := testStore.pool.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1::int = ANY(pg_blocking_pids(pid)))`,
			holder).Scan(&waiting); err != nil {
			t.Fatalf("nobody waits for the lock: %v", err)
		}
	}
}

// The same request many times at once, and one key for two courts: one booking.
func TestParallelSameKey(t *testing.T) {
	user, club := insertUser(t, "Anna"), insertClub(t, "Key", "Asia/Tbilisi", "08:00", "22:00")
	courts := []int64{insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")}
	for round := range 10 {
		key := uuid.New()
		reqs := make([]request, 20)
		for i := range reqs {
			reqs[i] = request{courts[i%2 : i%2+1], at(10+round, 0), at(11+round, 0), key}
		}
		booked := 0
		for _, err := range bookAll(user, club, reqs) {
			switch {
			case err == nil:
				booked++
			case !errors.Is(err, ErrKeyUsed):
				t.Errorf("round %d: %v", round, err)
			}
		}
		if booked != 1 {
			t.Errorf("round %d: %d bookings, want 1", round, booked)
		}
	}
}

// Whatever is requested in parallel: the DB holds exactly the accepted requests,
// they do not overlap and have different keys; every refused one overlaps an
// accepted one or repeats its key.
func TestParallelBookingsProperties(t *testing.T) {
	user := insertUser(t, "Anna")
	rapid.Check(t, func(rt *rapid.T) {
		club := insertClub(t, "Random", "Asia/Tbilisi", "08:00", "22:00")
		courts := make([]int64, 4)
		for i := range courts {
			courts[i] = insertCourt(t, club, "Court "+strconv.Itoa(i+1))
		}
		keys := make([]uuid.UUID, 8) // few, so that some requests share one
		for i := range keys {
			keys[i] = uuid.New()
		}
		reqs := rapid.SliceOfN(rapid.Custom(func(rt *rapid.T) request {
			start := rapid.IntRange(8, 14).Draw(rt, "start")
			hours := rapid.IntRange(1, 3).Draw(rt, "hours")
			n := rapid.IntRange(1, 3).Draw(rt, "number of courts")
			return request{rapid.Permutation(courts).Draw(rt, "courts")[:n], at(start, 0), at(start+hours, 0),
				keys[rapid.IntRange(0, len(keys)-1).Draw(rt, "key")]}
		}), 2, 12).Draw(rt, "requests")

		var accepted, refused, repeated []request
		for i, err := range bookAll(user, club, reqs) {
			switch {
			case err == nil:
				accepted = append(accepted, reqs[i])
			case errors.Is(err, ErrTimeTaken):
				refused = append(refused, reqs[i])
			case errors.Is(err, ErrKeyUsed):
				repeated = append(repeated, reqs[i])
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
		for i, a := range stored {
			if slices.ContainsFunc(stored[i+1:], a.sameKey) {
				rt.Fatalf("two bookings with the key of %v: %v", a, stored)
			}
		}
		for _, r := range repeated {
			if !slices.ContainsFunc(stored, r.sameKey) {
				rt.Fatalf("%v is called a repeat, but its key is not stored: %v", r, stored)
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
		`SELECT array_agg(bc.court_id), bc.starts_at, bc.ends_at, b.idempotency_key
		 FROM booking_courts bc JOIN bookings b ON b.id = bc.booking_id WHERE bc.club_id = $1
		 GROUP BY b.id, bc.starts_at, bc.ends_at`, club)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []request
	for rows.Next() {
		var r request
		if err := rows.Scan(&r.courts, &r.start, &r.end, &r.key); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}
