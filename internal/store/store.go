// Package store is the query layer: plain SQL through pgx, Go types out.
// The rest of the service does not see SQL (task 1-4, issue #23).
package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Kairick/go-padel-booking/internal/availability"
)

// ErrNotFound means the requested row does not exist.
var ErrNotFound = errors.New("not found")

// Store runs queries on a connection pool. One Store per process, like the pool.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a Store that uses pool.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Club is a row of the clubs table with its opening hours as a Schedule.
type Club struct {
	ID       int64
	Name     string
	Schedule availability.Schedule
	Address  *string // nil: not known
	Point    *Point  // nil: not known
	PerHour  *Money  // of one court; nil: no price yet, no bookings
}

// Money is a sum in whole units of the currency: 40 GEL, not 4000 tetri.
type Money struct {
	Amount   int64
	Currency string // ISO 4217, e.g. GEL
}

// toMoney joins two columns that may be NULL; the database allows only both or none.
func toMoney(amount *int64, currency *string) *Money {
	if amount == nil || currency == nil {
		return nil
	}
	return &Money{Amount: *amount, Currency: *currency}
}

// Point is a place on the map, in degrees.
type Point struct {
	Lat, Lon float64
}

// Court is a row of the courts table.
type Court struct {
	ID     int64
	ClubID int64
	Name   string
}

// selectClub is the start of every query for clubs; scanClub reads its columns.
const selectClub = `SELECT id, name, timezone, opens_at, closes_at, address, latitude, longitude,
	price_per_hour, currency FROM clubs `

func scanClub(row pgx.Row) (Club, error) {
	var (
		c             Club
		tz            string
		opens, closes pgtype.Time // time columns: microseconds since midnight, 24:00 included
		lat, lon      *float64    // NULL → nil
		perHour       *int64
		currency      *string
	)
	if err := row.Scan(&c.ID, &c.Name, &tz, &opens, &closes, &c.Address, &lat, &lon, &perHour, &currency); err != nil {
		return Club{}, err
	}
	loc, err := loadLocation(tz)
	if err != nil {
		return Club{}, fmt.Errorf("club %d: %w", c.ID, err)
	}
	c.Schedule = availability.Schedule{
		Location: loc,
		Open:     time.Duration(opens.Microseconds) * time.Microsecond,
		Close:    time.Duration(closes.Microseconds) * time.Microsecond,
	}
	if lat != nil && lon != nil { // the database allows only both or none
		c.Point = &Point{Lat: *lat, Lon: *lon}
	}
	c.PerHour = toMoney(perHour, currency)
	return c, nil
}

// GetClub returns the club with the given id, or ErrNotFound.
func (s *Store) GetClub(ctx context.Context, id int64) (Club, error) {
	c, err := scanClub(s.pool.QueryRow(ctx, selectClub+`WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Club{}, fmt.Errorf("club %d: %w", id, ErrNotFound)
	}
	if err != nil {
		return Club{}, fmt.Errorf("get club %d: %w", id, err)
	}
	return c, nil
}

// ListClubs returns all clubs by name. One club with a bad time zone fails the
// whole list: a club that silently disappears would be harder to notice.
func (s *Store) ListClubs(ctx context.Context) ([]Club, error) {
	rows, err := s.pool.Query(ctx, selectClub+`ORDER BY name, id`) // names may repeat
	if err != nil {
		return nil, fmt.Errorf("list clubs: %w", err)
	}
	defer rows.Close()

	clubs := []Club{}
	for rows.Next() {
		c, err := scanClub(rows)
		if err != nil {
			return nil, fmt.Errorf("list clubs: %w", err)
		}
		clubs = append(clubs, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list clubs: %w", err)
	}
	return clubs, nil
}

// loadLocation checks the club's time zone; the database does not.
// A club is a place, so its zone must be an IANA "Area/Location" name such as
// "Asia/Tbilisi". LoadLocation alone accepts more, all without an error:
// "" (UTC), "Local" (the server's own zone), and any zone file on the host,
// e.g. "posixrules" or "EST5EDT" (UTC−5), and "Etc/GMT+4", which is UTC−4:
// the sign in Etc/ names is inverted.
func loadLocation(name string) (*time.Location, error) {
	if !strings.Contains(name, "/") || strings.HasPrefix(name, "Etc/") {
		return nil, fmt.Errorf("time zone %q: want an IANA Area/Location name like Asia/Tbilisi", name)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("time zone %q: %w", name, err)
	}
	return loc, nil
}

// ListCourts returns the club's courts in creation order (by id).
// An unknown club and a club without courts both give an empty list:
// call GetClub first to tell them apart.
func (s *Store) ListCourts(ctx context.Context, clubID int64) ([]Court, error) {
	rows, err := s.pool.Query(ctx,
		`SELECT id, club_id, name FROM courts WHERE club_id = $1 ORDER BY id`, clubID)
	if err != nil {
		return nil, fmt.Errorf("list courts of club %d: %w", clubID, err)
	}
	defer rows.Close() // gives the connection back to the pool

	courts := []Court{}
	for rows.Next() {
		var c Court
		if err := rows.Scan(&c.ID, &c.ClubID, &c.Name); err != nil {
			return nil, fmt.Errorf("list courts of club %d: %w", clubID, err)
		}
		courts = append(courts, c)
	}
	// Next returns false both at the end and on an error mid-way; Err tells which.
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list courts of club %d: %w", clubID, err)
	}
	return courts, nil
}
