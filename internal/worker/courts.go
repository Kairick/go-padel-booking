package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/Kairick/go-padel-booking/internal/queue"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// CourtsInterval is the time between two passes of Courts. Owner's decision: a freed
// court must get to the waiting list before somebody else books it.
const CourtsInterval = 2 * time.Second

// sendTimeout is the part of passTimeout for sending to the queue.
const sendTimeout = time.Second

// receiveTimeout is the part of passTimeout for reading the queue. An empty queue makes us
// wait for a second, see queue.Receive. The rest is for giving the courts.
const receiveTimeout = 2 * time.Second

// messagesPerPass is how many messages one pass sends at most, one call each.
const messagesPerPass = 10

// CourtsDB is what Courts needs from the database.
type CourtsDB interface {
	ExpireOverdueHolds(ctx context.Context, now time.Time) (int64, error)
	OutboxToSend(ctx context.Context, limit int) ([]store.FreedCourt, error)
	MarkSent(ctx context.Context, id int64, now time.Time) error
	GiveFreedCourts(ctx context.Context, clubID int64, now time.Time) ([]store.Given, error)
}

// Queue carries the messages about freed courts.
type Queue interface {
	QueueLength
	Send(ctx context.Context, f store.FreedCourt) error
	Receive(ctx context.Context) ([]queue.Received, error)
	Delete(ctx context.Context, receipt string) error
}

// Courts returns the pass that expires the overdue holds, tells the queue about freed
// courts, and gives them to the waiting list. q is nil if there is no queue: then the
// list is not served.
func Courts(logger *slog.Logger, db CourtsDB, q Queue) Pass {
	return func(ctx context.Context, now time.Time) bool {
		n, err := db.ExpireOverdueHolds(ctx, now)
		if err != nil {
			logger.Error("worker: expire holds", "err", err)
			return false
		}
		if n > 0 { // no line for an empty pass: there is one every 2 seconds
			logger.Info("worker: holds expired", "count", n)
		}
		if q == nil {
			return true
		}
		sent := sendFreed(ctx, logger, db, q, now) // also what has just expired
		given := giveCourts(ctx, logger, db, q, now)
		return sent && given
	}
}

// sendFreed moves messages from the outbox to the queue. First the queue, then our mark:
// if we stop in between, the message is sent twice, but never lost. false: see Pass.
func sendFreed(ctx context.Context, logger *slog.Logger, db CourtsDB, q Queue, now time.Time) (ok bool) {
	list, err := db.OutboxToSend(ctx, messagesPerPass)
	if err != nil {
		logger.Error("worker: outbox", "err", err)
		return false
	}
	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout) // for all of them together
	defer cancel()
	sent := 0
	for _, f := range list {
		err := q.Send(sendCtx, f)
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
	return sent == len(list)
}

// giveCourts reads the messages about freed courts and gives the courts to the waiting
// list. First the court, then the message is deleted: if we stop in between, it comes
// again and there is nobody left to serve. The other order could lose the court for good.
// A message that has failed is not deleted: SQS shows it again in 30 seconds, for 4 days.
func giveCourts(ctx context.Context, logger *slog.Logger, db CourtsDB, q Queue, now time.Time) (ok bool) {
	receiveCtx, cancel := context.WithTimeout(ctx, receiveTimeout)
	defer cancel()
	list, err := q.Receive(receiveCtx)
	if err != nil { // there may be good messages all the same
		logger.Error("worker: read the queue", "err", err)
	}
	ok = err == nil
	for _, m := range list {
		given, err := db.GiveFreedCourts(ctx, m.Court.ClubID, now)
		if err != nil {
			logger.Error("worker: give a freed court", "message", m.Court.ID, "err", err)
			ok = false
			continue
		}
		for _, g := range given {
			// The notification, for now only here, owner's decision.
			logger.Info("notify: a court is held for you, pay for it", "user", g.UserID, "booking", g.Booking.ID,
				"courts", g.Booking.CourtIDs, "start", g.Booking.Start, "end", g.Booking.End, "pay_before", g.Booking.HeldUntil)
		}
		if err := q.Delete(ctx, m.Receipt); err != nil {
			logger.Error("worker: delete a message", "message", m.Court.ID, "err", err)
			ok = false
		}
	}
	return ok
}
