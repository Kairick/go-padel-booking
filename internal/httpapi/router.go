// Package httpapi holds the HTTP handlers and the router of the service.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"
)

// Storage is everything the handlers need from the database: their interfaces
// joined (*store.Store has all their methods). Each handler still gets only its own part.
type Storage interface {
	Clubs
	Catalog
	Bookings
	WaitingList
	UserBookings
	PaidBookings
	Confirmer
}

// NewRouter returns the service's HTTP handler with all routes registered.
// Every request, including 404 and 405 answered by the mux, is logged to logger;
// a panic in a handler becomes a 500 response. db is used by /ready,
// data and now (the clock) by the handlers under /clubs and /bookings, pay by the
// payment of a booking; pay is nil if payments are not set up.
func NewRouter(logger *slog.Logger, db Pinger, data Storage, pay Payments, now func() time.Time) http.Handler {
	mux := http.NewServeMux()
	// "GET /health": method in the pattern (Go 1.22+). It also serves HEAD; other methods get 405 automatically.
	mux.HandleFunc("GET /health", health(logger))
	mux.HandleFunc("GET /ready", ready(logger, db))
	mux.HandleFunc("GET /clubs", listClubs(logger, data))
	// {id} is a path wildcard (Go 1.22+), read in the handler with r.PathValue("id").
	mux.HandleFunc("GET /clubs/{id}/slots", slots(logger, data, now))
	mux.HandleFunc("POST /clubs/{id}/bookings", createBooking(logger, data, now))
	mux.HandleFunc("POST /clubs/{id}/waiting-list", joinWaitingList(logger, data, now))
	mux.HandleFunc("GET /bookings", myBookings(logger, data, now))
	mux.HandleFunc("POST /bookings/{id}/cancel", cancelBooking(logger, data, now))
	mux.HandleFunc("POST /bookings/{id}/payment", payBooking(logger, data, pay, now))
	mux.HandleFunc("POST /stripe/webhook", stripeWebhook(logger, data, pay, now))
	// Outer to inner: log every request, turn panics into 500, route.
	return logRequests(logger, recoverPanics(logger, mux))
}
