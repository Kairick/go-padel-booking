package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"
	"pgregory.net/rapid"

	"github.com/Kairick/go-padel-booking/internal/availability"
)

// hold books at the moment now and must succeed.
func hold(t *testing.T, user, club int64, from, to int, now time.Time, courts ...int64) int64 {
	t.Helper()
	made, err := testStore.CreateBooking(context.Background(),
		NewBooking{user, uuid.New(), club, courts, at(from, 0), at(to, 0)}, now)
	if err != nil {
		t.Fatal(err)
	}
	return made.ID
}

// A hold keeps its courts for 15 minutes to the second, with nothing running in the background.
func TestHoldExpires(t *testing.T) {
	ctx := context.Background()
	club := insertClub(t, "Hold", "Asia/Tbilisi", "08:00", "22:00")
	one, two := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	three := insertCourt(t, club, "Court 3")
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	id := hold(t, anna, club, 10, 12, at(9, 0), one, two)
	otherTime := hold(t, anna, club, 12, 13, at(9, 0), two)
	otherCourt := hold(t, anna, club, 10, 12, at(8, 59), three)

	key := uuid.New()
	if _, err := testStore.CreateBooking(ctx, NewBooking{anna, key, club, []int64{one}, at(18, 0), at(19, 0)}, at(9, 0)); err != nil {
		t.Fatal(err)
	}
	// Nobody has needed the court since, but a repeat of the request must not say "held".
	for now, status := range map[time.Time]string{at(9, 15).Add(-time.Second): StatusHeld, at(9, 15): StatusExpired} {
		if b, err := testStore.BookingByKey(ctx, anna, key, now); err != nil || b.Status != status || b.HeldUntil == nil || !b.HeldUntil.Equal(at(9, 15)) {
			t.Errorf("by key at %v: got %+v, %v, want %s", now, b, err, status)
		}
	}

	want := NewBooking{boris, uuid.New(), club, []int64{two}, at(11, 0), at(12, 0)}
	last := at(9, 15).Add(-time.Second)
	if _, err := testStore.CreateBooking(ctx, want, last); !errors.Is(err, ErrTimeTaken) {
		t.Errorf("a second before the end: got %v, want ErrTimeTaken", err)
	}
	updatedAt(t, id, StatusHeld)
	for now, busy := range map[time.Time]int{last: 2, at(9, 15): 0} {
		got, err := testStore.ListBusy(ctx, club, availability.Interval{Start: at(10, 0), End: at(12, 0)}, now)
		if err != nil || len(got) != busy {
			t.Errorf("at %v: busy courts %v, %v, want %d", now, got, err, busy)
		}
	}

	if _, err := testStore.CreateBooking(ctx, want, at(9, 15)); err != nil {
		t.Fatalf("after the end: %v", err)
	}
	updatedAt(t, id, StatusExpired) // on both courts
	// Overdue too, but not in the way.
	updatedAt(t, otherTime, StatusHeld)
	updatedAt(t, otherCourt, StatusHeld)

	// The customer refuses an expired booking: a late payment must not bring it back.
	b, err := testStore.CancelBooking(ctx, anna, id, at(9, 0))
	if err != nil || b.Status != StatusCancelled {
		t.Errorf("cancel an expired hold: got %+v, %v, want cancelled", b, err)
	}
	updatedAt(t, id, StatusCancelled) // on both courts
	// A hold can be cancelled also when it is too late for a paid booking.
	if b, err := testStore.CancelBooking(ctx, anna, otherTime, at(20, 0)); err != nil || b.Status != StatusCancelled {
		t.Errorf("cancel a hold: got %+v, %v", b, err)
	}
}

// Boris is refused because of a paid booking: Anna's overdue hold on the other
// court is left as it was, and the paid booking does not expire with its hold.
func TestRefusedBookingExpiresNothing(t *testing.T) {
	club := insertClub(t, "Undo", "Asia/Tbilisi", "08:00", "22:00")
	one, two := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	overdue, paid := hold(t, anna, club, 10, 12, at(8, 0), one), hold(t, anna, club, 10, 12, at(8, 0), two)
	if err := setStatus(paid, StatusConfirmed); err != nil {
		t.Fatal(err)
	}
	_, err := testStore.CreateBooking(context.Background(),
		NewBooking{boris, uuid.New(), club, []int64{one, two}, at(10, 0), at(12, 0)}, at(9, 0))
	if !errors.Is(err, ErrTimeTaken) {
		t.Errorf("got %v, want ErrTimeTaken", err)
	}
	updatedAt(t, overdue, StatusHeld)
	updatedAt(t, paid, StatusConfirmed)
}

