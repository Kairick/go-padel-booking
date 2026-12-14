// Package httpapi holds the HTTP handlers and the router of the service.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// NewRouter returns the service's HTTP handler with all routes registered.
// Every request, including 404 and 405 answered by the mux, is logged to logger;
// a panic in a handler becomes a 500 response.
func NewRouter(logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	// "GET /health": method in the pattern (Go 1.22+). It also serves HEAD; other methods get 405 automatically.
	mux.HandleFunc("GET /health", health(logger))
	// Outer to inner: log every request, turn panics into 500, route.
	return logRequests(logger, recoverPanics(logger, mux))
}

// health returns the handler; the closure gives it access to logger.
func health(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// Status and headers are already committed (may still be buffered, but can no longer change): on error we can only log it.
		if err := json.NewEncoder(w).Encode(map[string]string{"status": "ok"}); err != nil {
			logger.Error("health: write response", "err", err)
		}
	}
}
