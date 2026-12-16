// Package httpapi holds the HTTP handlers and the router of the service.
package httpapi

import (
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
