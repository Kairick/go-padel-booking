package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// fakeCatalog stands in for the database: one club (or ErrNotFound for other
// ids, wrapped with %w as the store does), its courts, and errors to return.
// It records every call: ids asked for and the deadline of each context.
type fakeCatalog struct {
	club      store.Club
	courts    []store.Court
	clubErr   error
	courtsErr error

	calls     int
	ids       []int64
	deadlines []time.Time // zero time: the context had no deadline
}

func (f *fakeCatalog) record(ctx context.Context, id int64) {
	f.calls++
	f.ids = append(f.ids, id)
	dl, _ := ctx.Deadline()
	f.deadlines = append(f.deadlines, dl)
}

func (f *fakeCatalog) GetClub(ctx context.Context, id int64) (store.Club, error) {
	f.record(ctx, id)
	if f.clubErr != nil {
		return store.Club{}, f.clubErr
	}
	if id != f.club.ID {
		return store.Club{}, fmt.Errorf("club %d: %w", id, store.ErrNotFound)
	}
	return f.club, nil
}

func (f *fakeCatalog) ListCourts(ctx context.Context, clubID int64) ([]store.Court, error) {
	f.record(ctx, clubID)
	return f.courts, f.courtsErr
}

func TestSlots(t *testing.T) {
	tbilisi, err := time.LoadLocation("Asia/Tbilisi")
	if err != nil {
		t.Fatal(err)
	}
	// 08:00–10:00 in Batumi: two slots. Courts come in the order ListCourts gives.
	club := store.Club{ID: 1, Name: "Batumi Padel", Schedule: availability.Schedule{
		Location: tbilisi, Open: 8 * time.Hour, Close: 10 * time.Hour,
	}}
	courts := []store.Court{{ID: 2, ClubID: 1, Name: "Корт 2"}, {ID: 1, ClubID: 1, Name: "Корт 1"}}
	prague, err := time.LoadLocation("Europe/Prague")
	if err != nil {
		t.Fatal(err)
	}
	// 02:30 does not exist in Prague on 2026-03-29: FreeCourts fails.
	clockChange := store.Club{ID: 1, Schedule: availability.Schedule{Location: prague, Open: 2*time.Hour + 30*time.Minute, Close: 3*time.Hour + 30*time.Minute}}
	// Closes at 24:00: on 9999-12-31 the last slot ends in year 10000, which JSON cannot encode.
	untilMidnight := store.Club{ID: 1, Schedule: availability.Schedule{Location: tbilisi, Open: 22 * time.Hour, Close: 24 * time.Hour}}

	tests := []struct {
		name       string
		catalog    *fakeCatalog
		path       string
		wantStatus int
		wantBody   string // exact JSON, newline included
		wantLog    string // for a 500: the cause that must be in the log; default "secret detail"
	}{
		{
			name: "free slots with courts", catalog: &fakeCatalog{club: club, courts: courts},
			path: "/clubs/1/slots?date=2026-12-18", wantStatus: http.StatusOK,
			wantBody: `{"club_id":1,"date":"2026-12-18","timezone":"Asia/Tbilisi","slots":[` +
				`{"start":"2026-12-18T08:00:00+04:00","end":"2026-12-18T09:00:00+04:00","courts":[{"id":2,"name":"Корт 2"},{"id":1,"name":"Корт 1"}]},` +
				`{"start":"2026-12-18T09:00:00+04:00","end":"2026-12-18T10:00:00+04:00","courts":[{"id":2,"name":"Корт 2"},{"id":1,"name":"Корт 1"}]}]}` + "\n",
		},
		{
			name: "club without courts", catalog: &fakeCatalog{club: club},
			path: "/clubs/1/slots?date=2026-12-18", wantStatus: http.StatusOK,
			wantBody: `{"club_id":1,"date":"2026-12-18","timezone":"Asia/Tbilisi","slots":[]}` + "\n",
		},
		{name: "id not a number", catalog: &fakeCatalog{club: club}, path: "/clubs/abc/slots?date=2026-12-18", wantStatus: http.StatusBadRequest},
		{name: "id zero", catalog: &fakeCatalog{club: club}, path: "/clubs/0/slots?date=2026-12-18", wantStatus: http.StatusBadRequest},
		{name: "id too big for int64", catalog: &fakeCatalog{club: club}, path: "/clubs/99999999999999999999/slots?date=2026-12-18", wantStatus: http.StatusBadRequest},
		{name: "no date", catalog: &fakeCatalog{club: club}, path: "/clubs/1/slots", wantStatus: http.StatusBadRequest},
		{name: "date in another format", catalog: &fakeCatalog{club: club}, path: "/clubs/1/slots?date=18.12.2026", wantStatus: http.StatusBadRequest},
		{name: "date without leading zeros", catalog: &fakeCatalog{club: club}, path: "/clubs/1/slots?date=2026-1-5", wantStatus: http.StatusBadRequest},
		{name: "date that does not exist", catalog: &fakeCatalog{club: club}, path: "/clubs/1/slots?date=2026-02-30", wantStatus: http.StatusBadRequest},
		{name: "date given twice", catalog: &fakeCatalog{club: club}, path: "/clubs/1/slots?date=2026-12-18&date=bogus", wantStatus: http.StatusBadRequest},
		{name: "malformed query escape", catalog: &fakeCatalog{club: club}, path: "/clubs/1/slots?date=2026-12-18&x=%ZZ", wantStatus: http.StatusBadRequest},
		{name: "unknown club without a date: 400, the DB is not asked", catalog: &fakeCatalog{club: club}, path: "/clubs/999/slots", wantStatus: http.StatusBadRequest},
		{
			name: "unknown club", catalog: &fakeCatalog{club: club},
			path: "/clubs/999/slots?date=2026-12-18", wantStatus: http.StatusNotFound,
			wantBody: `{"error":"club not found"}` + "\n",
		},
		{
			name: "database error loading the club", catalog: &fakeCatalog{clubErr: errors.New("dial tcp db:5432: secret detail")},
			path: "/clubs/1/slots?date=2026-12-18", wantStatus: http.StatusInternalServerError,
			wantBody: `{"error":"internal error"}` + "\n",
		},
		{
			name: "opening hours do not exist on this date", catalog: &fakeCatalog{club: clockChange, courts: courts},
			path: "/clubs/1/slots?date=2026-03-29", wantStatus: http.StatusInternalServerError, wantLog: "does not exist",
			wantBody: `{"error":"internal error"}` + "\n",
		},
		{
			name: "response that cannot be encoded", catalog: &fakeCatalog{club: untilMidnight, courts: courts},
			path: "/clubs/1/slots?date=9999-12-31", wantStatus: http.StatusInternalServerError, wantLog: "year outside of range",
			wantBody: `{"error":"internal error"}` + "\n",
		},
		{
			name: "database error listing courts", catalog: &fakeCatalog{club: club, courtsErr: errors.New("secret detail")},
			path: "/clubs/1/slots?date=2026-12-18", wantStatus: http.StatusInternalServerError,
			wantBody: `{"error":"internal error"}` + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			router := NewRouter(slog.New(slog.NewTextHandler(&logs, nil)), &fakePinger{}, tt.catalog)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Fatalf("status %d, want %d; body %s", rec.Code, tt.wantStatus, rec.Body)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type %q, want application/json", ct)
			}
			if tt.wantBody != "" && rec.Body.String() != tt.wantBody {
				t.Errorf("body\n got %s\nwant %s", rec.Body, tt.wantBody)
			}
			if tt.wantStatus == http.StatusBadRequest {
				// A real message, and the database is not asked about a bad request.
				var body struct{ Error string }
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error == "" {
					t.Errorf("400 body %s: want {\"error\": \"...\"}", rec.Body)
				}
				if tt.catalog.calls != 0 {
					t.Errorf("bad request reached the database %d times", tt.catalog.calls)
				}
			}
			// The cause of a 500 goes to the log, never to the client.
			if tt.wantStatus == http.StatusInternalServerError {
				want := tt.wantLog
				if want == "" {
					want = "secret detail"
				}
				if !strings.Contains(logs.String(), want) {
					t.Errorf("500 cause %q not logged; logs: %s", want, logs.String())
				}
			}
			// Both queries ask about the club in the path.
			if tt.wantStatus == http.StatusOK {
				if !slices.Equal(tt.catalog.ids, []int64{1, 1}) {
					t.Errorf("queries asked about ids %v, want [1 1]", tt.catalog.ids)
				}
			}
		})
	}
}

