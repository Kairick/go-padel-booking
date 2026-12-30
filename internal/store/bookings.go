package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Kairick/go-padel-booking/internal/availability"
)

// ErrTimeTaken means one of the courts already has a booking that overlaps the time.
// The rule lives in the database: constraint booking_courts_no_overlap,
// migrations/000002_create_bookings.up.sql.
var ErrTimeTaken = errors.New("time is already taken")

// ErrUnknownUser means there is no such user. Not ErrNotFound: that one is about
// the club and the court, and the client must be told a different thing.
var ErrUnknownUser = errors.New("unknown user")

// ErrKeyUsed means the user already has a booking with this idempotency key:
// the request is a repeat. BookingByKey returns that booking.
var ErrKeyUsed = errors.New("idempotency key is already used")

// ErrBadCourts means the list of courts is empty or names a court twice.
var ErrBadCourts = errors.New("courts must be given, each of them once")

// ErrNoPrice means the club has not set its price, so it takes no bookings yet.
var ErrNoPrice = errors.New("the club has no price")

// ErrLost means the booking is paid, but it was cancelled or expired before that and
// cannot be given back.
var ErrLost = errors.New("the booking is lost")

// ErrTooLate means the booking starts too soon to be cancelled, or has started.
var ErrTooLate = errors.New("too late to cancel")

// Values of bookings.status.
const (
	StatusHeld      = "held"      // waits for payment, takes its courts until held_until
	StatusConfirmed = "confirmed" // takes its courts
	StatusCancelled = "cancelled"
	StatusExpired   = "expired" // a hold nobody paid for in time
)

// NewBooking is what CreateBooking needs: user UserID books one or more
// courts of a club for [Start, End). A struct, not six parameters: three ids in a row are easy to
// swap, and the compiler would not notice (↔ keyword arguments).
type NewBooking struct {
	UserID     int64
	Key        uuid.UUID // idempotency key: the same in a repeat of the same request
	ClubID     int64
	CourtIDs   []int64 // in any order
	Start, End time.Time
}

