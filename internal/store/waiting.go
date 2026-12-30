package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrCourtFree means there is nothing to wait for: a court can be booked right now.
var ErrCourtFree = errors.New("a court is free at this time")

// NewWaiting is what JoinWaitingList needs: user UserID wants any one court of
// the club for the whole [Start, End).
type NewWaiting struct {
	UserID     int64
	ClubID     int64
	Start, End time.Time
}

// JoinWaitingList puts the user at the end of the queue and returns the id of the
// place. A repeat returns the same id: the place is kept. Errors: ErrCourtFree if a
// court is free for the whole time at the moment now (nobody is added then);
// ErrUnknownUser; ErrNotFound if there is no such club. Opening hours are not checked here.
func (s *Store) JoinWaitingList(ctx context.Context, req NewWaiting, now time.Time) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("join waiting list: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // see CreateBooking

	// First the place, then the look at the courts. The other way round, a court could
	// become free in between: we have seen it taken, and whoever gives it to the first
	// in the list has not seen us. The INSERT also locks the club row (FOR KEY SHARE,
	// because of the foreign key) until the end of the transaction. So task 5-3 must
	// lock the club FOR UPDATE before it reads the list: then it waits for us.
	//
	// DO UPDATE changes nothing, but unlike DO NOTHING it returns the id of the old row.
	var id int64
	err = tx.QueryRow(ctx,
		`INSERT INTO waiting_list (club_id, user_id, starts_at, ends_at) VALUES ($1, $2, $3, $4)
		 ON CONFLICT ON CONSTRAINT waiting_list_once DO UPDATE SET user_id = EXCLUDED.user_id
		 RETURNING id`,
		req.ClubID, req.UserID, req.Start, req.End).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("join waiting list: club %d, user %d: %w", req.ClubID, req.UserID, waitingError(err))
	}

	// Is there a court without a booking in the way? What counts as a booking: see ListBusy.
	var free bool
	err = tx.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1 FROM courts c WHERE c.club_id = $1 AND NOT EXISTS (
				SELECT 1 FROM booking_courts bc JOIN bookings b ON b.id = bc.booking_id
				WHERE bc.court_id = c.id AND bc.status IN ('held', 'confirmed')
				  AND (b.status = 'confirmed' OR b.held_until > $4)
				  AND tstzrange(bc.starts_at, bc.ends_at) && tstzrange($2, $3)))`,
		req.ClubID, req.Start, req.End, now).Scan(&free)
	if err != nil {
		return 0, fmt.Errorf("join waiting list: free courts of club %d: %w", req.ClubID, err)
	}
	if free { // the rollback removes a new place; an old one stays
		return 0, fmt.Errorf("join waiting list: club %d: %w", req.ClubID, ErrCourtFree)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("join waiting list: commit: %w", err)
	}
	return id, nil
}

// waitingError is bookingError for the constraints of waiting_list.
func waitingError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.ConstraintName {
	case "waiting_list_club_fk":
		return ErrNotFound
	case "waiting_list_user_fk":
		return ErrUnknownUser
	}
	return err
}