// TestSlotsQueryDeadline: a hung database must not hang the request. Both
// queries get a deadline about slotsTimeout after the request starts.
func TestSlotsQueryDeadline(t *testing.T) {
	cat := &fakeCatalog{club: store.Club{ID: 1, Schedule: availability.Schedule{Location: time.UTC, Open: 8 * time.Hour, Close: 9 * time.Hour}}}
	router := NewRouter(slog.New(slog.DiscardHandler), &fakePinger{}, cat)
	start := time.Now()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/clubs/1/slots?date=2026-12-18", nil))
	end := time.Now()
	if rec.Code != http.StatusOK || len(cat.deadlines) != 2 {
		t.Fatalf("status %d, %d queries; want 200 and 2", rec.Code, len(cat.deadlines))
	}
	// The handler sets the deadline somewhere between start and end.
	for i, dl := range cat.deadlines {
		if dl.Before(start.Add(slotsTimeout)) || dl.After(end.Add(slotsTimeout)) {
			t.Errorf("query %d: deadline %v after start, want %v", i, dl.Sub(start), slotsTimeout)
		}
	}
}

// TestSlotsMethod: only GET (and HEAD, which the mux adds) reach the handler.
func TestSlotsMethod(t *testing.T) {
	cat := &fakeCatalog{}
	router := NewRouter(slog.New(slog.DiscardHandler), &fakePinger{}, cat)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/clubs/1/slots?date=2026-12-18", nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET, HEAD" || cat.calls != 0 {
		t.Fatalf("POST: status %d, Allow %q, %d queries; want 405, \"GET, HEAD\", 0", rec.Code, rec.Header().Get("Allow"), cat.calls)
	}
}
