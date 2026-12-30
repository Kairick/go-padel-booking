package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/Kairick/go-padel-booking/internal/store"
)

// CourtsInterval is the time between two passes of Courts. Owner's decision: a freed
// court must get to the waiting list before somebody else books it.
const CourtsInterval = 2 * time.Second

// sendTimeout is the part of passTimeout for sending to the queue.
const sendTimeout = time.Second

// messagesPerPass is how many messages one pass sends at most, one call each.
const messagesPerPass = 10

// CourtsDB is what Courts needs from the database.
type CourtsDB interface {
	ExpireOverdueHolds(ctx context.Context, now time.Time) (int64, error)
	OutboxToSend(ctx context.Context, limit int) ([]store.FreedCourt, error)
	MarkSent(ctx context.Context, id int64, now time.Time) error
}

// Queue takes the messages about freed courts.
type Queue interface {
	Send(ctx context.Context, f store.FreedCourt) error
}

// Courts returns the pass that expires the overdue holds and tells the queue about
// freed courts. queue is nil if there is no queue.
func Courts(logger *slog.Logger, db CourtsDB, queue Queue) Pass {
	return func(ctx context.Context, now time.Time) {
		n, err := db.ExpireOverdueHolds(ctx, now)
		if err != nil {
			logger.Error("worker: expire holds", "err", err)
			return
		}
		if n > 0 { // no line for an empty pass: there is one every 2 seconds
			logger.Info("worker: holds expired", "count", n)
		}
		if queue != nil { // also what has just expired
			sendFreed(ctx, logger, db, queue, now)
		}
	}
}

// sendFreed moves messages from the outbox to the queue. First the queue, then our mark:
// if we stop in between, the message is sent twice, but never lost.
func sendFreed(ctx context.Context, logger *slog.Logger, db CourtsDB, queue Queue, now time.Time) {
	list, err := db.OutboxToSend(ctx, messagesPerPass)
	if err != nil {
		logger.Error("worker: outbox", "err", err)
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout) // for all of them together
	defer cancel()
	sent := 0
	for _, f := range list {
		err := queue.Send(sendCtx, f)
		if err == nil {
			// ctx, not sendCtx: a message taken at the last moment must still be marked,
			// or a slow queue would get the same one on every pass.
			err = db.MarkSent(ctx, f.ID, now)
		}
		if err != nil { // the queue is down for the others too: all wait for the next pass
			logger.Error("worker: send a freed court", "message", f.ID, "err", err)
			break
		}
		sent++
	}
	if sent > 0 {
		logger.Info("worker: freed courts sent", "count", sent)
	}
}
