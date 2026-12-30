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

	"go.opentelemetry.io/otel/trace/noop"

	"github.com/Kairick/go-padel-booking/internal/payment"
	"github.com/Kairick/go-padel-booking/internal/queue"
	"github.com/Kairick/go-padel-booking/internal/store"
)

type fakeHolds struct {
	lost    []store.LostPage // what PagesToClose returns
	marked  []int64
	confirm map[string]error // what ConfirmBooking returns, by page

	refunds  []store.LostPage // what RefundsNeeded returns
	refunded []int64
	markErr  error // what MarkRefunded returns

	listErr error // what PagesToClose and OutboxToSend return
	pageErr error // what MarkPageClosed returns
	needErr error // what RefundsNeeded returns

	outbox []store.FreedCourt // what OutboxToSend returns
	sent   []int64
	given  []int64 // clubs of the calls of GiveFreedCourts; club 2 fails, club 3 has a list

	passes []func() (int64, error) // what each call does, in turn
	calls  int
	t      *testing.T
}

var noTrace = noop.NewTracerProvider().Tracer("")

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
	// There is no queue: this message is left alone.
	db := &fakeHolds{t: t, outbox: []store.FreedCourt{{ID: 1}}, passes: []func() (int64, error){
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
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	Run(ctx, ticks, logger, Courts(logger, noTrace, db, nil), func() time.Time { return clock })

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
		logger := slog.New(slog.DiscardHandler)
		Run(ctx, ticks, logger, Courts(logger, noTrace, db, nil), func() time.Time { return clock })
		if db.calls != 0 {
			t.Fatal("a pass began after the stop")
		}
	}
}

func (f *fakeHolds) PagesToClose(_ context.Context, heldAfter time.Time, limit int) ([]store.LostPage, error) {
	if want := clock.Add(-31 * time.Minute); !heldAfter.Equal(want) || limit != pagesPerPass {
		f.t.Errorf("asked for %d pages held after %v, want %d after %v", limit, heldAfter, pagesPerPass, want)
	}
	return f.lost, f.listErr
}

func (f *fakeHolds) MarkPageClosed(ctx context.Context, bookingID int64, now time.Time) error {
	if ctx.Err() != nil { // no time left, as the database would say
		return ctx.Err()
	}
	if !now.Equal(clock) {
		f.t.Errorf("marked at %v, want %v", now, clock)
	}
	f.marked = append(f.marked, bookingID)
	return f.pageErr
}

func (f *fakeHolds) ConfirmBooking(_ context.Context, id int64, pageID string, now time.Time) error {
	if !now.Equal(clock) {
		f.t.Errorf("confirmed at %v, want %v", now, clock)
	}
	return f.confirm[pageID]
}

func (f *fakeHolds) RefundsNeeded(_ context.Context, limit int) ([]store.LostPage, error) {
	if limit != refundsPerPass {
		f.t.Errorf("asked for %d refunds, want %d", limit, refundsPerPass)
	}
	return f.refunds, f.needErr
}

func (f *fakeHolds) MarkRefunded(_ context.Context, bookingID int64, now time.Time) error {
	if !now.Equal(clock) {
		f.t.Errorf("refunded at %v, want %v", now, clock)
	}
	f.refunded = append(f.refunded, bookingID)
	return f.markErr
}

type fakePages struct {
	t      *testing.T
	errs   map[string]error
	closed []string
}

func (f *fakePages) Refund(ctx context.Context, id string) error {
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) <= closeTimeout {
		f.t.Errorf("deadline %v: want the rest of the pass, not of closing", dl)
	}
	return f.errs[id]
}

func (f *fakePages) ClosePage(ctx context.Context, id string) error {
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) > closeTimeout {
		f.t.Errorf("deadline %v: no time is left for the refunds", dl)
	}
	f.closed = append(f.closed, id)
	return f.errs[id]
}