// CreateBooking holds all the courts or none for availability.HoldFor from now, and
// returns the booking. Holds of others that are overdue do not count. Errors:
// ErrTimeTaken; ErrKeyUsed; ErrUnknownUser; ErrBadCourts; ErrNoPrice; ErrNotFound if there is no
// such club or the club does not have one of the courts. Opening hours are not checked here.
func (s *Store) CreateBooking(ctx context.Context, req NewBooking, now time.Time) (Booking, error) {
	// Checked here because the database would accept a booking without courts.
	courts := slices.Clone(req.CourtIDs) // the caller's slice stays as it is
	slices.Sort(courts)                  // Compact drops only neighbours
	if len(courts) == 0 || len(slices.Compact(courts)) != len(req.CourtIDs) {
		return Booking{}, fmt.Errorf("create booking: courts %v: %w", req.CourtIDs, ErrBadCourts)
	}

	// A booking is several rows, all written in one transaction: all or nothing.
	tx, err := s.pool.Begin(ctx) // takes one connection from the pool
	if err != nil {
		return Booking{}, fmt.Errorf("create booking: begin: %w", err)
	}
	// Runs on every return: undoes the inserts and gives the connection back.
	// After a successful Commit it does nothing (returns ErrTxClosed, ignored).
	// If ctx is already cancelled, pgx closes the connection instead, and the
	// server rolls back by itself.
	defer func() { _ = tx.Rollback(ctx) }()

	// All queries go through tx, not s.pool: the pool would run them on another
	// connection, outside this transaction.

	// Lock the court rows until the end of the transaction: parallel bookings of
	// one court go one by one. Without it nothing is sold twice (the constraint
	// holds), but they deadlock on the constraint and wait a second or more.
	// ORDER BY: rows are locked one after another in this order. Everybody goes from
	// the smallest id up, so two bookings never hold what the other one waits for.
	// Any other code that locks several courts must use the same order.
	// NO KEY: does not block inserts that only reference the court.
	tag, err := tx.Exec(ctx,
		`SELECT id FROM courts WHERE id = ANY($1) AND club_id = $2 ORDER BY id FOR NO KEY UPDATE`,
		req.CourtIDs, req.ClubID)
	if err != nil {
		return Booking{}, fmt.Errorf("create booking: lock courts %v: %w", req.CourtIDs, err)
	}
	if tag.RowsAffected() != int64(len(req.CourtIDs)) { // for a SELECT: the number of rows found
		return Booking{}, fmt.Errorf("create booking: club %d, courts %v: %w", req.ClubID, req.CourtIDs, ErrNotFound)
	}

	b, err := insertHold(ctx, tx, req, now)
	if err != nil {
		return Booking{}, fmt.Errorf("create booking: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Booking{}, fmt.Errorf("create booking: commit: %w", err)
	}
	return b, nil
}

// insertHold writes the booking and its courts in the transaction of the caller, who has
// locked the courts and checked that each of them is given once.
func insertHold(ctx context.Context, tx pgx.Tx, req NewBooking, now time.Time) (Booking, error) {
	// The sum is stored in the booking: a later change of the price does not touch it.
	var amount *int64 // nil if the column is NULL
	var currency *string
	err := tx.QueryRow(ctx, `SELECT price_per_hour, currency FROM clubs WHERE id = $1`, req.ClubID).Scan(&amount, &currency)
	if err != nil {
		return Booking{}, fmt.Errorf("price of club %d: %w", req.ClubID, err)
	}
	price := toMoney(amount, currency)
	if price == nil {
		return Booking{}, fmt.Errorf("club %d: %w", req.ClubID, ErrNoPrice)
	}
	price.Amount *= int64(len(req.CourtIDs)) * int64(req.End.Sub(req.Start)/time.Hour)

	if err := expireHolds(ctx, tx, req, now); err != nil {
		return Booking{}, err
	}

	// The key is stored by the same INSERT as the booking: there is no moment when
	// one exists without the other. A parallel request with the same key waits here
	// until this transaction ends, then gets ErrKeyUsed (or books, if we rolled back).
	b := Booking{Status: StatusHeld, ClubID: req.ClubID, CourtIDs: slices.Sorted(slices.Values(req.CourtIDs)), Start: req.Start, End: req.End, Price: price}
	err = tx.QueryRow(ctx,
		`INSERT INTO bookings (club_id, user_id, idempotency_key, status, held_until, amount, currency)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, held_until`,
		req.ClubID, req.UserID, req.Key, b.Status, now.Add(availability.HoldFor), price.Amount, price.Currency,
	).Scan(&b.ID, &b.HeldUntil) // as stored: the database cuts nanoseconds
	if err != nil {
		return Booking{}, fmt.Errorf("club %d, user %d: %w", req.ClubID, req.UserID, bookingError(err))
	}
	// unnest turns the array into rows, one per court. The casts are needed: in a
	// SELECT, unlike VALUES, PostgreSQL does not take the types from the table.
	_, err = tx.Exec(ctx,
		`INSERT INTO booking_courts (booking_id, court_id, club_id, status, starts_at, ends_at)
		 SELECT $1::bigint, unnest($2::bigint[]), $3::bigint, $4::text, $5::timestamptz, $6::timestamptz`,
		b.ID, req.CourtIDs, req.ClubID, b.Status, req.Start, req.End)
	if err != nil {
		return Booking{}, fmt.Errorf("club %d, courts %v: %w", req.ClubID, req.CourtIDs, bookingError(err))
	}
	return b, nil
}

// expireHolds marks as expired the overdue holds that are in the way of req, so
// that booking_courts_no_overlap lets it in. The constraint cannot do it by itself:
// it sees only the status, not the time. Runs in the transaction of the booking: if
// the booking fails, the holds stay as they were, overdue, for the next one. All their
// courts go to the outbox: the new booking may take only some of them.
func expireHolds(ctx context.Context, tx pgx.Tx, req NewBooking, now time.Time) error {
	// The courts are locked, but an overdue hold may also have other courts, whose
	// bookings run in parallel and remove the same hold. ORDER BY ... FOR UPDATE:
	// everybody locks the holds from the smallest id up, against deadlocks, as with
	// the courts. Whoever waited sees that the status has changed and skips the row.
	rows, err := tx.Query(ctx,
		`UPDATE bookings SET status = 'expired', updated_at = now()
		 WHERE id IN (
			SELECT b.id FROM bookings b
			WHERE b.status = 'held' AND b.held_until <= $1
			  AND b.id IN (SELECT bc.booking_id FROM booking_courts bc
				WHERE bc.court_id = ANY($2) AND bc.status IN ('held', 'confirmed')
				  AND tstzrange(bc.starts_at, bc.ends_at) && tstzrange($3, $4))
			ORDER BY b.id FOR UPDATE)
		 RETURNING id`,
		now, req.CourtIDs, req.Start, req.End)
	if err != nil {
		return fmt.Errorf("expire holds on courts %v: %w", req.CourtIDs, err)
	}
	expired, err := pgx.CollectRows(rows, pgx.RowTo[int64]) // reads all ids and closes rows
	if err != nil {
		return fmt.Errorf("expire holds on courts %v: %w", req.CourtIDs, err)
	}
	return addFreedCourts(ctx, tx, expired...)
}

// ExpireOverdueHolds marks as expired all holds that are overdue at the moment now
// and returns their number. expireHolds removes only the holds in the way of a new
// booking; this one is for the rest, and the background worker calls it.
func (s *Store) ExpireOverdueHolds(ctx context.Context, now time.Time) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("expire overdue holds: begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// SKIP LOCKED: a hold locked by somebody else is being expired or cancelled right
	// now, so there is no need to wait for it. If they roll back, the next call takes it.
	// Never waiting for a hold also means no deadlocks, so no ORDER BY here.
	rows, err := tx.Query(ctx,
		`UPDATE bookings SET status = 'expired', updated_at = now()
		 WHERE id IN (
			SELECT id FROM bookings
			WHERE status = 'held' AND held_until <= $1
			FOR UPDATE SKIP LOCKED)
		 RETURNING id`, now)
	if err != nil {
		return 0, fmt.Errorf("expire overdue holds: %w", err)
	}
	expired, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, fmt.Errorf("expire overdue holds: %w", err)
	}
	if err := addFreedCourts(ctx, tx, expired...); err != nil {
		return 0, fmt.Errorf("expire overdue holds: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("expire overdue holds: commit: %w", err)
	}
	return int64(len(expired)), nil
}

// bookingError turns a violated constraint into our error by its name;
// any other error is returned as it is.
func bookingError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.ConstraintName {
	case "booking_courts_no_overlap":
		return ErrTimeTaken
	case "bookings_user_fk":
		return ErrUnknownUser
	case "bookings_user_key_unique":
		return ErrKeyUsed
	}
	return err
}

