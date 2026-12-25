package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type fakeHolds struct {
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
	return f.passes[f.calls-1]()
}

// One pass per tick; an error or a panic does not stop the next pass; an empty pass
// leaves nothing in the log.
func TestRun(t *testing.T) {
	db := &fakeHolds{t: t, passes: []func() (int64, error){
		func() (int64, error) { return 0, errors.New("database is down") },
		func() (int64, error) { panic("a bug") },
		func() (int64, error) { return 0, nil },
		func() (int64, error) { return 3, nil },
	}}
	var logs bytes.Buffer
	ticks := make(chan time.Time, len(db.passes))
	for range db.passes {
		ticks <- time.Time{}
	}
	close(ticks) // Run takes what is in the channel, then returns
	Run(ticks, slog.New(slog.NewTextHandler(&logs, nil)), db, func() time.Time { return clock })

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
