package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"pgregory.net/rapid"
)

// addPlace writes to the list directly: JoinWaitingList would refuse while a court is free.
func addPlace(t *testing.T, user, club int64, from, to int) {
	t.Helper()
	if _, err := testStore.pool.Exec(context.Background(),
		`INSERT INTO waiting_list (user_id, club_id, starts_at, ends_at) VALUES ($1, $2, $3, $4)`,
		user, club, at(from, 0), at(to, 0)); err != nil {
		t.Fatal(err)
	}
}

func confirmed(t *testing.T, id int64) {
	t.Helper()
	if err := setStatus(id, StatusConfirmed); err != nil {
		t.Fatal(err)
	}
}

// Two courts, taken from 18 to 21 by Zoe unless a test says otherwise. The names in the
// results are those of the people, "Boris 1 19-20" is court 1 from 19 to 20.
func TestGiveFreedCourts(t *testing.T) {
	ctx := context.Background()
	type world struct {
		t                   *testing.T
		club, one, two      int64
		anna, boris, vera   int64
		zoe, zoeOne, zoeTwo int64 // her bookings of the courts
	}
	free := func(w world, id int64) {
		if _, err := testStore.CancelBooking(ctx, w.zoe, id, at(9, 0)); err != nil {
			w.t.Fatal(err)
		}
	}
	tests := []struct {
		name        string
		do          func(w world)
		given, left string
	}{
		{"the first gets it", func(w world) {
			addPlace(w.t, w.anna, w.club, 19, 21)
			addPlace(w.t, w.boris, w.club, 19, 21)
			free(w, w.zoeOne)
		}, "Anna 1 19-21", "Boris"},
		{"one court for two people, one hour each", func(w world) {
			addPlace(w.t, w.anna, w.club, 20, 21)
			addPlace(w.t, w.boris, w.club, 19, 20)
			free(w, w.zoeTwo)
		}, "Anna 2 20-21, Boris 2 19-20", ""},
		{"who does not fit is passed over", func(w world) {
			free(w, w.zoeOne)
			confirmed(w.t, hold(w.t, w.zoe, w.club, 18, 19, at(9, 0), w.one))
			addPlace(w.t, w.anna, w.club, 18, 20)
			addPlace(w.t, w.boris, w.club, 19, 20)
		}, "Boris 1 19-20", "Anna"},
		{"the time ends later than the freed one, another booking is there", func(w world) {
			free(w, w.zoeOne)
			confirmed(w.t, hold(w.t, w.zoe, w.club, 21, 22, at(9, 0), w.one))
			addPlace(w.t, w.anna, w.club, 20, 22)
		}, "", "Anna"},
		{"both courts are free", func(w world) {
			free(w, w.zoeOne)
			free(w, w.zoeTwo)
			addPlace(w.t, w.anna, w.club, 19, 20)
			addPlace(w.t, w.boris, w.club, 19, 20)
			addPlace(w.t, w.vera, w.club, 19, 20)
		}, "Anna 1 19-20, Boris 2 19-20", "Vera"},
		{"somebody was faster", func(w world) {
			free(w, w.zoeOne)
			hold(w.t, w.vera, w.club, 19, 20, at(9, 0), w.one)
			addPlace(w.t, w.anna, w.club, 19, 20)
		}, "", "Anna"},
		{"has booked by herself: out of the list, the court goes to the next", func(w world) {
			free(w, w.zoeOne)
			free(w, w.zoeTwo)
			confirmed(w.t, hold(w.t, w.anna, w.club, 18, 21, at(9, 0), w.one))
			addPlace(w.t, w.anna, w.club, 19, 20)
			addPlace(w.t, w.boris, w.club, 19, 20)
		}, "Boris 2 19-20", ""},
		{"has booked only a part of the time: still waits", func(w world) {
			free(w, w.zoeOne)
			free(w, w.zoeTwo)
			confirmed(w.t, hold(w.t, w.anna, w.club, 19, 20, at(9, 0), w.one))
			addPlace(w.t, w.anna, w.club, 19, 21)
		}, "Anna 2 19-21", ""},
		{"her own hold is overdue: does not count", func(w world) {
			free(w, w.zoeOne)
			hold(w.t, w.anna, w.club, 19, 20, at(8, 0), w.one)
			addPlace(w.t, w.anna, w.club, 19, 20)
		}, "Anna 1 19-20", ""},
		{"waits for another time, both courts are taken then", func(w world) {
			confirmed(w.t, hold(w.t, w.zoe, w.club, 21, 22, at(9, 0), w.one, w.two))
			addPlace(w.t, w.anna, w.club, 21, 22)
			free(w, w.zoeOne)
		}, "", "Anna"},
		// Codex review of PR #97: the longer time of Boris must not go before Anna, though the
		// message that came first may be about 18-20 only.
		{"the first wants the last hour, the second wants more", func(w world) {
			free(w, w.zoeOne)
			addPlace(w.t, w.anna, w.club, 20, 21)
			addPlace(w.t, w.boris, w.club, 18, 21)
		}, "Anna 1 20-21", "Boris"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := world{t: t, club: insertClub(t, "Give", "Asia/Tbilisi", "08:00", "23:00"),
				anna: insertUser(t, "Anna"), boris: insertUser(t, "Boris"), vera: insertUser(t, "Vera"), zoe: insertUser(t, "Zoe")}
			w.one, w.two = insertCourt(t, w.club, "Court 1"), insertCourt(t, w.club, "Court 2")
			w.zoeOne, w.zoeTwo = hold(t, w.zoe, w.club, 18, 21, at(9, 0), w.one), hold(t, w.zoe, w.club, 18, 21, at(9, 0), w.two)
			confirmed(t, w.zoeOne)
			confirmed(t, w.zoeTwo)
			names := map[int64]string{w.anna: "Anna", w.boris: "Boris", w.vera: "Vera"}
			tt.do(w)

			for i, want := range []string{tt.given, ""} { // the second call is the same message again
				list, err := testStore.GiveFreedCourts(ctx, w.club, at(9, 1))
				if err != nil {
					t.Fatal(err)
				}
				var got []string
				for _, g := range list {
					b := g.Booking
					got = append(got, fmt.Sprintf("%s %d %d-%d", names[g.UserID], b.CourtIDs[0]-w.one+1, b.Start.UTC().Hour(), b.End.UTC().Hour()))
					if b.Status != StatusHeld || !b.HeldUntil.Equal(at(9, 16)) || b.Price == nil {
						t.Errorf("held as %+v", b)
					}
					if stored, err := testStore.GetUserBooking(ctx, g.UserID, b.ID); err != nil || stored.Status != StatusHeld {
						t.Errorf("stored %+v, %v", stored, err)
					}
				}
				if s := strings.Join(got, ", "); s != want {
					t.Errorf("call %d: given %q, want %q", i+1, s, want)
				}
			}
			var left []string
			for _, u := range queue(t, w.club) {
				left = append(left, names[u])
			}
			if s := strings.Join(left, ", "); s != tt.left {
				t.Errorf("left in the list %q, want %q", s, tt.left)
			}
		})
	}
}

