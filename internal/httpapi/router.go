// Package httpapi holds the HTTP handlers and the router of the service.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"
)

// NewRouter returns the service's HTTP handler with all routes registered.
// Every request, including 404 and 405 answered by the mux, is logged to logger;
// a panic in a handler becomes a 500 response. db is used by /ready,
// catalog and now (the clock) by /clubs/{id}/slots.
func NewRouter(logger *slog.Logger, db Pinger, catalog Catalog, now func() time.Time) http.Handler {
	mux := http.NewServeMux()
	// "GET /health": method in the pattern (Go 1.22+). It also serves HEAD; other methods get 405 automatically.
	mux.HandleFunc("GET /health", health(logger))
	mux.HandleFunc("GET /ready", ready(logger, db))
	// {id} is a path wildcard (Go 1.22+), read in the handler with r.PathValue("id").
	mux.HandleFunc("GET /clubs/{id}/slots", slots(logger, catalog, now))
	// Outer to inner: log every request, turn panics into 500, route.
	return logRequests(logger, recoverPanics(logger, mux))
}