// Booking is a stored booking.
type Booking struct {
	ID         int64
	Status     string
	ClubID     int64
	CourtIDs   []int64 // by id
	Start, End time.Time
	HeldUntil  *time.Time // the end of the hold, also a past one; nil if there was none
	Price      *Money     // of the whole booking; nil: booked before prices existed
}

// BookingByKey returns the user's booking made with this idempotency key, or ErrNotFound.
// A hold overdue at the moment now is returned as expired, though the database may
// still say held: nobody has needed its courts yet (expireHolds).
func (s *Store) BookingByKey(ctx context.Context, userID int64, key uuid.UUID, now time.Time) (Booking, error) {
	var b Booking
	var amount *int64
	var currency *string
	err := s.pool.QueryRow(ctx,
		`SELECT b.id, CASE WHEN b.status = 'held' AND b.held_until <= $3 THEN 'expired' ELSE b.status END,
			b.club_id, array_agg(bc.court_id ORDER BY bc.court_id), bc.starts_at, bc.ends_at, b.held_until,
			b.amount, b.currency
		 FROM bookings b JOIN booking_courts bc ON bc.booking_id = b.id
		 WHERE b.user_id = $1 AND b.idempotency_key = $2
		 GROUP BY b.id, bc.starts_at, bc.ends_at`, userID, key, now,
	).Scan(&b.ID, &b.Status, &b.ClubID, &b.CourtIDs, &b.Start, &b.End, &b.HeldUntil, &amount, &currency)
	if errors.Is(err, pgx.ErrNoRows) {
		return Booking{}, fmt.Errorf("booking of user %d by key: %w", userID, ErrNotFound)
	}
	if err != nil {
		return Booking{}, fmt.Errorf("booking of user %d by key: %w", userID, err)
	}
	b.Price = toMoney(amount, currency)
	return b, nil
}

