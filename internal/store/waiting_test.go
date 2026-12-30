package store

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

// queue returns the users who wait in the club, the first one first.
func queue(t *testing.T, club int64) []int64 {
	t.Helper()
	var users []int64
	if err := testStore.pool.QueryRow(context.Background(),
		`SELECT array_agg(user_id ORDER BY id) FROM waiting_list WHERE club_id = $1`, club).Scan(&users); err != nil {
		t.Fatal(err)
	}
	return users
}

func TestJoinWaitingList(t *testing.T) {
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	club := insertClub(t, "Waiting", "Asia/Tbilisi", "08:00", "22:00")
	c1, c2 := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
	other := insertClub(t, "Other", "Asia/Tbilisi", "08:00", "22:00")
	insertCourt(t, other, "Court 1") // always free, but in another club

	hold(t, boris, club, 10, 12, at(9, 0), c1, c2) // both courts
	hold(t, boris, club, 12, 13, at(9, 0), c1)     // court 2 is free
	hold(t, boris, club, 14, 15, at(9, 0), c1)     // 14-16: each court is taken for a part
	hold(t, boris, club, 15, 16, at(9, 0), c2)
	if err := setStatus(hold(t, boris, club, 17, 18, at(9, 0), c1, c2), "confirmed"); err != nil {
		t.Fatal(err)
	}
	if err := setStatus(hold(t, boris, club, 19, 20, at(9, 0), c1, c2), "cancelled"); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		user, club int64
		from, to   int
		now        time.Time
		want       error
	}{
		{"all courts held", anna, club, 10, 12, at(9, 0), nil},
		{"part of a hold", anna, club, 11, 12, at(9, 0), nil},
		{"two hours, no court for both", anna, club, 14, 16, at(9, 0), nil},
		{"all courts confirmed", anna, club, 17, 18, at(10, 0), nil},
		{"one court free", anna, club, 12, 13, at(9, 0), ErrCourtFree},
		{"right before a hold", anna, club, 9, 10, at(8, 0), ErrCourtFree},
		{"cancelled", anna, club, 19, 20, at(9, 0), ErrCourtFree},
		{"the last moment of the hold", anna, club, 10, 11, at(9, 15).Add(-time.Second), nil},
		{"the hold is overdue", boris, club, 10, 11, at(9, 15), ErrCourtFree},
		{"unknown user", -1, club, 10, 12, at(9, 0), ErrUnknownUser},
		{"unknown club", anna, -1, 10, 12, at(9, 0), ErrNotFound},
	}
	joined := 0
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := testStore.JoinWaitingList(context.Background(), NewWaiting{tt.user, tt.club, at(tt.from, 0), at(tt.to, 0)}, tt.now)
			if !errors.Is(err, tt.want) {
				t.Errorf("got %v, want %v", err, tt.want)
			}
		})
		if tt.want == nil {
			joined++
		}
	}
	if got := queue(t, club); len(got) != joined {
		t.Errorf("%d places in the list, want %d: a refused request must leave nothing", len(got), joined)
	}
}

// Anna repeats her request many times at once, Boris comes later, Anna repeats again:
// one place each, Anna is still the first. A court is free → the old place stays.
func TestJoinWaitingListRepeat(t *testing.T) {
	ctx := context.Background()
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	club := insertClub(t, "Repeat", "Asia/Tbilisi", "08:00", "22:00")
	hold(t, boris, club, 10, 11, at(9, 0), insertCourt(t, club, "Court 1"))
	join := func(user int64, now time.Time) (int64, error) {
		return testStore.JoinWaitingList(ctx, NewWaiting{user, club, at(10, 0), at(11, 0)}, now)
	}

	ids, errs := make([]int64, 20), make([]error, 20)
	var wg sync.WaitGroup
	for i := range ids {
		wg.Go(func() { ids[i], errs[i] = join(anna, at(9, 0)) })
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	if _, err := join(boris, at(9, 0)); err != nil {
		t.Fatal(err)
	}
	again, err := join(anna, at(9, 0))
	if err != nil {
		t.Fatal(err)
	}
	if ids = slices.Compact(append(ids, again)); len(ids) != 1 {
		t.Errorf("different places for one request: %v", ids)
	}
	if _, err := join(anna, at(9, 15)); !errors.Is(err, ErrCourtFree) {
		t.Errorf("the hold is overdue: got %v, want %v", err, ErrCourtFree)
	}
	if got := queue(t, club); !slices.Equal(got, []int64{anna, boris}) {
		t.Errorf("queue %v, want Anna %d, Boris %d", got, anna, boris)
	}
}

// A court becomes free while the request is running. The club row is locked as task
// 5-3 will do it, so the request stops at its INSERT; the courts must be looked at
// after that, otherwise the freed court is missed.
func TestJoinWaitingListSeesFreedCourt(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	user, club := insertUser(t, "Anna"), insertClub(t, "Freed", "Asia/Tbilisi", "08:00", "22:00")
	booking := hold(t, user, club, 10, 11, at(9, 0), insertCourt(t, club, "Court 1"))
	tx, err := testStore.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM clubs WHERE id = $1 FOR UPDATE`, club); err != nil {
		t.Fatal(err)
	}

	var joinErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		_, joinErr = testStore.JoinWaitingList(ctx, NewWaiting{user, club, at(10, 0), at(11, 0)}, at(9, 0))
	})
	waitBlockedBy(ctx, t, tx)
	if err := setStatus(booking, "cancelled"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if !errors.Is(joinErr, ErrCourtFree) {
		t.Errorf("got %v, want %v", joinErr, ErrCourtFree)
	}
}

func TestWaitingListRules(t *testing.T) {
	user, club := insertUser(t, "Anna"), insertClub(t, "Rules", "Asia/Tbilisi", "08:00", "22:00")
	for name, tt := range map[string]struct {
		start, end time.Time
		want       string
	}{
		"ends before it starts": {at(12, 0), at(11, 0), "waiting_list_ends_after_starts"},
		"half an hour":          {at(12, 0), at(12, 30), "waiting_list_whole_hours"},
	} {
		_, err := testStore.JoinWaitingList(context.Background(), NewWaiting{user, club, tt.start, tt.end}, at(9, 0))
		if got := violated(t, err); got != tt.want {
			t.Errorf("%s: violated %q, want %q", name, got, tt.want)
		}
	}
}
