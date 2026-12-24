package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Kairick/go-padel-booking/internal/availability"
)

// ErrTimeTaken means the court already has a booking that overlaps the time.
// The rule lives in the database: constraint booking_courts_no_overlap,
// migrations/000002_create_bookings.up.sql.
var ErrTimeTaken = errors.New("time is already taken")

// CreateBooking books one court of a club for [start, end) and returns the
// booking id. Errors: ErrTimeTaken; ErrNotFound if there is no such club or the
// club has no such court. Opening hours are not checked here.
func (s *Store) CreateBooking(ctx context.Context, clubID, courtID int64, start, end time.Time) (int64, error) {
	// A booking is two rows, so both are written in one transaction: all or nothing.
	tx, err := s.pool.Begin(ctx) // takes one connection from the pool
	if err != nil {
		return 0, fmt.Errorf("create booking: begin: %w", err)
	}
	// Runs on every return: undoes the inserts and gives the connection back.
	// After a successful Commit it does nothing (returns ErrTxClosed, ignored).
	// If ctx is already cancelled, pgx closes the connection instead, and the
	// server rolls back by itself.
	defer func() { _ = tx.Rollback(ctx) }()

	// All queries go through tx, not s.pool: the pool would run them on another
	// connection, outside this transaction.

	// Lock the court row until the end of the transaction: parallel bookings of
	// one court go one by one. Without it nothing is sold twice (the constraint
	// holds), but they deadlock on the constraint and wait a second or more.
	// NO KEY: does not block inserts that only reference the court.
	var locked int64
	err = tx.QueryRow(ctx,
		`SELECT id FROM courts WHERE id = $1 AND club_id = $2 FOR NO KEY UPDATE`, courtID, clubID,
	).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("create booking: club %d, court %d: %w", clubID, courtID, ErrNotFound)
	}
	if err != nil {
		return 0, fmt.Errorf("create booking: lock court %d: %w", courtID, err)
	}

	var id int64
	var status string
	err = tx.QueryRow(ctx,
		`INSERT INTO bookings (club_id) VALUES ($1) RETURNING id, status`, clubID,
	).Scan(&id, &status)
	if err != nil {
		return 0, fmt.Errorf("create booking: club %d: %w", clubID, err)
	}
	_, err = tx.Exec(ctx,
		`INSERT INTO booking_courts (booking_id, court_id, club_id, status, starts_at, ends_at)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		id, courtID, clubID, status, start, end)
	if err != nil {
		return 0, fmt.Errorf("create booking: club %d, court %d: %w", clubID, courtID, bookingError(err))
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("create booking: commit: %w", err)
	}
	return id, nil
}

// bookingError turns a violated booking_courts_no_overlap into ErrTimeTaken;
// any other error is returned as it is.
func bookingError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.ConstraintName == "booking_courts_no_overlap" {
		return ErrTimeTaken
	}
	return err
}

// ListBusy returns the booked time of the club's courts that overlaps during,
// by court id, in time order. A court without bookings is not in the map.
func (s *Store) ListBusy(ctx context.Context, clubID int64, during availability.Interval) (map[int64][]availability.Interval, error) {
	// The time condition is written exactly as in booking_courts_no_overlap:
	// only then does PostgreSQL use the index of that constraint.
	rows, err := s.pool.Query(ctx,
		`SELECT bc.court_id, bc.starts_at, bc.ends_at
		 FROM courts c JOIN booking_courts bc ON bc.court_id = c.id
		 WHERE c.club_id = $1 AND bc.status <> 'cancelled'
		   AND tstzrange(bc.starts_at, bc.ends_at) && tstzrange($2, $3)
		 ORDER BY bc.starts_at`,
		clubID, during.Start, during.End)
	if err != nil {
		return nil, fmt.Errorf("list busy time of club %d: %w", clubID, err)
	}
	defer rows.Close()

	busy := map[int64][]availability.Interval{}
	for rows.Next() {
		var courtID int64
		var booked availability.Interval
		if err := rows.Scan(&courtID, &booked.Start, &booked.End); err != nil {
			return nil, fmt.Errorf("list busy time of club %d: %w", clubID, err)
		}
		busy[courtID] = append(busy[courtID], booked)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list busy time of club %d: %w", clubID, err)
	}
	return busy, nil
}
