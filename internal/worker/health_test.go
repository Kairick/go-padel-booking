package worker

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/Kairick/go-padel-booking/internal/payment"
	"github.com/Kairick/go-padel-booking/internal/queue"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// lastSuccess returns the metric of the only worker in reg.
func lastSuccess(t *testing.T, reg *prometheus.Registry) float64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	m := families[0].GetMetric()
	if len(m) != 1 || m[0].GetLabel()[0].GetValue() != "w" {
		t.Fatalf("got %v, want one series of the worker w", m)
	}
	return m[0].GetGauge().GetValue()
}

// Only a good pass moves the time: not a failed one, not a panic.
func TestWatch(t *testing.T) {
	reg := prometheus.NewRegistry()
	result := func() bool { return false }
	pass := Watch(NewLastSuccess(reg), "w", clock, func(context.Context, time.Time) bool { return result() })
	at := func(s int) time.Time { return clock.Add(time.Duration(s) * time.Second) }
	for i, step := range []struct {
		result func() bool
		want   time.Time
	}{
		{func() bool { return false }, clock}, // not zero: that would be 1970
		{func() bool { return true }, at(1)},
		{func() bool { return false }, at(1)},
		{func() bool { panic("a bug") }, at(1)},
		{func() bool { return true }, at(4)},
	} {
		result = step.result
		runPass(slog.New(slog.DiscardHandler), pass, at(i))
		if got := lastSuccess(t, reg); got != float64(step.want.Unix()) {
			t.Errorf("pass %d: %v, want %v", i, got, step.want.Unix())
		}
	}
}

// Whatever step of a pass fails, the pass says so.
func TestPassResult(t *testing.T) {
	down := errors.New("down")
	page := []store.LostPage{{BookingID: 1, PageID: "p"}}
	court := []queue.Received{{Court: store.FreedCourt{ID: 1, ClubID: 1}}}
	for _, tt := range []struct {
		name string
		db   fakeHolds
		q    *fakeQueue // of Courts
		page error      // what Stripe answers; nil q: this is a pass of Stripe
		ok   bool
	}{
		{name: "courts: nothing to do", q: &fakeQueue{}, ok: true},
		{name: "courts: all done", q: &fakeQueue{messages: court}, db: fakeHolds{outbox: []store.FreedCourt{{ID: 1}}}, ok: true},
		{name: "courts: outbox", q: &fakeQueue{}, db: fakeHolds{listErr: down}},
		{name: "courts: send", q: &fakeQueue{failOn: 1}, db: fakeHolds{outbox: []store.FreedCourt{{ID: 1}}}},
		{name: "courts: receive", q: &fakeQueue{receiveErr: down}},
		{name: "courts: give, then a good message", q: &fakeQueue{messages: append([]queue.Received{{Court: store.FreedCourt{ClubID: 2}}}, court...)}},
		{name: "courts: delete", q: &fakeQueue{messages: court, deleteErr: down}},
		{name: "stripe: nothing to do", ok: true},
		{name: "stripe: all done", db: fakeHolds{lost: page, refunds: page}, ok: true},
		{name: "stripe: list of pages", db: fakeHolds{listErr: down}},
		{name: "stripe: list of refunds", db: fakeHolds{needErr: down}},
		{name: "stripe: close a page", db: fakeHolds{lost: page}, page: down},
		{name: "stripe: mark a page", db: fakeHolds{lost: page, pageErr: down}},
		{name: "stripe: paid late", db: fakeHolds{lost: page}, page: payment.ErrPaid, ok: true},
		{name: "stripe: a refund is needed", db: fakeHolds{lost: page, confirm: map[string]error{"p": store.ErrLost}}, page: payment.ErrPaid, ok: true},
		{name: "stripe: confirm", db: fakeHolds{lost: page, confirm: map[string]error{"p": down}}, page: payment.ErrPaid},
		{name: "stripe: refund", db: fakeHolds{refunds: page}, page: down},
		{name: "stripe: mark a refund", db: fakeHolds{refunds: page, markErr: down}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.db.t = t
			tt.db.passes = []func() (int64, error){func() (int64, error) { return 0, nil }}
			logger := slog.New(slog.DiscardHandler)
			pass := Stripe(logger, &tt.db, &fakePages{t: t, errs: map[string]error{"p": tt.page}})
			if tt.q != nil {
				pass = Courts(logger, noTrace, &tt.db, tt.q)
			}
			ctx, cancel := context.WithTimeout(context.Background(), passTimeout)
			defer cancel()
			if ok := pass(ctx, clock); ok != tt.ok {
				t.Errorf("ok = %v, want %v", ok, tt.ok)
			}
		})
	}
	for _, err := range []error{nil, down} { // without a queue
		db := &fakeHolds{t: t, passes: []func() (int64, error){func() (int64, error) { return 1, err }}}
		ctx, cancel := context.WithTimeout(context.Background(), passTimeout)
		if ok := Courts(slog.New(slog.DiscardHandler), noTrace, db, nil)(ctx, clock); ok != (err == nil) {
			t.Errorf("no queue, expire holds: %v, ok = %v", err, ok)
		}
		cancel()
	}
}