// Bookings of different courts do not wait for each other's courts, but remove the
// same overdue holds: no deadlocks, one booking per court.
func TestParallelExpire(t *testing.T) {
	club := insertClub(t, "Expire", "Asia/Tbilisi", "08:00", "22:00")
	courts := []int64{insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")}
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	for round := range 10 {
		day := time.Duration(round) * 24 * time.Hour
		var holds []int64
		for hour := range 6 {
			made, err := testStore.CreateBooking(context.Background(),
				NewBooking{anna, uuid.New(), club, courts, at(10+hour, 0).Add(day), at(11+hour, 0).Add(day)}, at(8, 0))
			if err != nil {
				t.Fatal(err)
			}
			holds = append(holds, made.ID)
		}
		var errs [20]error
		var wg sync.WaitGroup
		for range 3 { // the worker comes at the same moment
			wg.Go(func() {
				if _, err := testStore.ExpireOverdueHolds(context.Background(), at(9, 0)); err != nil {
					t.Errorf("round %d: %v", round, err)
				}
			})
		}
		for i := range errs {
			wg.Go(func() {
				_, errs[i] = testStore.CreateBooking(context.Background(),
					NewBooking{boris, uuid.New(), club, courts[i%2 : i%2+1], at(10, 0).Add(day), at(16, 0).Add(day)}, at(9, 0))
			})
		}
		wg.Wait()
		booked := 0
		for _, err := range errs {
			if err == nil {
				booked++
			} else if !errors.Is(err, ErrTimeTaken) {
				t.Errorf("round %d: %v", round, err)
			}
		}
		if booked != 2 {
			t.Errorf("round %d: %d bookings, want 2", round, booked)
		}
		for _, id := range holds {
			updatedAt(t, id, StatusExpired)
		}
	}
}

// Overdue holds are locked from the smallest id up: while the first one is locked by
// somebody else, the others stay unlocked (see TestCreateBookingLocksInOrder).
func TestExpireLocksInOrder(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	club := insertClub(t, "Hold order", "Asia/Tbilisi", "08:00", "22:00")
	court, user := insertCourt(t, club, "Court 1"), insertUser(t, "Anna")
	low := hold(t, user, club, 10, 11, at(8, 0), court)
	// Many, because without ORDER BY the order is arbitrary and two may be right by luck.
	var others []int64
	for hour := 11; hour < 18; hour++ {
		others = append(others, hold(t, user, club, hour, hour+1, at(8, 0), court))
	}
	// Moves the first hold to the end of the table: FULL leaves no free places before
	// it, and the update writes a new version of the row.
	if _, err := testStore.pool.Exec(ctx, `VACUUM FULL bookings`); err != nil {
		t.Fatal(err)
	}
	if err := setStatus(low, StatusHeld); err != nil {
		t.Fatal(err)
	}
	tx, err := testStore.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM bookings WHERE id = $1 FOR UPDATE`, low); err != nil {
		t.Fatal(err)
	}

	// For a few holds PostgreSQL chooses a plan that happens to sort them by id. With
	// these settings it reads the table row by row, as it does for many holds.
	cfg := testStore.pool.Config()
	for _, setting := range []string{"enable_nestloop", "enable_mergejoin", "enable_indexscan", "enable_bitmapscan"} {
		cfg.ConnConfig.RuntimeParams[setting] = "off"
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	var bookErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		_, bookErr = New(pool).CreateBooking(ctx, NewBooking{user, uuid.New(), club, []int64{court}, at(10, 0), at(18, 0)}, at(9, 0))
	})
	waitBlockedBy(ctx, t, tx)
	if _, err := testStore.pool.Exec(ctx, `SELECT 1 FROM bookings WHERE id = ANY($1) FOR UPDATE NOWAIT`, others); err != nil {
		t.Errorf("another hold is locked before the first one: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if bookErr != nil {
		t.Errorf("after the hold was let go: %v", bookErr)
	}
}

// The worker's query: overdue holds expire, the others stay, and one that is locked
// by somebody else is skipped until the next call instead of waited for.
func TestExpireOverdueHolds(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	club := insertClub(t, "Worker", "Asia/Tbilisi", "08:00", "22:00")
	court, user := insertCourt(t, club, "Court 1"), insertUser(t, "Anna")
	// Other tests leave holds behind; without them the numbers below are exact.
	if _, err := testStore.ExpireOverdueHolds(ctx, at(23, 0)); err != nil {
		t.Fatal(err)
	}
	overdue := hold(t, user, club, 10, 11, at(8, 45), court) // until exactly now
	locked := hold(t, user, club, 11, 12, at(8, 0), court)
	alive := hold(t, user, club, 12, 13, at(8, 45).Add(time.Second), court)
	paid := hold(t, user, club, 13, 14, at(8, 0), court)
	if err := setStatus(paid, StatusConfirmed); err != nil {
		t.Fatal(err)
	}
	expire := func(want int64) {
		t.Helper()
		if n, err := testStore.ExpireOverdueHolds(ctx, at(9, 0)); err != nil || n != want {
			t.Errorf("expired %d, %v, want %d", n, err, want)
		}
	}

	tx, err := testStore.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM bookings WHERE id = $1 FOR UPDATE`, locked); err != nil {
		t.Fatal(err)
	}
	expire(1)
	updatedAt(t, overdue, StatusExpired)
	updatedAt(t, locked, StatusHeld)
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	expire(1)
	updatedAt(t, locked, StatusExpired)
	expire(0)
	updatedAt(t, alive, StatusHeld)
	updatedAt(t, paid, StatusConfirmed)
}

