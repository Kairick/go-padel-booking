package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealth(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		wantStatus int
	}{
		{"GET returns ok", http.MethodGet, http.StatusOK},
		{"POST is not allowed", http.MethodPost, http.StatusMethodNotAllowed},
	}

	router := NewRouter(slog.New(slog.DiscardHandler), &fakePinger{}, nil, nil, nil)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(tt.method, "/health", nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q, want application/json", ct)
			}
			var body map[string]string
			if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if body["status"] != "ok" {
				t.Errorf(`body["status"] = %q, want "ok"`, body["status"])
			}
		})
	}
}

func TestHealthDoesNotTouchDatabase(t *testing.T) {
	db := &fakePinger{err: errors.New("down")}
	router := NewRouter(slog.New(slog.DiscardHandler), db, nil, nil, nil)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("/health with the database down = %d, want 200", rec.Code)
	}
	if db.called {
		t.Error("/health pinged the database")
	}
}
