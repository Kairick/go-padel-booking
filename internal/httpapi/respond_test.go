package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// TestWriteJSONEncodingError: a value JSON cannot encode (a time in year
// 10000) gives a generic 500 with the cause logged, not an empty 200.
// Moved here from the slots tests: the 7-day window no longer lets the
// endpoint reach year 10000, but writeJSON serves every endpoint.
func TestWriteJSONEncodingError(t *testing.T) {
	var logs bytes.Buffer
	rec := httptest.NewRecorder()
	writeJSON(rec, slog.New(slog.NewTextHandler(&logs, nil)), http.StatusOK,
		map[string]time.Time{"end": time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)})

	if rec.Code != http.StatusInternalServerError || rec.Body.String() != `{"error":"internal error"}`+"\n" {
		t.Fatalf("got %d %q, want 500 with a generic error", rec.Code, rec.Body)
	}
	if !strings.Contains(logs.String(), "year outside of range") {
		t.Errorf("cause not logged: %s", logs.String())
	}
}