// A page that Stripe failed to close is not marked and does not stop the others. A
// paid one goes to ConfirmBooking, which marks it itself, unless the database has
// failed: then it is tried again.
func TestClosePages(t *testing.T) {
	db := &fakeHolds{t: t,
		lost: []store.LostPage{{BookingID: 1, PageID: "cs_down"}, {BookingID: 2, PageID: "cs_paid"}, {BookingID: 3, PageID: "cs_open"},
			{BookingID: 4, PageID: "cs_late"}, {BookingID: 5, PageID: "cs_unsure"}},
		confirm: map[string]error{"cs_paid": store.ErrLost, "cs_unsure": errors.New("database is down")}}
	pages := &fakePages{t: t, errs: map[string]error{"cs_down": errors.New("stripe is down"), "cs_paid": payment.ErrPaid,
		"cs_late": payment.ErrPaid, "cs_unsure": payment.ErrPaid}}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	runPass(logger, Stripe(logger, db, pages), clock)

	if want := []string{"cs_down", "cs_paid", "cs_open", "cs_late", "cs_unsure"}; !slices.Equal(pages.closed, want) {
		t.Errorf("closed %q, want %q", pages.closed, want)
	}
	if !slices.Equal(db.marked, []int64{3}) {
		t.Errorf("marked %v, want 3", db.marked)
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	want := []string{"stripe is down", "level=WARN msg=\"worker: a lost booking is paid, refund needed", "payment page closed", "paid late", "database is down"}
	if len(lines) != len(want) {
		t.Fatalf("%d lines in the log, want %d:\n%s", len(lines), len(want), logs.String())
	}
	for i, w := range want {
		if !strings.Contains(lines[i], w) || strings.Contains(lines[i], "level=ERROR") != (i == 0 || i == 4) {
			t.Errorf("line %d: %s, want %q", i, lines[i], w)
		}
	}
}

// Marked as refunded only after Stripe has agreed; a failed refund does not stop the others.
func TestRefund(t *testing.T) {
	for _, markErr := range []error{nil, errors.New("database is down")} {
		db := &fakeHolds{t: t,
			refunds: []store.LostPage{{BookingID: 1, PageID: "cs_down"}, {BookingID: 2, PageID: "cs_ok"}}, markErr: markErr}
		pages := &fakePages{t: t, errs: map[string]error{"cs_down": errors.New("stripe is down")}}
		var logs bytes.Buffer
		logger := slog.New(slog.NewTextHandler(&logs, nil))
		runPass(logger, Stripe(logger, db, pages), clock)
		if !slices.Equal(db.refunded, []int64{2}) {
			t.Errorf("marked %v, want 2", db.refunded)
		}
		if !strings.Contains(logs.String(), "stripe is down") || strings.Contains(logs.String(), "worker: refunded") != (markErr == nil) {
			t.Errorf("mark error %v, log:\n%s", markErr, logs.String())
		}
	}
}

func (f *fakeHolds) OutboxToSend(_ context.Context, limit int) ([]store.FreedCourt, error) {
	if limit != messagesPerPass {
		f.t.Errorf("asked for %d messages, want %d", limit, messagesPerPass)
	}
	return f.outbox, f.listErr
}

func (f *fakeHolds) MarkSent(ctx context.Context, id int64, now time.Time) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !now.Equal(clock) {
		f.t.Errorf("sent at %v, want %v", now, clock)
	}
	f.sent = append(f.sent, id)
	return nil
}

// fakeQueue fails on the message failOn, or hangs on it until the deadline; it takes
// the message slow, but only at the deadline.
type fakeQueue struct {
	traces []string // of the messages sent
	failOn int64
	slow   int64

	messages   []queue.Received
	receiveErr error
	deleted    []string
	deleteErr  error
	length     int64
	lengthErr  error
	order      *[]int64 // the calls of GiveFreedCourts so far, to check that they come first
	hang       bool
	got        []int64
}

func (q *fakeQueue) Send(ctx context.Context, f store.FreedCourt) error {
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) > sendTimeout {
		return errors.New("no own time limit")
	}
	q.got = append(q.got, f.ID)
	q.traces = append(q.traces, f.Trace)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if f.ID == q.slow {
		<-ctx.Done()
		return nil
	}
	if f.ID != q.failOn {
		return nil
	}
	if q.hang {
		<-ctx.Done()
		return ctx.Err()
	}
	return errors.New("queue is down")
}

