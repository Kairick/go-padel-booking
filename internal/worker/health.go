package worker

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// NewLastSuccess returns the metric for Watch. The age is counted by whoever reads it,
// time() - this: if we counted it here, a stuck worker would not move it.
func NewLastSuccess(reg prometheus.Registerer) *prometheus.GaugeVec {
	last := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "worker_last_success_timestamp_seconds",
		Help: "When the last pass without errors began, Unix time, by worker.",
	}, []string{"worker"})
	reg.MustRegister(last)
	return last
}

// Watch returns the same pass, which also writes into last when it went well. A pass that
// fails, panics or never ends writes nothing. Until the first good one, last is start:
// a worker that has never worked looks broken only after a while.
func Watch(last *prometheus.GaugeVec, name string, start time.Time, pass Pass) Pass {
	g := last.WithLabelValues(name)
	g.Set(unixSeconds(start))
	return func(ctx context.Context, now time.Time) bool {
		ok := pass(ctx, now)
		if ok {
			g.Set(unixSeconds(now))
		}
		return ok
	}
}

func unixSeconds(t time.Time) float64 { return float64(t.UnixMilli()) / 1000 }
