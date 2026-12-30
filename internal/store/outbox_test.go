package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Kairick/go-padel-booking/internal/tracectx"
)

// freed returns the messages of the club that are not sent yet, in the order of
// writing, as "court from-to": the court by its place in courts, the hours in UTC+4.
func freed(t *testing.T, club int64, courts ...int64) string {
	t.Helper()
	rows, err := testStore.pool.Query(context.Background(),
		`SELECT court_id, starts_at, ends_at FROM outbox WHERE club_id = $1 AND sent_at IS NULL ORDER BY id`, club)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var court int64
		var start, end time.Time
		if err := rows.Scan(&court, &start, &end); err != nil {
			t.Fatal(err)
		}
		loc := at(0, 0).Location()
		out = append(out, fmt.Sprintf("%d %d-%d", slices.Index(courts, court)+1, start.In(loc).Hour(), end.In(loc).Hour()))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, ", ")
}

// Every way a court becomes free writes one message per court, in the same
// transaction; whatever frees nothing writes nothing.
func TestOutbox(t *testing.T) {
	ctx := context.Background()
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	expire := func(t *testing.T) {
		t.Helper()
		if _, err := testStore.ExpireOverdueHolds(ctx, at(9, 0)); err != nil {
			t.Fatal(err)
		}
	}
	cancel := func(t *testing.T, id int64, startsFrom time.Time, want error) {
		t.Helper()
		if _, err := testStore.CancelBooking(ctx, anna, id, startsFrom); !errors.Is(err, want) {
			t.Fatalf("cancel: got %v, want %v", err, want)
		}
	}
	book := func(t *testing.T, club int64, want error, courts ...int64) {
		t.Helper()
		_, err := testStore.CreateBooking(ctx, NewBooking{boris, uuid.New(), club, courts, at(10, 0), at(11, 0)}, at(9, 0))
		if !errors.Is(err, want) {
			t.Fatalf("book: got %v, want %v", err, want)
		}
	}
	// Anna has both courts from 10 to 12; her hold ended at 8:15.
	tests := []struct {
		name string
		do   func(t *testing.T, club, id, one, two int64)
		want string
	}{
		{"a hold is cancelled", func(t *testing.T, _, id, _, _ int64) { cancel(t, id, at(9, 0), nil) }, "1 10-12, 2 10-12"},
		{"cancelled twice", func(t *testing.T, _, id, _, _ int64) {
			cancel(t, id, at(9, 0), nil)
			cancel(t, id, at(9, 0), nil)
		}, "1 10-12, 2 10-12"},
		{"a confirmed one is cancelled", func(t *testing.T, _, id, _, _ int64) {
			if err := setStatus(id, StatusConfirmed); err != nil {
				t.Fatal(err)
			}
			cancel(t, id, at(9, 0), nil)
		}, "1 10-12, 2 10-12"},
		{"too late to cancel", func(t *testing.T, _, id, _, _ int64) {
			if err := setStatus(id, StatusConfirmed); err != nil {
				t.Fatal(err)
			}
			cancel(t, id, at(11, 0), ErrTooLate)
		}, ""},
		{"the worker expires it", func(t *testing.T, _, _, _, _ int64) { expire(t) }, "1 10-12, 2 10-12"},
		{"expired, then cancelled: free since before", func(t *testing.T, _, id, _, _ int64) {
			expire(t)
			cancel(t, id, at(9, 0), nil)
		}, "1 10-12, 2 10-12"},
		{"a new booking takes one court of the two", func(t *testing.T, club, _, one, _ int64) { book(t, club, nil, one) }, "1 10-12, 2 10-12"},
		{"a new booking is refused", func(t *testing.T, club, _, one, _ int64) { book(t, club, ErrNotFound, one, -1) }, ""},
		{"a new booking is undone after the hold has expired", func(t *testing.T, club, id, one, two int64) {
			third := insertCourt(t, club, "Court 3")
			if err := setStatus(hold(t, anna, club, 10, 12, at(8, 0), third), StatusConfirmed); err != nil {
				t.Fatal(err)
			}
			book(t, club, ErrTimeTaken, one, two, third)
			updatedAt(t, id, StatusHeld)
		}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			club := insertClub(t, "Outbox", "Asia/Tbilisi", "08:00", "22:00")
			one, two := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
			id := hold(t, anna, club, 10, 12, at(8, 0), one, two)
			tt.do(t, club, id, one, two)
			if got := freed(t, club, one, two); got != tt.want {
				t.Errorf("messages %q, want %q", got, tt.want)
			}
		})
	}
}

