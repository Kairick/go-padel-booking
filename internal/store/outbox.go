package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Kairick/go-padel-booking/internal/tracectx"
)

// addFreedCourts writes to the outbox that the courts of these bookings became free,
// one message per court. Whoever moves a booking from held or confirmed to another
// status must call it in the same transaction: both are stored, or neither. The trace of
// ctx is stored too: the request will be over when the message is sent.
func addFreedCourts(ctx context.Context, tx pgx.Tx, bookingIDs ...int64) error {
	if len(bookingIDs) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO outbox (club_id, court_id, starts_at, ends_at, traceparent)
		 SELECT club_id, court_id, starts_at, ends_at, NULLIF($2, '') FROM booking_courts
		 WHERE booking_id = ANY($1) ORDER BY booking_id, court_id`, bookingIDs, tracectx.String(ctx))
	if err != nil {
		return fmt.Errorf("add freed courts of bookings %v: %w", bookingIDs, err)
	}
	return nil
}

// FreedCourt is a message of the outbox: the court became free for [Start, End).
type FreedCourt struct {
	ID         int64
	ClubID     int64
	CourtID    int64
	Start, End time.Time
	Trace      string // where the trace goes on, see tracectx; empty if there is none
}

// OutboxToSend returns up to limit messages that are not sent yet, the oldest first.
func (s *Store) OutboxToSend(ctx context.Context, limit int) ([]FreedCourt, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, club_id, court_id, starts_at, ends_at, COALESCE(traceparent, '') FROM outbox
		 WHERE sent_at IS NULL ORDER BY id LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("outbox to send: %w", err)
	}
	defer rows.Close()

	var list []FreedCourt
	for rows.Next() {
		var f FreedCourt
		if err := rows.Scan(&f.ID, &f.ClubID, &f.CourtID, &f.Start, &f.End, &f.Trace); err != nil {
			return nil, fmt.Errorf("outbox to send: %w", err)
		}
		list = append(list, f)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("outbox to send: %w", err)
	}
	return list, nil
}

// MarkSent remembers that the queue has the message.
func (s *Store) MarkSent(ctx context.Context, id int64, now time.Time) error {
	if _, err := s.pool.Exec(ctx, `UPDATE outbox SET sent_at = $2 WHERE id = $1`, id, now); err != nil {
		return fmt.Errorf("mark message %d sent: %w", id, err)
	}
	return nil
}

// CountUnsent returns how many messages are not sent yet.
func (s *Store) CountUnsent(ctx context.Context) (int64, error) {
	var n int64
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM outbox WHERE sent_at IS NULL`).Scan(&n); err != nil {
		return 0, fmt.Errorf("count unsent: %w", err)
	}
	return n, nil
}