// Only what the queue has taken is marked; after a failure the rest waits for the next
// pass. A queue that hangs does not take the whole pass.
func TestSendFreed(t *testing.T) {
	for _, tt := range []struct {
		name      string
		queue     *fakeQueue
		got, sent []int64
		log       string
	}{
		{"all sent", &fakeQueue{}, []int64{1, 2, 3}, []int64{1, 2, 3}, "count=3"},
		{"the second fails", &fakeQueue{failOn: 2}, []int64{1, 2}, []int64{1}, "queue is down"},
		{"the first is taken at the last moment", &fakeQueue{slow: 1}, []int64{1, 2}, []int64{1}, "deadline exceeded"},
		{"the queue hangs", &fakeQueue{failOn: 1, hang: true}, []int64{1}, nil, "deadline exceeded"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakeHolds{t: t, outbox: []store.FreedCourt{{ID: 1}, {ID: 2}, {ID: 3}},
				passes: []func() (int64, error){func() (int64, error) { return 0, nil }}}
			var logs bytes.Buffer
			logger := slog.New(slog.NewTextHandler(&logs, nil))
			runPass(logger, Courts(logger, noTrace, db, tt.queue), clock)
			if !slices.Equal(tt.queue.got, tt.got) || !slices.Equal(db.sent, tt.sent) {
				t.Errorf("queue got %v, marked %v, want %v and %v", tt.queue.got, db.sent, tt.got, tt.sent)
			}
			if !strings.Contains(logs.String(), tt.log) {
				t.Errorf("no %q in the log: %s", tt.log, logs.String())
			}
		})
	}
}

func (f *fakeHolds) GiveFreedCourts(ctx context.Context, clubID int64, now time.Time) ([]store.Given, error) {
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) <= receiveTimeout || !now.Equal(clock) {
		f.t.Errorf("deadline %v, now %v: want the rest of the pass and the clock", dl, now)
	}
	f.given = append(f.given, clubID)
	switch clubID {
	case 2:
		return nil, errors.New("database is down")
	case 3:
		until := clock.Add(15 * time.Minute)
		return []store.Given{{UserID: 42, Booking: store.Booking{ID: 77, CourtIDs: []int64{9}, HeldUntil: &until}}}, nil
	}
	return nil, nil
}

func (q *fakeQueue) Receive(ctx context.Context) ([]queue.Received, error) {
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) > receiveTimeout {
		return nil, errors.New("no own time limit")
	}
	return q.messages, q.receiveErr
}

func (q *fakeQueue) Length(ctx context.Context) (int64, error) {
	if dl, ok := ctx.Deadline(); !ok || time.Until(dl) > lengthTimeout {
		return 0, errors.New("no own time limit")
	}
	return q.length, q.lengthErr
}

func (q *fakeQueue) Delete(_ context.Context, receipt string) error {
	if q.order != nil && len(*q.order) <= len(q.deleted) {
		return errors.New("deleted before the court is given")
	}
	q.deleted = append(q.deleted, receipt)
	return q.deleteErr
}

// Every message is worked on, a failed one is not deleted and does not stop the others,
// also when some messages could not be read. Who got a court is told.
func TestGiveCourts(t *testing.T) {
	db := &fakeHolds{t: t, passes: []func() (int64, error){func() (int64, error) { return 0, nil }}}
	message := func(club int64, receipt string) queue.Received {
		return queue.Received{Court: store.FreedCourt{ID: club, ClubID: club}, Receipt: receipt}
	}
	q := &fakeQueue{messages: []queue.Received{message(1, "a"), message(2, "b"), message(3, "c")},
		receiveErr: errors.New("one is not JSON"), order: &db.given}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	runPass(logger, Courts(logger, noTrace, db, q), clock)
	if !slices.Equal(db.given, []int64{1, 2, 3}) || !slices.Equal(q.deleted, []string{"a", "c"}) {
		t.Errorf("gave in clubs %v, deleted %q, want all three and a, c", db.given, q.deleted)
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	want := []string{"one is not JSON", "database is down", "notify: a court is held for you, pay for it\" user=42 booking=77 courts=[9]"}
	if len(lines) != len(want) {
		t.Fatalf("%d lines in the log, want %d:\n%s", len(lines), len(want), logs.String())
	}
	for i, w := range want {
		if !strings.Contains(lines[i], w) || strings.Contains(lines[i], "level=ERROR") != (i < 2) {
			t.Errorf("line %d: %s, want %q", i, lines[i], w)
		}
	}
}