// The worker, a cancel and a new booking meet at one overdue hold: it is freed once.
func TestParallelOutbox(t *testing.T) {
	ctx := context.Background()
	anna, boris := insertUser(t, "Anna"), insertUser(t, "Boris")
	for round := range 10 {
		club := insertClub(t, "Outbox race", "Asia/Tbilisi", "08:00", "22:00")
		court := insertCourt(t, club, "Court 1")
		id := hold(t, anna, club, 10, 12, at(8, 0), court)
		var errs [12]error
		var wg sync.WaitGroup
		for i := range 4 {
			wg.Go(func() { _, errs[i] = testStore.ExpireOverdueHolds(ctx, at(9, 0)) })
			wg.Go(func() { _, errs[4+i] = testStore.CancelBooking(ctx, anna, id, at(9, 0)) })
			wg.Go(func() {
				_, err := testStore.CreateBooking(ctx, NewBooking{boris, uuid.New(), club, []int64{court}, at(10, 0), at(12, 0)}, at(9, 0))
				if !errors.Is(err, ErrTimeTaken) {
					errs[8+i] = err
				}
			})
		}
		wg.Wait()
		if err := errors.Join(errs[:]...); err != nil {
			t.Fatal(err)
		}
		if got := freed(t, club, court); got != "1 10-12" {
			t.Errorf("round %d: messages %q, want one", round, got)
		}
	}
}

func TestOutboxToSend(t *testing.T) {
	ctx := context.Background()
	if _, err := testStore.pool.Exec(ctx, `DELETE FROM outbox`); err != nil { // left by other tests
		t.Fatal(err)
	}
	user, club := insertUser(t, "Anna"), insertClub(t, "Send", "Asia/Tbilisi", "08:00", "22:00")
	one, two, three := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2"), insertCourt(t, club, "Court 3")
	const traced = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"
	id := hold(t, user, club, 10, 12, at(9, 0), one, two, three)
	if _, err := testStore.CancelBooking(tracectx.With(ctx, traced), user, id, at(9, 0)); err != nil {
		t.Fatal(err)
	}
	list, err := testStore.OutboxToSend(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].CourtID != one || list[1].CourtID != two {
		t.Fatalf("got %+v, want courts %d and %d", list, one, two)
	}
	if f := list[0]; f.Trace != traced || f.ClubID != club || !f.Start.Equal(at(10, 0)) || !f.End.Equal(at(12, 0)) {
		t.Errorf("got %+v", f)
	}
	if err := testStore.MarkSent(ctx, list[0].ID, at(9, 5)); err != nil {
		t.Fatal(err)
	}
	if list, err = testStore.OutboxToSend(ctx, 10); err != nil || len(list) != 2 || list[0].CourtID != two || list[1].CourtID != three {
		t.Errorf("after the first is sent: %+v, %v", list, err)
	}
	if n, err := testStore.CountUnsent(ctx); err != nil || n != 2 {
		t.Errorf("%d unsent, %v, want 2", n, err)
	}
	var sent time.Time // the row is kept, owner's decision
	if err := testStore.pool.QueryRow(ctx, `SELECT sent_at FROM outbox WHERE court_id = $1`, one).Scan(&sent); err != nil || !sent.Equal(at(9, 5)) {
		t.Errorf("sent at %v, %v", sent, err)
	}

	// Without a trace, as in the worker: NULL in the table, an empty string here.
	if _, err := testStore.CancelBooking(ctx, user, hold(t, user, club, 14, 15, at(9, 0), one), at(9, 0)); err != nil {
		t.Fatal(err)
	}
	var null bool
	if err := testStore.pool.QueryRow(ctx, `SELECT traceparent IS NULL FROM outbox ORDER BY id DESC LIMIT 1`).Scan(&null); err != nil || !null {
		t.Errorf("traceparent is NULL: %v, %v", null, err)
	}
	if list, err = testStore.OutboxToSend(ctx, 10); err != nil || len(list) != 3 || list[2].Trace != "" {
		t.Errorf("without a trace: %+v, %v", list, err)
	}
}