// Whoever waits for a game that has started gets nothing.
func TestGiveFreedCourtsStarted(t *testing.T) {
	club, user := insertClub(t, "Started", "Asia/Tbilisi", "08:00", "22:00"), insertUser(t, "Anna")
	insertCourt(t, club, "Court 1")
	addPlace(t, user, club, 10, 12)
	if given, err := testStore.GiveFreedCourts(context.Background(), club, at(10, 0)); err != nil || len(given) != 0 {
		t.Errorf("got %+v, %v", given, err)
	}
}

// Everything at once: people join the list, book and cancel, and the list is served.
// No deadlocks; at the end one more call per freed court leaves nobody who could play.
func TestParallelGive(t *testing.T) {
	ctx := context.Background()
	zoe, users := insertUser(t, "Zoe"), make([]int64, 6)
	for i := range users {
		users[i] = insertUser(t, fmt.Sprintf("User %d", i))
	}
	for round := range 10 {
		club := insertClub(t, "Give race", "Asia/Tbilisi", "08:00", "22:00")
		courts := []int64{insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2"), insertCourt(t, club, "Court 3")}
		var ids []int64
		for _, c := range courts {
			ids = append(ids, hold(t, zoe, club, 10, 12, at(9, 0), c))
		}
		var wg sync.WaitGroup
		check := func(what string, err error, allowed ...error) {
			for _, a := range allowed {
				if errors.Is(err, a) {
					return
				}
			}
			if err != nil {
				t.Errorf("round %d: %s: %v", round, what, err)
			}
		}
		for i, u := range users {
			wg.Go(func() {
				_, err := testStore.JoinWaitingList(ctx, NewWaiting{u, club, at(10+i%2, 0), at(11+i%2, 0)}, at(9, 0))
				check("join", err, ErrCourtFree)
			})
			wg.Go(func() {
				_, err := testStore.CreateBooking(ctx, NewBooking{zoe, uuid.New(), club, []int64{courts[2-i%3], courts[(3-i%3)%3]}, at(10, 0), at(11, 0)}, at(9, 0))
				check("book", err, ErrTimeTaken)
			})
			wg.Go(func() {
				_, err := testStore.GiveFreedCourts(ctx, club, at(9, 0))
				check("give", err)
			})
		}
		for _, id := range ids {
			wg.Go(func() {
				_, err := testStore.CancelBooking(ctx, zoe, id, at(9, 0))
				check("cancel", err)
			})
		}
		wg.Wait()
		if _, err := testStore.GiveFreedCourts(ctx, club, at(9, 0)); err != nil {
			t.Fatal(err)
		}
		checkNobodyMissed(t, club, courts, at(9, 0))
	}
}

// checkNobodyMissed asks the database in another way than the code does: is there
// somebody in the list for whom a court is free?
func checkNobodyMissed(t testing.TB, club int64, courts []int64, now time.Time) {
	t.Helper()
	var missed int
	if err := testStore.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM waiting_list w CROSS JOIN unnest($2::bigint[]) AS court
		 WHERE w.club_id = $1 AND NOT EXISTS (SELECT 1 FROM booking_courts bc JOIN bookings b ON b.id = bc.booking_id
			WHERE bc.court_id = court AND bc.status IN ('held', 'confirmed') AND (b.status = 'confirmed' OR b.held_until > $3)
			  AND bc.starts_at < w.ends_at AND bc.ends_at > w.starts_at)`, club, courts, now).Scan(&missed); err != nil {
		t.Fatal(err)
	}
	if missed != 0 {
		t.Errorf("a court is free for somebody in the list (%d pairs)", missed)
	}
}

// Random bookings and a random list: nobody who could play is missed, and of two people
// who wait for the same time the first one is served first.
func TestGiveProperties(t *testing.T) {
	ctx := context.Background()
	zoe, users := insertUser(t, "Zoe"), make([]int64, 8)
	for i := range users {
		users[i] = insertUser(t, fmt.Sprintf("User %d", i))
	}
	rapid.Check(t, func(rt *rapid.T) {
		club := insertClub(t, "Give random", "Asia/Tbilisi", "08:00", "22:00")
		courts := []int64{insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")}
		interval := func(label string) (from, to int) {
			from = rapid.IntRange(10, 14).Draw(rt, label)
			return from, from + rapid.IntRange(1, 3).Draw(rt, label+" hours")
		}
		for range rapid.IntRange(0, 5).Draw(rt, "bookings") {
			from, to := interval("booking")
			court := rapid.SampledFrom(courts).Draw(rt, "court")
			_, err := testStore.CreateBooking(ctx, NewBooking{zoe, uuid.New(), club, []int64{court}, at(from, 0), at(to, 0)}, at(9, 0))
			if err != nil && !errors.Is(err, ErrTimeTaken) {
				rt.Fatal(err)
			}
		}
		waits := map[int64][2]int{}
		for _, u := range users[:rapid.IntRange(1, len(users)).Draw(rt, "people")] {
			from, to := interval("place")
			waits[u] = [2]int{from, to}
			addPlace(t, u, club, from, to)
		}
		given, err := testStore.GiveFreedCourts(ctx, club, at(9, 0))
		if err != nil {
			rt.Fatal(err)
		}
		left := queue(t, club)
		if len(given)+len(left) != len(waits) {
			rt.Fatalf("%d given and %d left of %d", len(given), len(left), len(waits))
		}
		for _, g := range given {
			for _, l := range left {
				if l < g.UserID && waits[l] == waits[g.UserID] { // users were added by id
					rt.Fatalf("user %d is served before %d, who came earlier: %v", g.UserID, l, waits)
				}
			}
		}
		checkNobodyMissed(t, club, courts, at(9, 0))
		if t.Failed() {
			rt.FailNow()
		}
	})
}

// Anna is joining the list right now, her transaction is not finished: the call waits
// for her and serves her (the other half: TestJoinWaitingListSeesFreedCourt).
func TestGiveWaitsForJoin(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	club, user := insertClub(t, "Give waits", "Asia/Tbilisi", "08:00", "22:00"), insertUser(t, "Anna")
	insertCourt(t, club, "Court 1")
	tx, err := testStore.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO waiting_list (user_id, club_id, starts_at, ends_at) VALUES ($1, $2, $3, $4)`,
		user, club, at(10, 0), at(11, 0)); err != nil {
		t.Fatal(err)
	}
	var given []Given
	var giveErr error
	var wg sync.WaitGroup
	wg.Go(func() { given, giveErr = testStore.GiveFreedCourts(ctx, club, at(9, 0)) })
	waitBlockedBy(ctx, t, tx)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if giveErr != nil || len(given) != 1 {
		t.Errorf("given %+v, %v, want Anna to get the court", given, giveErr)
	}
}

// A booking has locked its court and is going to need the row of the club. The call must
// wait for the court without holding the club, or the two would wait for each other.
func TestGiveLocksCourtsFirst(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	club := insertClub(t, "Give order", "Asia/Tbilisi", "08:00", "22:00")
	low, high := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	tx, err := testStore.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM courts WHERE id = $1 FOR NO KEY UPDATE`, low); err != nil {
		t.Fatal(err)
	}
	var giveErr error
	var wg sync.WaitGroup
	wg.Go(func() { _, giveErr = testStore.GiveFreedCourts(ctx, club, at(9, 0)) })
	waitBlockedBy(ctx, t, tx)
	// NOWAIT: an error at once if the row is locked.
	if _, err := testStore.pool.Exec(ctx, `SELECT 1 FROM clubs WHERE id = $1 FOR KEY SHARE NOWAIT`, club); err != nil {
		t.Errorf("the club is locked before the courts: %v", err)
	}
	if _, err := testStore.pool.Exec(ctx, `SELECT 1 FROM courts WHERE id = $1 FOR NO KEY UPDATE NOWAIT`, high); err != nil {
		t.Errorf("the second court is locked before the first one: %v", err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if giveErr != nil {
		t.Error(giveErr)
	}
}
