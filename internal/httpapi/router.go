// Package httpapi holds the HTTP handlers and the router of the service.
package httpapi

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// NewRouter returns the service's HTTP handler with all routes registered.
// Every request, including 404 and 405 answered by the mux, is logged to logger;
// a panic in a handler becomes a 500 response. db is used by /ready.
func NewRouter(logger *slog.Logger, db Pinger) http.Handler {
	mux := http.NewServeMux()
	// "GET /health": method in the pattern (Go 1.22+). It also serves HEAD; other methods get 405 automatically.
	mux.HandleFunc("GET /health", health(logger))
	mux.HandleFunc("GET /ready", ready(logger, db))
	// Outer to inner: log every request, turn panics into 500, route.
	return logRequests(logger, recoverPanics(logger, mux))
}

// health answers "is the process alive?". It never touches the database:
// restarting the process would not bring a missing database back.
// The closure gives the handler access to logger.
func health(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeStatus(w, logger, http.StatusOK, "ok")
	}
}

// writeStatus writes {"status": status} as JSON with the given HTTP code.
func writeStatus(w http.ResponseWriter, logger *slog.Logger, code int, status string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	// Status and headers are already committed (may still be buffered, but can no longer change): on error we can only log it.
	if err := json.NewEncoder(w).Encode(map[string]string{"status": status}); err != nil {
		logger.Error("write response", "err", err)
	}
}
