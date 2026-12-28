package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kairick/go-padel-booking/internal/payment"
	"github.com/Kairick/go-padel-booking/internal/store"
)

type fakeHolds struct {
	lost   []store.LostPage // what PagesToClose returns
	marked []int64

	passes []func() (int64, error) // what each call does, in turn
	calls  int
	t      *testing.T
}

var clock = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

func (f *fakeHolds) ExpireOverdueHolds(ctx context.Context, now time.Time) (int64, error) {
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) > passTimeout {
		f.t.Errorf("call %d: deadline %v, want at most %v from now", f.calls, dl, passTimeout)
	}
	if !now.Equal(clock) {
		f.t.Errorf("call %d: now is %v, want %v", f.calls, now, clock)
	}
	f.calls++
	n, err := f.passes[f.calls-1]()
	if ctx.Err() != nil {
		f.t.Errorf("call %d: the stop has cut the pass", f.calls)
	}
	return n, err
}

// One pass per tick; an error or a panic does not stop the next pass; an empty pass
// leaves nothing in the log. A stop in the middle of a pass lets it finish.
func TestRun(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	// Payments are off (pages is nil below): this page is left alone.
	db := &fakeHolds{t: t, lost: []store.LostPage{{BookingID: 1, PageID: "cs_1"}}, passes: []func() (int64, error){
		func() (int64, error) { return 0, errors.New("database is down") },
		func() (int64, error) { panic("a bug") },
		func() (int64, error) { return 0, nil },
		func() (int64, error) { stop(); return 3, nil },
	}}
	var logs bytes.Buffer
	ticks := make(chan time.Time, len(db.passes))
	for range db.passes {
		ticks <- time.Time{}
	}
	Run(ctx, ticks, slog.New(slog.NewTextHandler(&logs, nil)), db, nil, func() time.Time { return clock })

	if db.calls != len(db.passes) {
		t.Errorf("%d passes, want %d", db.calls, len(db.passes))
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	want := []string{"database is down", "a bug", "count=3"}
	if len(lines) != len(want) {
		t.Fatalf("%d lines in the log, want %d:\n%s", len(lines), len(want), logs.String())
	}
	for i, w := range want {
		if !strings.Contains(lines[i], w) || strings.Contains(lines[i], "level=ERROR") != (i < 2) {
			t.Errorf("line %d: %s, want %q", i, lines[i], w)
		}
	}
}

// The stop and a tick are both there: no pass begins. Many rounds, because select
// chooses at random and one round may be right by luck.
func TestRunStopsBeforeTick(t *testing.T) {
	ctx, stop := context.WithCancel(context.Background())
	stop()
	db := &fakeHolds{t: t, passes: []func() (int64, error){func() (int64, error) { return 0, nil }}}
	for range 50 {
		ticks := make(chan time.Time, 1)
		ticks <- time.Time{}
		Run(ctx, ticks, slog.New(slog.DiscardHandler), db, nil, func() time.Time { return clock })
		if db.calls != 0 {
			t.Fatal("a pass began after the stop")
		}
	}
}

func (f *fakeHolds) PagesToClose(_ context.Context, heldAfter time.Time, limit int) ([]store.LostPage, error) {
	if want := clock.Add(-31 * time.Minute); !heldAfter.Equal(want) || limit != pagesPerPass {
		f.t.Errorf("asked for %d pages held after %v, want %d after %v", limit, heldAfter, pagesPerPass, want)
	}
	return f.lost, nil
}

func (f *fakeHolds) MarkPageClosed(_ context.Context, bookingID int64, now time.Time) error {
	if !now.Equal(clock) {
		f.t.Errorf("marked at %v, want %v", now, clock)
	}
	f.marked = append(f.marked, bookingID)
	return nil
}

type fakePages struct {
	t      *testing.T
	errs   map[string]error
	closed []string
}

func (f *fakePages) ClosePage(ctx context.Context, id string) error {
	if _, ok := ctx.Deadline(); !ok {
		f.t.Error("Stripe is called without a deadline")
	}
	f.closed = append(f.closed, id)
	return f.errs[id]
}

// A page that Stripe failed to close is not marked and does not stop the others. A
// paid one is marked, or it would be reported every 10 seconds, but loudly.
func TestClosePages(t *testing.T) {
	db := &fakeHolds{t: t, passes: []func() (int64, error){func() (int64, error) { return 0, nil }},
		lost: []store.LostPage{{BookingID: 1, PageID: "cs_down"}, {BookingID: 2, PageID: "cs_paid"}, {BookingID: 3, PageID: "cs_open"}}}
	pages := &fakePages{t: t, errs: map[string]error{"cs_down": errors.New("stripe is down"), "cs_paid": payment.ErrPaid}}
	var logs bytes.Buffer
	pass(slog.New(slog.NewTextHandler(&logs, nil)), db, pages, clock)

	if want := []string{"cs_down", "cs_paid", "cs_open"}; !slices.Equal(pages.closed, want) {
		t.Errorf("closed %q, want %q", pages.closed, want)
	}
	if !slices.Equal(db.marked, []int64{2, 3}) {
		t.Errorf("marked %v, want 2 and 3", db.marked)
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	want := []string{"stripe is down", "refund it", "payment page closed"}
	if len(lines) != len(want) {
		t.Fatalf("%d lines in the log, want %d:\n%s", len(lines), len(want), logs.String())
	}
	for i, w := range want {
		if !strings.Contains(lines[i], w) || strings.Contains(lines[i], "level=ERROR") != (i < 2) {
			t.Errorf("line %d: %s, want %q", i, lines[i], w)
		}
	}
}
