package store

import (
	"context"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Kairick/go-padel-booking/internal/availability"
)

// place is a row of the waiting list.
type place struct {
	id, userID int64
	time       availability.Interval
}

// taken is a court that somebody has booked or holds.
type taken struct {
	courtID, userID int64
	time            availability.Interval
}

// Given is a court held for a person from the waiting list.
type Given struct {
	UserID  int64
	Booking Booking
}

// GiveFreedCourts is called when a court of the club became free for the time freed. It
// walks the waiting list from the beginning and holds a court, as CreateBooking does, for
// everybody for whom one is free for the whole time; they leave the list. Those who do not
// fit stay. All or nothing: after an error nothing is given, call it again. A repeat is
// harmless: the first call has removed those served from the list.
func (s *Store) GiveFreedCourts(ctx context.Context, clubID int64, freed availability.Interval, now time.Time) ([]Given, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("give freed courts: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	given, err := giveFreedCourts(ctx, tx, clubID, freed, now)
	if err != nil {
		return nil, fmt.Errorf("give freed courts: club %d: %w", clubID, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("give freed courts: commit: %w", err)
	}
	return given, nil
}

func giveFreedCourts(ctx context.Context, tx pgx.Tx, clubID int64, freed availability.Interval, now time.Time) ([]Given, error) {
	// First the courts, from the smallest id up, then the club: CreateBooking takes them in
	// this order too (the club through its foreign key). The other order is a deadlock.
	// The courts: nobody books while we choose. The club: we wait for those who are
	// joining the list right now, see JoinWaitingList.
	courts, err := queryRows(ctx, tx, pgx.RowTo[int64],
		`SELECT id FROM courts WHERE club_id = $1 ORDER BY id FOR NO KEY UPDATE`, clubID)
	if err != nil {
		return nil, fmt.Errorf("lock courts: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM clubs WHERE id = $1 FOR UPDATE`, clubID); err != nil {
		return nil, fmt.Errorf("lock club: %w", err)
	}

	places, err := queryRows(ctx, tx, func(row pgx.CollectableRow) (p place, err error) {
		err = row.Scan(&p.id, &p.userID, &p.time.Start, &p.time.End)
		return p, err
	}, `SELECT id, user_id, starts_at, ends_at FROM waiting_list
		WHERE club_id = $1 AND starts_at > $2 AND starts_at < $4 AND ends_at > $3
		ORDER BY id`, clubID, now, freed.Start, freed.End)
	if err != nil {
		return nil, fmt.Errorf("waiting list: %w", err)
	}
	if len(places) == 0 {
		return nil, nil
	}
	// A place may be longer than the freed time, by less than MaxHours on each side.
	around := availability.MaxHours * time.Hour
	busy, err := queryRows(ctx, tx, func(row pgx.CollectableRow) (t taken, err error) {
		err = row.Scan(&t.courtID, &t.userID, &t.time.Start, &t.time.End)
		return t, err
	}, `SELECT bc.court_id, b.user_id, bc.starts_at, bc.ends_at
		FROM booking_courts bc JOIN bookings b ON b.id = bc.booking_id
		WHERE bc.court_id = ANY($1) AND bc.status IN ('held', 'confirmed')
		  AND (b.status = 'confirmed' OR b.held_until > $2)
		  AND tstzrange(bc.starts_at, bc.ends_at) && tstzrange($3, $4)`,
		courts, now, freed.Start.Add(-around), freed.End.Add(around))
	if err != nil {
		return nil, fmt.Errorf("taken courts: %w", err)
	}

	var given []Given
	for _, p := range places {
		if !hasCourt(busy, p) {
			court, ok := freeCourt(courts, busy, p.time)
			if !ok {
				continue // keeps the place, the next one may fit
			}
			b, err := insertHold(ctx, tx, NewBooking{
				UserID: p.userID, Key: uuid.New(), ClubID: clubID, CourtIDs: []int64{court}, Start: p.time.Start, End: p.time.End,
			}, now)
			if err != nil {
				return nil, fmt.Errorf("place %d: %w", p.id, err)
			}
			given = append(given, Given{UserID: p.userID, Booking: b})
			busy = append(busy, taken{court, p.userID, p.time})
		}
		if _, err := tx.Exec(ctx, `DELETE FROM waiting_list WHERE id = $1`, p.id); err != nil {
			return nil, fmt.Errorf("remove place %d: %w", p.id, err)
		}
	}
	return given, nil
}

// hasCourt says whether the person has found a court without us: one booking for the
// whole time they wait for. Then they are removed from the list, owner's decision.
func hasCourt(busy []taken, p place) bool {
	return slices.ContainsFunc(busy, func(t taken) bool {
		return t.userID == p.userID && !t.time.Start.After(p.time.Start) && !t.time.End.Before(p.time.End)
	})
}

// freeCourt returns the first court that nobody has at any moment of the time.
func freeCourt(courts []int64, busy []taken, time availability.Interval) (int64, bool) {
	for _, court := range courts {
		if !slices.ContainsFunc(busy, func(t taken) bool {
			return t.courtID == court && t.time.Overlaps(time)
		}) {
			return court, true
		}
	}
	return 0, false
}

// queryRows runs the query and turns every row into a T.
func queryRows[T any](ctx context.Context, tx pgx.Tx, read pgx.RowToFunc[T], sql string, args ...any) ([]T, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, read) // also closes rows
}
