package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

type fakeUnsent struct {
	n   int64
	err error
}

func (f *fakeUnsent) CountUnsent(context.Context) (int64, error) { return f.n, f.err }

func gauges(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, f := range families {
		got[f.GetName()] = f.GetMetric()[0].GetGauge().GetValue()
	}
	return got
}

// The numbers are taken after the pass, a failed one too. A number that cannot be taken
// stays as it was, does not stop the other one, and makes the pass a failed one.
func TestCountBacklog(t *testing.T) {
	down := errors.New("down")
	reg := prometheus.NewRegistry()
	db, q := &fakeUnsent{}, &fakeQueue{}
	var during func() bool
	var logs bytes.Buffer
	pass := CountBacklog(reg, slog.New(slog.NewTextHandler(&logs, nil)), db, q, func(_ context.Context, now time.Time) bool {
		if !now.Equal(clock) {
			t.Errorf("now is %v, want %v", now, clock)
		}
		return during()
	})
	for _, tt := range []struct {
		name           string
		unsent, length int64
		dbErr, qErr    error
		passed         bool
		wantO, wantQ   float64
		ok             bool
	}{
		{"all good", 3, 5, nil, nil, true, 3, 5, true},
		{"a failed pass", 4, 6, nil, nil, false, 4, 6, false},
		{"no database", 9, 7, down, nil, true, 4, 7, false},
		{"no queue", 8, 9, nil, down, true, 8, 7, false},
		{"empty again", 0, 0, nil, nil, true, 0, 0, true},
	} {
		logs.Reset()
		during = func() bool { // the numbers change in the pass, so they must be read after it
			db.n, db.err, q.length, q.lengthErr = tt.unsent, tt.dbErr, tt.length, tt.qErr
			return tt.passed
		}
		if ok := pass(context.Background(), clock); ok != tt.ok {
			t.Errorf("%s: ok = %v, want %v", tt.name, ok, tt.ok)
		}
		if got := gauges(t, reg); got["outbox_unsent_messages"] != tt.wantO || got["queue_messages"] != tt.wantQ {
			t.Errorf("%s: got %v, want %v and %v", tt.name, got, tt.wantO, tt.wantQ)
		}
		if failed := tt.dbErr != nil || tt.qErr != nil; strings.Contains(logs.String(), "err=down") != failed {
			t.Errorf("%s: log %q", tt.name, logs.String())
		}
	}
}

func TestCountBacklogWithoutQueue(t *testing.T) {
	reg := prometheus.NewRegistry()
	pass := CountBacklog(reg, slog.New(slog.DiscardHandler), &fakeUnsent{n: 2}, nil, func(context.Context, time.Time) bool { return true })
	if !pass(context.Background(), clock) {
		t.Error("ok = false")
	}
	if got, want := gauges(t, reg), map[string]float64{"outbox_unsent_messages": 2}; !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
