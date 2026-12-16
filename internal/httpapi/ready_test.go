package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// fakePinger stands in for the database: Ping returns err and remembers
// whether the context it got had a deadline.
type fakePinger struct {
	err         error
	called      bool
	hadDeadline bool
	deadlineIn  time.Duration
}

func (f *fakePinger) Ping(ctx context.Context) error {
	f.called = true
	if dl, ok := ctx.Deadline(); ok {
		f.hadDeadline = true
		f.deadlineIn = time.Until(dl)
	}
	return f.err
}

func TestReady(t *testing.T) {
	tests := []struct {
		name       string
		pingErr    error
		wantStatus int
		wantBody   string
	}{
		{"database answers", nil, http.StatusOK, "ok"},
		{"database down", errors.New("connection refused"), http.StatusServiceUnavailable, "unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &fakePinger{err: tt.pingErr}
			router := NewRouter(slog.New(slog.DiscardHandler), db)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ready", nil))

			if !db.called {
				t.Fatal("/ready did not ping the database")
			}
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			var body map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body["status"] != tt.wantBody {
				t.Errorf(`body["status"] = %q, want %q`, body["status"], tt.wantBody)
			}
			if !db.hadDeadline || db.deadlineIn > readyTimeout || db.deadlineIn <= 0 {
				t.Errorf("ping context: deadline set = %v, in %v; want a deadline within %v",
					db.hadDeadline, db.deadlineIn, readyTimeout)
			}
		})
	}
}

func TestHealthDoesNotTouchDatabase(t *testing.T) {
	db := &fakePinger{err: errors.New("down")}
	router := NewRouter(slog.New(slog.DiscardHandler), db)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("/health with the database down = %d, want 200", rec.Code)
	}
	if db.called {
		t.Error("/health pinged the database")
	}
}
