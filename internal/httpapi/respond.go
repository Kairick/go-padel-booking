package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// writeJSON writes v as JSON with the given HTTP code.
func writeJSON(w http.ResponseWriter, logger *slog.Logger, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	// Status and headers are already committed (may still be buffered, but can no longer change): on error we can only log it.
	if err := json.NewEncoder(w).Encode(v); err != nil {
		logger.Error("write response", "err", err)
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
