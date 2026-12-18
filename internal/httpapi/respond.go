package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// writeJSON writes v as JSON with the given HTTP code. It encodes before
// sending anything: once the status line is sent it cannot change, so an
// encoding error found later would leave an empty 200 (Codex review of PR #29:
// a slot ending in year 10000 cannot be encoded).
func writeJSON(w http.ResponseWriter, logger *slog.Logger, code int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		logger.Error("encode response", "err", err)
		code, body = http.StatusInternalServerError, []byte(`{"error":"internal error"}`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if _, err := w.Write(append(body, '\n')); err != nil {
		logger.Error("write response", "err", err) // the client has gone; nothing else to do
	}
}

// writeStatus writes {"status": status} as JSON with the given HTTP code.
func writeStatus(w http.ResponseWriter, logger *slog.Logger, code int, status string) {
	writeJSON(w, logger, code, map[string]string{"status": status})
}

// writeError writes {"error": msg} as JSON with the given HTTP code.
func writeError(w http.ResponseWriter, logger *slog.Logger, code int, msg string) {
	writeJSON(w, logger, code, map[string]string{"error": msg})
}
