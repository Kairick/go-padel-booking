package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// writeStatus writes {"status": status} as JSON with the given HTTP code.
func writeStatus(w http.ResponseWriter, logger *slog.Logger, code int, status string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	// Status and headers are already committed (may still be buffered, but can no longer change): on error we can only log it.
	if err := json.NewEncoder(w).Encode(map[string]string{"status": status}); err != nil {
		logger.Error("write response", "err", err)
	}
}
