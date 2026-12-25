package store

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"
)

// The rules of the bookings tables, checked with plain SQL: they must hold
// whatever the Go code does.

func insertBooking(t *testing.T, clubID int64) int64 {
	t.Helper()
	var id int64
	err := testStore.pool.QueryRow(context.Background(),
		`INSERT INTO bookings (club_id, user_id, idempotency_key, status) VALUES ($1, $2, $3, 'confirmed') RETURNING id`,
		clubID, insertUser(t, "Any"), uuid.New()).Scan(&id)
	if err != nil {
		t.Fatalf("insert booking: %v", err)
	}
	return id
}

// bookCourt adds a court to a booking; club and status are copied from the booking.
func bookCourt(bookingID, courtID int64, start, end time.Time) error {
	_, err := testStore.pool.Exec(context.Background(),
		`INSERT INTO booking_courts (booking_id, court_id, club_id, status, starts_at, ends_at)
		 SELECT id, $2, club_id, status, $3, $4 FROM bookings WHERE id = $1`,
		bookingID, courtID, start, end)
	return err
}

func setStatus(bookingID int64, status string) error {
	_, err := testStore.pool.Exec(context.Background(),
		`UPDATE bookings SET status = $2, updated_at = now() WHERE id = $1`, bookingID, status)
	return err
}

// violated returns the name of the constraint that rejected the query, "" if none did.
func violated(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.ConstraintName == "" {
		t.Fatalf("not a constraint violation: %v", err)
	}
	return pgErr.ConstraintName
}

// at is a time on one fixed day.
func at(hour, minute int) time.Time {
	return time.Date(2026, 12, 25, hour, minute, 0, 0, time.UTC)
}

func TestBookingCourtsRules(t *testing.T) {
	const overlap = "booking_courts_no_overlap"
	tests := []struct {
		name       string
		otherCourt bool
		start, end time.Time
		want       string
	}{
		{"same time", false, at(10, 0), at(12, 0), overlap},
		{"second hour only", false, at(11, 0), at(12, 0), overlap},
		{"starts before, ends inside", false, at(9, 0), at(11, 0), overlap},
		{"covers it", false, at(9, 0), at(13, 0), overlap},
		{"off the grid", false, at(11, 30), at(12, 30), overlap},
		{"right before", false, at(9, 0), at(10, 0), ""},
		{"right after", false, at(12, 0), at(13, 0), ""},
		{"same time, other court", true, at(10, 0), at(12, 0), ""},
		{"empty", false, at(15, 0), at(15, 0), "booking_courts_ends_after_starts"},
		{"90 minutes", false, at(15, 0), at(16, 30), "booking_courts_whole_hours"},
		{"an hour and 0.4 s", false, at(15, 0), at(16, 0).Add(400 * time.Millisecond), "booking_courts_whole_hours"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			club := insertClub(t, "Rules", "Asia/Tbilisi", "08:00", "22:00")
			court, other := insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")
			if err := bookCourt(insertBooking(t, club), court, at(10, 0), at(12, 0)); err != nil {
				t.Fatal(err)
			}
			if tt.otherCourt {
				court = other
			}
			err := bookCourt(insertBooking(t, club), court, tt.start, tt.end)
			if got := violated(t, err); got != tt.want {
				t.Errorf("violated %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBookingCourtOfAnotherClub(t *testing.T) {
	club := insertClub(t, "Ours", "Asia/Tbilisi", "08:00", "22:00")
	foreign := insertCourt(t, insertClub(t, "Theirs", "Asia/Tbilisi", "08:00", "22:00"), "Court 1")
	err := bookCourt(insertBooking(t, club), foreign, at(10, 0), at(11, 0))
	if got := violated(t, err); got != "booking_courts_court_fk" {
		t.Errorf("violated %q, want booking_courts_court_fk", got)
	}
}

func TestBookingRequiredColumns(t *testing.T) {
	club, user := insertClub(t, "Nobody", "Asia/Tbilisi", "08:00", "22:00"), insertUser(t, "Anna")
	for column, insert := range map[string]string{
		"user_id":         `INSERT INTO bookings (club_id, idempotency_key, status) VALUES ($1, gen_random_uuid(), 'confirmed')`,
		"idempotency_key": `INSERT INTO bookings (club_id, user_id, status) VALUES ($1, ` + strconv.FormatInt(user, 10) + `, 'confirmed')`,
		"status":          `INSERT INTO bookings (club_id, user_id, idempotency_key) VALUES ($1, ` + strconv.FormatInt(user, 10) + `, gen_random_uuid())`,
	} {
		_, err := testStore.pool.Exec(context.Background(), insert, club)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23502" || pgErr.ColumnName != column { // not_null_violation
			t.Errorf("got %v, want %s to be required", err, column)
		}
	}
}

func TestHoldNeedsEnd(t *testing.T) {
	err := setStatus(insertBooking(t, insertClub(t, "Endless", "Asia/Tbilisi", "08:00", "22:00")), StatusHeld)
	if got := violated(t, err); got != "bookings_hold_has_end" {
		t.Errorf("violated %q, want bookings_hold_has_end", got)
	}
}

// Cancelling a booking frees all its courts; it cannot come back once the time is sold again.
func TestCancelledBookingFreesTime(t *testing.T) {
	club := insertClub(t, "Cancel", "Asia/Tbilisi", "08:00", "22:00")
	courts := []int64{insertCourt(t, club, "Court 1"), insertCourt(t, club, "Court 2")}
	first, second := insertBooking(t, club), insertBooking(t, club)
	for _, c := range courts {
		if err := bookCourt(first, c, at(10, 0), at(12, 0)); err != nil {
			t.Fatal(err)
		}
	}
	if err := setStatus(first, "cancelled"); err != nil {
		t.Fatal(err)
	}
	for _, c := range courts {
		if err := bookCourt(second, c, at(11, 0), at(12, 0)); err != nil {
			t.Errorf("court %d after cancelling: %v", c, err)
		}
	}
	if got := violated(t, setStatus(first, "confirmed")); got != "booking_courts_no_overlap" {
		t.Errorf("confirming again: violated %q, want booking_courts_no_overlap", got)
	}
}
