package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers the "pgx5://" scheme
	_ "github.com/golang-migrate/migrate/v4/source/file"     // registers "file://"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/Kairick/go-padel-booking/internal/availability"
)

// testStore talks to a fresh PostgreSQL started once for this package.
var testStore *Store

// TestMain runs once around all tests of the package (↔ a session-scoped pytest fixture).
func TestMain(m *testing.M) {
	// os.Exit skips deferred calls, so the work with defers lives in setup.
	os.Exit(setup(m))
}

func setup(m *testing.M) int {
	// go test -timeout starts counting only in m.Run, so the setup has its own
	// deadline: a stalled image pull must not hang the run. (mig.Up takes no context.)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ctr, err := postgres.Run(ctx, "postgres:19-alpine", // same image as compose.yaml
		postgres.WithDatabase("padel"), postgres.WithUsername("padel"), postgres.WithPassword("padel"),
		postgres.BasicWaitStrategies())
	defer func() {
		if err := testcontainers.TerminateContainer(ctr); err != nil {
			fmt.Fprintln(os.Stderr, "terminate container:", err)
		}
	}()
	if err != nil {
		fmt.Fprintln(os.Stderr, "start postgres (is Docker running?):", err)
		return 1
	}
	url, err := ctr.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintln(os.Stderr, "connection string:", err)
		return 1
	}

	// The real migrations, by the same tool as make migrate.
	mig, err := migrate.New("file://../../migrations", "pgx5"+strings.TrimPrefix(url, "postgres"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		return 1
	}
	defer func() {
		// Close the migrator's own connection; the tests use a separate pool.
		if srcErr, dbErr := mig.Close(); srcErr != nil || dbErr != nil {
			fmt.Fprintln(os.Stderr, "close migrate:", srcErr, dbErr)
		}
	}()
	if err := mig.Up(); err != nil {
		fmt.Fprintln(os.Stderr, "migrate up:", err)
		return 1
	}

	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "pool:", err)
		return 1
	}
	defer pool.Close()
	testStore = New(pool)
	return m.Run()
}

// insertClub adds a club where an hour costs 40 GEL and returns its id. Every test makes its own rows,
// so tests do not depend on each other and need no cleanup.
func insertClub(t *testing.T, name, tz, opens, closes string) int64 {
	t.Helper()
	var id int64
	err := testStore.pool.QueryRow(context.Background(),
		`INSERT INTO clubs (name, timezone, opens_at, closes_at, price_per_hour, currency)
		 VALUES ($1, $2, $3, $4, 40, 'GEL') RETURNING id`,
		name, tz, opens, closes).Scan(&id)
	if err != nil {
		t.Fatalf("insert club: %v", err)
	}
	return id
}

// insertBadZoneClub deletes its club after the test: such a club breaks ListClubs.
func insertBadZoneClub(t *testing.T, tz string) int64 {
	t.Helper()
	id := insertClub(t, "Bad zone", tz, "08:00", "22:00")
	t.Cleanup(func() {
		if _, err := testStore.pool.Exec(context.Background(), `DELETE FROM clubs WHERE id = $1`, id); err != nil {
			t.Errorf("delete club %d: %v", id, err)
		}
	})
	return id
}

func insertCourt(t *testing.T, clubID int64, name string) int64 {
	t.Helper()
	var id int64
	err := testStore.pool.QueryRow(context.Background(),
		`INSERT INTO courts (club_id, name) VALUES ($1, $2) RETURNING id`, clubID, name).Scan(&id)
	if err != nil {
		t.Fatalf("insert court: %v", err)
	}
	return id
}

func insertUser(t *testing.T, name string) int64 {
	t.Helper()
	var id int64
	err := testStore.pool.QueryRow(context.Background(),
		`INSERT INTO users (name) VALUES ($1) RETURNING id`, name).Scan(&id)
	if err != nil {
		t.Fatalf("insert user: %v", err)
	}
	return id
}

func TestGetClub(t *testing.T) {
	tests := []struct {
		opens, closes string
		open, close   time.Duration
	}{
		{"08:00", "23:00", 8 * time.Hour, 23 * time.Hour},
		{"08:30", "22:30", 8*time.Hour + 30*time.Minute, 22*time.Hour + 30*time.Minute},
		{"08:00", "24:00", 8 * time.Hour, 24 * time.Hour}, // 24:00 is not 00:00
	}
	for _, tt := range tests {
		id := insertClub(t, "Batumi Padel", "Asia/Tbilisi", tt.opens, tt.closes)
		c, err := testStore.GetClub(context.Background(), id)
		if err != nil {
			t.Fatalf("%s–%s: %v", tt.opens, tt.closes, err)
		}
		s := c.Schedule
		if c.ID != id || c.Name != "Batumi Padel" || s.Location.String() != "Asia/Tbilisi" ||
			s.Open != tt.open || s.Close != tt.close {
			t.Errorf("%s–%s: got %+v, location %v", tt.opens, tt.closes, c, s.Location)
		}
	}
}

// The loaded schedule works with FreeSlots: 08:00–23:00 gives 15 hourly slots.
func TestGetClubScheduleGivesSlots(t *testing.T) {
	id := insertClub(t, "Grid", "Asia/Tbilisi", "08:00", "23:00")
	c, err := testStore.GetClub(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	slots, err := availability.FreeSlots(c.Schedule, time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 15 || slots[0].Start.Format("15:04 MST") != "08:00 +04" {
		t.Fatalf("got %d slots, first %v", len(slots), slots)
	}
}

func TestGetClubNotFound(t *testing.T) {
	_, err := testStore.GetClub(context.Background(), -1)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestGetClubBadTimeZone(t *testing.T) {
	for _, tz := range []string{"Mars/Olympus", "", "Local", "UTC", "posixrules", "EST5EDT", "Etc/GMT+4"} {
		id := insertBadZoneClub(t, tz)
		_, err := testStore.GetClub(context.Background(), id)
		if err == nil || errors.Is(err, ErrNotFound) {
			t.Errorf("time zone %q: got %v, want a time zone error", tz, err)
		}
	}
}

func TestListCourts(t *testing.T) {
	club := insertClub(t, "Two courts", "Asia/Tbilisi", "08:00", "22:00")
	other := insertClub(t, "Other", "Asia/Tbilisi", "08:00", "22:00")
	// Creation (id) order differs from name order both ways (1,2,3 and 3,2,1),
	// so sorting by name in either direction fails the test.
	c2 := insertCourt(t, club, "Court Two") // renamed to "Court 2" below
	c3 := insertCourt(t, club, "Court 3")
	c1 := insertCourt(t, club, "Court 1")
	insertCourt(t, other, "Court 1")
	// Without ORDER BY there is no guaranteed order. A small table usually comes
	// back in insert order; renaming (an indexed column) writes a new row version
	// further in the table, so today's plan returns c2 last without ORDER BY.
	if _, err := testStore.pool.Exec(context.Background(),
		`UPDATE courts SET name = 'Court 2' WHERE id = $1`, c2); err != nil {
		t.Fatal(err)
	}

	got, err := testStore.ListCourts(context.Background(), club)
	if err != nil {
		t.Fatal(err)
	}
	want := []Court{{c2, club, "Court 2"}, {c3, club, "Court 3"}, {c1, club, "Court 1"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("got %v, want %v", got, want)
	}

	empty := insertClub(t, "No courts", "Asia/Tbilisi", "08:00", "22:00")
	got, err = testStore.ListCourts(context.Background(), empty)
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("club without courts: got %#v, %v; want an empty, non-nil list", got, err)
	}
}
