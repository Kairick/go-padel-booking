package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// addFreedCourts writes to the outbox that the courts of these bookings became free,
// one message per court. Whoever moves a booking from held or confirmed to another
// status must call it in the same transaction: both are stored, or neither.
func addFreedCourts(ctx context.Context, tx pgx.Tx, bookingIDs ...int64) error {
	if len(bookingIDs) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx,
		`INSERT INTO outbox (club_id, court_id, starts_at, ends_at)
		 SELECT club_id, court_id, starts_at, ends_at FROM booking_courts
		 WHERE booking_id = ANY($1) ORDER BY booking_id, court_id`, bookingIDs)
	if err != nil {
		return fmt.Errorf("add freed courts of bookings %v: %w", bookingIDs, err)
	}
	return nil
}