// Random bookings, cancels and payments while the clock moves, against a simple
// model: a list where a hold is alive until its end. The database must accept
// exactly what the model accepts and show the same courts as busy.
func TestHoldsAgainstModel(t *testing.T) {
	type entry struct {
		id         int64
		courts     []int64
		start, end time.Time
		status     string
		until      time.Time
		refund     bool // paid, but lost
	}
	ctx := context.Background()
	user := insertUser(t, "Anna")
	rapid.Check(t, func(rt *rapid.T) {
		club := insertClub(t, "Model", "Asia/Tbilisi", "08:00", "22:00")
		courts := []int64{insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2"), insertCourt(t, club, "Court 3")}
		now := at(0, 0) // at most 25 steps of 20 minutes: never reaches the bookings, 12:00 and later
		var model []*entry
		alive := func(e *entry) bool {
			return e.status == StatusConfirmed || e.status == StatusHeld && e.until.After(now)
		}
		free := func(e *entry) bool { // no other booking has its courts
			return !slices.ContainsFunc(model, func(o *entry) bool {
				return o != e && alive(o) && request{courts: e.courts, start: e.start, end: e.end}.overlaps(
					request{courts: o.courts, start: o.start, end: o.end})
			})
		}
		for range rapid.IntRange(1, 25).Draw(rt, "steps") {
			switch op := rapid.SampledFrom([]string{"book", "book", "wait", "cancel", "pay", "worker"}).Draw(rt, "op"); {
			case op == "wait":
				now = now.Add(time.Duration(rapid.IntRange(1, 20).Draw(rt, "minutes")) * time.Minute)
			case op == "worker": // changes nothing in the model: what it expires is not alive
				if _, err := testStore.ExpireOverdueHolds(ctx, now); err != nil {
					rt.Fatal(err)
				}
			case op == "book":
				start := rapid.IntRange(12, 15).Draw(rt, "start")
				e := &entry{
					courts: rapid.Permutation(courts).Draw(rt, "courts")[:rapid.IntRange(1, 3).Draw(rt, "n")],
					start:  at(start, 0), end: at(start+rapid.IntRange(1, 3).Draw(rt, "hours"), 0),
					status: StatusHeld, until: now.Add(15 * time.Minute),
				}
				free := free(e)
				made, err := testStore.CreateBooking(ctx, NewBooking{user, uuid.New(), club, e.courts, e.start, e.end}, now)
				if free && err != nil || !free && !errors.Is(err, ErrTimeTaken) {
					rt.Fatalf("at %v: book %+v: %v, free in the model: %t", now, e, err, free)
				}
				if free {
					e.id = made.ID
					if err := testStore.SavePaymentPage(ctx, e.id, PaymentPage{ID: "cs_1", URL: "https://pay"}); err != nil {
						rt.Fatal(err)
					}
					model = append(model, e)
				}
			case len(model) > 0:
				e := rapid.SampledFrom(model).Draw(rt, "booking")
				if op == "cancel" { // also an expired one, and also twice
					if _, err := testStore.CancelBooking(ctx, user, e.id, now); err != nil {
						rt.Fatal(err)
					}
					e.refund = e.refund || e.status == StatusConfirmed
					e.status = StatusCancelled
				}
				if op == "pay" { // also late, and also twice
					var want error
					if e.status == StatusCancelled || e.refund || !alive(e) && !free(e) {
						want, e.refund = ErrLost, true
					}
					if err := testStore.ConfirmBooking(ctx, e.id, "cs_1", now); !errors.Is(err, want) {
						rt.Fatalf("at %v: pay %+v: got %v, want %v", now, e, err, want)
					}
					if want == nil {
						e.status = StatusConfirmed
					}
				}
			}

			for _, e := range model {
				if needed, _ := refundState(t, e.id); (needed != nil) != e.refund {
					rt.Fatalf("at %v: %+v: refund needed at %v", now, e, needed)
				}
			}

			var want, got []string
			for _, e := range model {
				for _, c := range e.courts {
					if alive(e) {
						want = append(want, fmt.Sprint(c, e.start.UTC(), e.end.UTC()))
					}
				}
			}
			busy, err := testStore.ListBusy(ctx, club, availability.Interval{Start: at(0, 0), End: at(23, 0)}, now)
			if err != nil {
				rt.Fatal(err)
			}
			for c, list := range busy {
				for _, b := range list {
					got = append(got, fmt.Sprint(c, b.Start.UTC(), b.End.UTC()))
				}
			}
			slices.Sort(want)
			slices.Sort(got)
			if !slices.Equal(got, want) {
				rt.Fatalf("at %v: busy\n%v, want\n%v", now, got, want)
			}
		}
	})
}
