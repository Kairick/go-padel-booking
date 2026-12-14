// Package httpapi holds the HTTP handlers and the router of the service.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// NewRouter returns the service's HTTP handler with all routes registered.
func NewRouter() http.Handler {
	mux := http.NewServeMux()
	// "GET /health": method in the pattern (Go 1.22+). It also serves HEAD; other methods get 405 automatically.
	mux.HandleFunc("GET /health", health)
	return mux
}

func health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	// Status and headers are already committed (may still be buffered, but can no longer change): on error we can only log it.
	if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
		slog.Error("health: write response", "err", err)
	}
}