// UserBooking is a booking as its owner sees it: with names, not only ids.
type UserBooking struct {
	ID         int64
	Status     string
	ClubID     int64
	ClubName   string
	Location   *time.Location // the club's zone
	Courts     []Court        // by id, at least one
	Start, End time.Time      // any zone; Location is for showing them
	HeldUntil  *time.Time     // as in Booking
	Price      *Money         // as in Booking
	PageURL    string         // of the payment page; empty: nobody has asked to pay yet
	Refund     string         // RefundPending, RefundDone; empty: there is nothing to return
}

// Values of UserBooking.Refund.
const (
	RefundPending = "pending" // we owe the money, the worker will return it
	RefundDone    = "done"    // Stripe has accepted the refund
)

// PaymentPage is the page at Stripe where a booking is paid.
type PaymentPage struct {
	ID  string // Stripe's id
	URL string
}

// selectUserBooking reads the columns in the order of scanUserBooking. JOINs, not
// one more query per booking for the names (N+1). They give a row per court;
// groupUserBooking, which must follow the WHERE, makes it one row per booking, and
// array_agg collects its courts. Both arrays have the same ORDER BY: the first name
// belongs to the first id.
const selectUserBooking = `SELECT b.id, b.status, cl.id, cl.name, cl.timezone,
		array_agg(c.id ORDER BY c.id), array_agg(c.name ORDER BY c.id), bc.starts_at, bc.ends_at, b.held_until,
		b.amount, b.currency, coalesce(b.payment_page_url, ''),
		CASE WHEN b.refunded_at IS NOT NULL THEN 'done' WHEN b.refund_needed_at IS NOT NULL THEN 'pending' ELSE '' END
	FROM bookings b
	JOIN booking_courts bc ON bc.booking_id = b.id
	JOIN courts c ON c.id = bc.court_id
	JOIN clubs cl ON cl.id = b.club_id `

// The primary keys stand for all columns of bookings and clubs. All courts of a
// booking have the same time (CreateBooking), so it does not split the group.
const groupUserBooking = ` GROUP BY b.id, cl.id, bc.starts_at, bc.ends_at `

// scanUserBooking reads one row of selectUserBooking.
func scanUserBooking(row pgx.Row) (UserBooking, error) {
	var b UserBooking
	var tz string
	var ids []int64
	var names []string
	var amount *int64
	var currency *string
	err := row.Scan(&b.ID, &b.Status, &b.ClubID, &b.ClubName, &tz, &ids, &names, &b.Start, &b.End, &b.HeldUntil, &amount, &currency, &b.PageURL, &b.Refund)
	if err != nil {
		return UserBooking{}, err
	}
	b.Price = toMoney(amount, currency)
	for i, id := range ids { // ↔ zip(ids, names); the lengths are equal, one group gave both
		b.Courts = append(b.Courts, Court{ID: id, ClubID: b.ClubID, Name: names[i]})
	}
	if b.Location, err = loadLocation(tz); err != nil {
		return UserBooking{}, fmt.Errorf("club %d: %w", b.ClubID, err)
	}
	return b, nil
}

// ListUserBookings returns the user's bookings that end after now, confirmed or
// held and not overdue, the nearest first, or ErrUnknownUser. No bookings: an empty non-nil list.
func (s *Store) ListUserBookings(ctx context.Context, userID int64, now time.Time) ([]UserBooking, error) {
	// Bookings of a user are found by the index of bookings_user_key_unique:
	// user_id is its first column.
	rows, err := s.pool.Query(ctx, selectUserBooking+
		`WHERE b.user_id = $1 AND bc.ends_at > $2
		   AND (b.status = 'confirmed' OR b.status = 'held' AND b.held_until > $2)`+
		groupUserBooking+`ORDER BY bc.starts_at, b.id`, userID, now)
	if err != nil {
		return nil, fmt.Errorf("list bookings of user %d: %w", userID, err)
	}
	defer rows.Close()

	list := []UserBooking{}
	for rows.Next() {
		b, err := scanUserBooking(rows)
		if err != nil {
			return nil, fmt.Errorf("list bookings of user %d: %w", userID, err)
		}
		list = append(list, b)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list bookings of user %d: %w", userID, err)
	}
	if len(list) == 0 {
		// No bookings, or no such user?
		if err := s.checkUser(ctx, userID); err != nil {
			return nil, fmt.Errorf("list bookings: %w", err)
		}
	}
	return list, nil
}

