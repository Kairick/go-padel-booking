package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// lengthTimeout is the part of passTimeout for asking the queue for its length. With
// sendTimeout and receiveTimeout it still leaves time for the database.
const lengthTimeout = time.Second

// UnsentCounter counts the messages of the outbox that are not sent.
type UnsentCounter interface {
	CountUnsent(ctx context.Context) (int64, error)
}

// QueueLength counts the messages in the queue.
type QueueLength interface {
	Length(ctx context.Context) (int64, error)
}

// CountBacklog returns the same pass, which then also counts the messages that wait: in
// the outbox and in the queue. It counts after a failed pass too, that is when they pile
// up. If the counting fails, the old number stays and the pass is a failed one, see Watch.
// q is nil if there is no queue: then there is no metric of it, not even a zero.
func CountBacklog(reg prometheus.Registerer, logger *slog.Logger, db UnsentCounter, q QueueLength, pass Pass) Pass {
	gauge := func(name, help string) prometheus.Gauge {
		g := prometheus.NewGauge(prometheus.GaugeOpts{Name: name, Help: help})
		reg.MustRegister(g)
		return g
	}
	unsent := gauge("outbox_unsent_messages", "Messages about freed courts that are not sent to the queue yet.")
	var inQueue prometheus.Gauge
	if q != nil {
		inQueue = gauge("queue_messages", "Messages in the queue, also those read and not deleted.")
	}
	return func(ctx context.Context, now time.Time) bool {
		ok := pass(ctx, now)
		if n, err := db.CountUnsent(ctx); err != nil {
			logger.Error("worker: count the outbox", "err", err)
			ok = false
		} else {
			unsent.Set(float64(n))
		}
		if q == nil {
			return ok
		}
		lengthCtx, cancel := context.WithTimeout(ctx, lengthTimeout)
		defer cancel()
		if n, err := q.Length(lengthCtx); err != nil {
			logger.Error("worker: length of the queue", "err", err)
			ok = false
		} else {
			inQueue.Set(float64(n))
		}
		return ok
	}
}
