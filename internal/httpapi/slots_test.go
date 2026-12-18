package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Kairick/go-padel-booking/internal/availability"
	"github.com/Kairick/go-padel-booking/internal/store"
)

// fakeCatalog stands in for the database: one club (or ErrNotFound for other
// ids), its courts, and errors to return.
type fakeCatalog struct {
	club        store.Club
	courts      []store.Court
	clubErr     error
	courtsErr   error
	hadDeadline bool
}

func (f *fakeCatalog) GetClub(ctx context.Context, id int64) (store.Club, error) {
	_, f.hadDeadline = ctx.Deadline()
	if f.clubErr != nil {
		return store.Club{}, f.clubErr
	}
	if id != f.club.ID {
		return store.Club{}, store.ErrNotFound
	}
	return f.club, nil
}

func (f *fakeCatalog) ListCourts(_ context.Context, _ int64) ([]store.Court, error) {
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

	tests := []struct {
		name       string
		catalog    *fakeCatalog
		path       string
		wantStatus int
		wantBody   string // exact JSON, newline included (Encoder adds it)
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
			if tt.wantStatus == http.StatusBadRequest && !strings.Contains(rec.Body.String(), `"error"`) {
				t.Errorf("400 without an error message: %s", rec.Body)
			}
			// The cause of a 500 goes to the log, never to the client.
			if tt.wantStatus == http.StatusInternalServerError && !strings.Contains(logs.String(), "secret detail") {
				t.Errorf("500 cause not logged; logs: %s", logs.String())
			}
		})
	}
}

// TestSlotsQueryDeadline: a hung database must not hang the request.
func TestSlotsQueryDeadline(t *testing.T) {
	cat := &fakeCatalog{club: store.Club{ID: 1}}
	router := NewRouter(slog.New(slog.DiscardHandler), &fakePinger{}, cat)
	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/clubs/1/slots?date=2026-12-18", nil))
	if !cat.hadDeadline {
		t.Fatal("GetClub got a context without a deadline")
	}
}