// checkUser returns ErrUnknownUser if there is no such user.
func (s *Store) checkUser(ctx context.Context, userID int64) error {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, userID).Scan(&exists)
	if err != nil {
		return fmt.Errorf("check user %d: %w", userID, err)
	}
	if !exists {
		return fmt.Errorf("user %d: %w", userID, ErrUnknownUser)
	}
	return nil
}

// GetUserBooking returns one booking of the user in any status, or ErrUnknownUser, or
// ErrNotFound (somebody else's is not told apart from a missing one). An overdue hold
// may still be held: check HeldUntil.
func (s *Store) GetUserBooking(ctx context.Context, userID, id int64) (UserBooking, error) {
	b, err := scanUserBooking(s.pool.QueryRow(ctx, selectUserBooking+
		`WHERE b.id = $1 AND b.user_id = $2`+groupUserBooking, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		if err := s.checkUser(ctx, userID); err != nil {
			return UserBooking{}, fmt.Errorf("booking %d: %w", id, err)
		}
		return UserBooking{}, fmt.Errorf("booking %d of user %d: %w", id, userID, ErrNotFound)
	}
	if err != nil {
		return UserBooking{}, fmt.Errorf("booking %d: %w", id, err)
	}
	return b, nil
}

// SavePaymentPage stores the payment page in the booking, or returns ErrNotFound. The
// status does not matter: if the booking was cancelled while Stripe was making the page,
// we must still know the page to close it.
func (s *Store) SavePaymentPage(ctx context.Context, bookingID int64, page PaymentPage) error {
	tag, err := s.pool.Exec(ctx,
		`UPDATE bookings SET payment_page_id = $2, payment_page_url = $3, updated_at = now() WHERE id = $1`,
		bookingID, page.ID, page.URL)
	if err != nil {
		return fmt.Errorf("save payment page of booking %d: %w", bookingID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("save payment page of booking %d: %w", bookingID, ErrNotFound)
	}
	return nil
}

// RefundsNeeded returns at most limit paid pages whose money must be returned.
func (s *Store) RefundsNeeded(ctx context.Context, limit int) ([]LostPage, error) {
	// In random order: refunds that always fail must not keep the others out for good.
	rows, err := s.pool.Query(ctx,
		`SELECT id, payment_page_id FROM bookings
		 WHERE refund_needed_at IS NOT NULL AND refunded_at IS NULL
		 ORDER BY random() LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("refunds needed: %w", err)
	}
	pages, err := pgx.CollectRows(rows, pgx.RowToStructByPos[LostPage])
	if err != nil {
		return nil, fmt.Errorf("refunds needed: %w", err)
	}
	return pages, nil
}

// MarkRefunded remembers that Stripe has accepted the refund.
func (s *Store) MarkRefunded(ctx context.Context, bookingID int64, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE bookings SET refunded_at = $2, updated_at = now() WHERE id = $1`, bookingID, now)
	if err != nil {
		return fmt.Errorf("mark booking %d refunded: %w", bookingID, err)
	}
	return nil
}

// LostPage is the payment page of a booking that is expired or cancelled.
type LostPage struct {
	BookingID int64
	PageID    string
}

// PagesToClose returns at most limit pages of lost bookings that are not closed yet.
// Holds that ended at heldAfter or before are left out: Stripe has closed their pages itself.
func (s *Store) PagesToClose(ctx context.Context, heldAfter time.Time, limit int) ([]LostPage, error) {
	// The conditions are written as in bookings_page_to_close_idx, or it is not used.
	rows, err := s.pool.Query(ctx,
		`SELECT id, payment_page_id FROM bookings
		 WHERE status IN ('expired', 'cancelled') AND payment_page_id IS NOT NULL AND payment_page_closed_at IS NULL
		   AND held_until > $1
		 ORDER BY held_until LIMIT $2`, heldAfter, limit)
	if err != nil {
		return nil, fmt.Errorf("pages to close: %w", err)
	}
	pages, err := pgx.CollectRows(rows, pgx.RowToStructByPos[LostPage])
	if err != nil {
		return nil, fmt.Errorf("pages to close: %w", err)
	}
	return pages, nil
}

// MarkPageClosed remembers that the page of the booking needs no closing any more.
func (s *Store) MarkPageClosed(ctx context.Context, bookingID int64, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE bookings SET payment_page_closed_at = $2, updated_at = now() WHERE id = $1`, bookingID, now)
	if err != nil {
		return fmt.Errorf("mark the page of booking %d closed: %w", bookingID, err)
	}
	return nil
}

// ConfirmBooking confirms the booking that was paid on this page: a held one, or an
// expired one if its courts are still free and it has not started. Confirmed before: nothing
// changes, Stripe may send one message twice. Errors: ErrLost: the booking is marked, and
// the worker will return the money; ErrNotFound if there is no such booking with this page.
func (s *Store) ConfirmBooking(ctx context.Context, id int64, pageID string, now time.Time) error {
	// A hold that is overdue but still held is confirmed too: its courts are not given to
	// anybody yet. The page is paid, so the worker has nothing to close.
	tag, err := s.pool.Exec(ctx,
		`UPDATE bookings SET status = 'confirmed', payment_page_closed_at = $3, updated_at = now()
		 WHERE id = $1 AND payment_page_id = $2 AND status = 'held'`, id, pageID, now)
	if err != nil {
		return fmt.Errorf("confirm booking %d: %w", id, err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	err = s.confirmExpired(ctx, id, pageID, now)
	if errors.Is(err, ErrLost) {
		if markErr := s.markRefundNeeded(ctx, id, now); markErr != nil {
			err = markErr // not ErrLost: the debt is not written down, so the caller must try again
		}
	}
	if err != nil {
		return fmt.Errorf("confirm booking %d, page %s: %w", id, pageID, err)
	}
	return nil
}

// markRefundNeeded writes down that the money for a lost booking must be returned. The
// first mark stays. The page is paid, so the worker has nothing to close.
func (s *Store) markRefundNeeded(ctx context.Context, id int64, now time.Time) error {
	// The status is checked again: the same event, sent twice, may have confirmed the
	// booking since. confirmExpired checks the mark in the same way, so it is never both.
	_, err := s.pool.Exec(ctx,
		`UPDATE bookings SET refund_needed_at = $2, payment_page_closed_at = $2, updated_at = now()
		 WHERE id = $1 AND status IN ('expired', 'cancelled') AND refund_needed_at IS NULL`, id, now)
	if err != nil {
		return fmt.Errorf("mark refund needed: %w", err)
	}
	return nil
}

// confirmExpired is ConfirmBooking for a booking that is not held any more.
func (s *Store) confirmExpired(ctx context.Context, id int64, pageID string, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// The courts are taken again, so everything goes as in CreateBooking: first the
	// courts are locked, from the smallest id up. Until the end of the transaction nobody
	// books them, and the same event sent twice waits here.
	_, err = tx.Exec(ctx,
		`SELECT id FROM courts WHERE id IN (SELECT court_id FROM booking_courts WHERE booking_id = $1)
		 ORDER BY id FOR NO KEY UPDATE`, id)
	if err != nil {
		return fmt.Errorf("lock courts: %w", err)
	}
	var status string
	var again NewBooking // what is booked again: only the fields that expireHolds needs
	err = tx.QueryRow(ctx,
		`SELECT b.status, array_agg(bc.court_id), bc.starts_at, bc.ends_at
		 FROM bookings b JOIN booking_courts bc ON bc.booking_id = b.id
		 WHERE b.id = $1 AND b.payment_page_id = $2
		 GROUP BY b.id, bc.starts_at, bc.ends_at`, id, pageID,
	).Scan(&status, &again.CourtIDs, &again.Start, &again.End)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrNotFound
	case err != nil:
		return err
	case status == StatusConfirmed:
		return nil
	case status != StatusExpired: // cancelled: the customer does not want it any more
		return fmt.Errorf("%s: %w", status, ErrLost)
	case !again.Start.After(now):
		return fmt.Errorf("has started: %w", ErrLost)
	}

	if err := expireHolds(ctx, tx, again, now); err != nil {
		return err
	}
	// Are the courts free? Not asked: booking_courts_no_overlap refuses if they are not.
	// The status is checked again: the customer may have cancelled since we read it. A
	// booking marked for a refund stays lost, or the customer gets both the court and the money.
	tag, err := tx.Exec(ctx,
		`UPDATE bookings SET status = 'confirmed', payment_page_closed_at = $2, updated_at = now()
		 WHERE id = $1 AND status = 'expired' AND refund_needed_at IS NULL`, id, now)
	if err = bookingError(err); errors.Is(err, ErrTimeTaken) {
		return fmt.Errorf("%w: %w", ErrLost, err)
	}
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("cancelled just now or to be refunded: %w", ErrLost)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// CancelBooking cancels the user's booking if it starts at startsFrom or later,
// and returns it. If it was paid, all the money will be returned (RefundsNeeded). A hold
// is cancelled whenever it starts: nobody has paid yet.
// An expired one is cancelled too: if its payment comes late, the customer gets the money
// back, not the court. Already cancelled: returned as it is, nothing changes. Errors:
// ErrTooLate; ErrUnknownUser; ErrNotFound if the user has no such booking
// (somebody else's is not told apart from a missing one).
func (s *Store) CancelBooking(ctx context.Context, userID, id int64, startsFrom time.Time) (UserBooking, error) {
	err := s.cancel(ctx, userID, id, startsFrom)
	if errors.Is(err, ErrNotFound) { // or is there no such user?
		if userErr := s.checkUser(ctx, userID); userErr != nil {
			err = userErr
		}
	}
	if err != nil {
		return UserBooking{}, fmt.Errorf("cancel booking %d: %w", id, err)
	}
	// The transaction is over: this reads through the pool, on any connection.
	b, err := s.GetUserBooking(ctx, userID, id)
	if err != nil {
		return UserBooking{}, fmt.Errorf("cancel booking: %w", err)
	}
	return b, nil
}

// cancel is the transaction of CancelBooking.
func (s *Store) cancel(ctx context.Context, userID, id int64, startsFrom time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// FOR UPDATE locks the booking until the end of the transaction: a payment that
	// comes right now waits, so what we have read stays true while we decide.
	var status string
	var pageID *string
	var start time.Time // the same for all its courts
	err = tx.QueryRow(ctx,
		`SELECT status, payment_page_id, (SELECT min(starts_at) FROM booking_courts WHERE booking_id = b.id)
		 FROM bookings b WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID,
	).Scan(&status, &pageID, &start)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}

	if status == StatusCancelled {
		return nil // a repeat
	}
	if status == StatusConfirmed && start.Before(startsFrom) {
		return ErrTooLate
	}
	// The courts get the new status from the foreign key (ON UPDATE CASCADE).
	if _, err := tx.Exec(ctx, `UPDATE bookings SET status = 'cancelled', updated_at = now() WHERE id = $1`, id); err != nil {
		return err
	}
	// Paid. No page: confirmed before payments existed, there is nothing to return.
	if status == StatusConfirmed && pageID != nil {
		if _, err := tx.Exec(ctx, `UPDATE bookings SET refund_needed_at = now() WHERE id = $1`, id); err != nil {
			return fmt.Errorf("refund: %w", err)
		}
	}
	if status != StatusExpired { // an expired one freed its courts before
		if err := addFreedCourts(ctx, tx, id); err != nil {
			return err
		}
	}
	// The cancel, the refund and the messages are stored together or not at all.
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	return nil
}

// ListBusy returns the time of the club's courts that is booked or held at the moment
// now and overlaps during, by court id, in time order. A court without bookings is not in the map.
func (s *Store) ListBusy(ctx context.Context, clubID int64, during availability.Interval, now time.Time) (map[int64][]availability.Interval, error) {
	// The status list and the range are written exactly as in booking_courts_no_overlap:
	// only then does PostgreSQL use the index of that constraint. An overdue hold may
	// still have the status 'held', so its time is checked too.
	rows, err := s.pool.Query(ctx,
		`SELECT bc.court_id, bc.starts_at, bc.ends_at
		 FROM courts c JOIN booking_courts bc ON bc.court_id = c.id
			JOIN bookings b ON b.id = bc.booking_id
		 WHERE c.club_id = $1 AND bc.status IN ('held', 'confirmed')
		   AND (b.status = 'confirmed' OR b.held_until > $4)
		   AND tstzrange(bc.starts_at, bc.ends_at) && tstzrange($2, $3)
		 ORDER BY bc.starts_at`,
		clubID, during.Start, during.End, now)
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
