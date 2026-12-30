package httpapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

func (f *fakeCatalog) JoinWaitingList(ctx context.Context, req store.NewWaiting, now time.Time) (int64, error) {
	f.record(ctx, req.ClubID)
	f.waiting, f.waitNow = append(f.waiting, req), now
	if f.waitErr != nil {
		return 0, fmt.Errorf("join waiting list: %w", f.waitErr)
	}
	return 5, nil
}

const goodWaiting = `{"start":"2026-12-18T10:00:00+04:00","hours":2}`

// postWaiting asks for a place at 08:30 on 2026-12-18; club 1 is open 08:00–12:00
// and has a price, unless the test brings its own club.
func postWaiting(t *testing.T, cat *fakeCatalog, path, body string, users ...string) (*httptest.ResponseRecorder, string) {
	t.Helper()
	if cat.club.ID == 0 {
		loc, err := time.LoadLocation("Asia/Tbilisi")
		if err != nil {
			t.Fatal(err)
		}
		cat.club = store.Club{ID: 1, PerHour: &store.Money{Amount: 40, Currency: "GEL"},
			Schedule: availability.Schedule{Location: loc, Open: 8 * time.Hour, Close: 12 * time.Hour}}
	}
	return postBookingAt(t, 8, 30, cat, path, body, nil, users...) // nil: no Idempotency-Key
}

func TestJoinWaitingList(t *testing.T) {
	// The same moment in UTC: the answer is on the club's clock anyway.
	for _, body := range []string{goodWaiting, strings.Replace(goodWaiting, "10:00:00+04:00", "06:00:00Z", 1)} {
		cat := &fakeCatalog{}
		rec, _ := postWaiting(t, cat, "/clubs/1/waiting-list", body, "42")
		want := `{"id":5,"club_id":1,"start":"2026-12-18T10:00:00+04:00","end":"2026-12-18T12:00:00+04:00"}` + "\n"
		if rec.Code != http.StatusCreated || rec.Body.String() != want {
			t.Fatalf("got %d %s, want 201 %s", rec.Code, rec.Body, want)
		}
		if len(cat.waiting) != 1 {
			t.Fatalf("%d places, want 1", len(cat.waiting))
		}
		got, start := cat.waiting[0], time.Date(2026, 12, 18, 6, 0, 0, 0, time.UTC)
		if got.UserID != 42 || got.ClubID != 1 || !got.Start.Equal(start) || !got.End.Equal(start.Add(2*time.Hour)) {
			t.Errorf("asked for %+v", got)
		}
		if want := start.Add(-90 * time.Minute); !cat.waitNow.Equal(want) {
			t.Errorf("clock %v, want %v", cat.waitNow, want)
		}
		for i, dl := range cat.deadlines {
			if dl.IsZero() {
				t.Errorf("query %d has no deadline", i)
			}
		}
	}
}

func TestJoinWaitingListRefused(t *testing.T) {
	with := func(old, repl string) string { return strings.Replace(goodWaiting, old, repl, 1) }
	const path = "/clubs/1/waiting-list"
	noPrice := store.Club{ID: 1, Schedule: availability.Schedule{Location: time.UTC, Open: 0, Close: 24 * time.Hour}}
	badHours := store.Club{ID: 1, Schedule: availability.Schedule{Location: time.UTC, Open: 9 * time.Hour, Close: 8 * time.Hour}}
	secret := errors.New("secret detail")
	tests := []struct {
		name, path, body, user string
		cat                    fakeCatalog
		status                 int
		msg                    string // part of the error
		asked                  int    // calls of JoinWaitingList
	}{
		{"no user", path, goodWaiting, "", fakeCatalog{}, 401, "X-User-ID", 0},
		{"bad club id", "/clubs/0/waiting-list", goodWaiting, "1", fakeCatalog{}, 400, "club id", 0},
		{"unknown club", "/clubs/2/waiting-list", goodWaiting, "1", fakeCatalog{}, 404, "club not found", 0},
		{"no start", path, `{"hours":2}`, "1", fakeCatalog{}, 400, "start is required", 0},
		{"no hours", path, with(`,"hours":2`, ""), "1", fakeCatalog{}, 400, "hours is required", 0},
		{"start without a zone", path, with("+04:00", ""), "1", fakeCatalog{}, 400, "time with a zone", 0},
		{"courts are not chosen", path, with("{", `{"court_ids":[7],`), "1", fakeCatalog{}, 400, `unknown field "court_ids"`, 0},
		{"too large", path, with("{", "{"+strings.Repeat(" ", maxBody)), "1", fakeCatalog{}, 400, "too large", 0},
		{"four hours", path, with("2}", "4}"), "1", fakeCatalog{}, 400, "1 to 3 hours", 0},
		{"half an hour before the start", path, with("T10", "T09"), "1", fakeCatalog{}, 400, "less than an hour", 0},
		{"no price", path, goodWaiting, "1", fakeCatalog{club: noPrice}, 409, "no price", 0},
		{"a court is free", path, goodWaiting, "1", fakeCatalog{waitErr: store.ErrCourtFree}, 409, "a court is free", 1},
		{"unknown user", path, goodWaiting, "1", fakeCatalog{waitErr: store.ErrUnknownUser}, 401, "unknown user", 1},
		{"the club is deleted meanwhile", path, goodWaiting, "1", fakeCatalog{waitErr: store.ErrNotFound}, 404, "club not found", 1},
		{"club fails", path, goodWaiting, "1", fakeCatalog{clubErr: secret}, 500, "internal error", 0},
		{"bad schedule", path, goodWaiting, "1", fakeCatalog{club: badHours}, 500, "internal error", 0},
		{"list fails", path, goodWaiting, "1", fakeCatalog{waitErr: secret}, 500, "internal error", 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var users []string
			if tt.user != "" {
				users = []string{tt.user}
			}
			rec, logs := postWaiting(t, &tt.cat, tt.path, tt.body, users...)
			checkError(t, rec, tt.status, tt.msg)
			if len(tt.cat.waiting) != tt.asked {
				t.Errorf("asked for a place %d times, want %d", len(tt.cat.waiting), tt.asked)
			}
			if logged := strings.Contains(logs, "level=ERROR"); logged != (tt.status == 500) {
				t.Errorf("error logged: %v; logs: %s", logged, logs)
			}
		})
	}
}
