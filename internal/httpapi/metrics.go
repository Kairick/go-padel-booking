package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/Kairick/go-padel-booking/internal/store"
)

// MeasureRequests wraps the router and measures every request for Prometheus; the
// metric is registered in reg. next must pass the same *http.Request down to the mux,
// not a copy: the mux writes the matched route into it.
func MeasureRequests(reg prometheus.Registerer, next http.Handler) http.Handler {
	// A histogram counts too (_count), so there is no separate counter of requests.
	// Each pair of label values is a series that stays in memory until a restart: nothing
	// that the client invents may be a label (a path, a method).
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "http_request_duration_seconds",
		Help:    "Time to answer an HTTP request, by route and status.",
		Buckets: prometheus.DefBuckets, // from 5 ms to 10 s
	}, []string{"route", "status"})
	reg.MustRegister(duration)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := newStatusRecorder(w)
		defer func() { // in defer for the same reason as in logRequests
			route := r.Pattern // "POST /bookings/{id}/cancel"; known only after the mux
			if route == "" {
				route = "none" // no such route or method: 404, 405
			}
			duration.WithLabelValues(route, strconv.Itoa(rec.Status())).Observe(time.Since(start).Seconds())
		}()
		next.ServeHTTP(rec, r)
	})
}

// CountBookings returns db with one difference: every CreateBooking is counted by its
// result. A repeat that the handler answers by itself (BookingByKey) is not an attempt.
func CountBookings(reg prometheus.Registerer, db Storage) Storage {
	attempts := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "booking_attempts_total",
		Help: "Attempts to book that reached the database, by result.",
	}, []string{"result"})
	reg.MustRegister(attempts)
	for _, r := range bookingResults {
		attempts.WithLabelValues(r) // the series is there from the start, with 0
	}
	return &countedStorage{Storage: db, attempts: attempts}
}

// bookingResults are all the values that bookingResult returns.
var bookingResults = []string{"created", "taken", "no_price", "repeat", "refused", "error"}

// countedStorage has all the methods of the Storage inside it (embedding); the one
// written below replaces the original (↔ a subclass that overrides one method).
type countedStorage struct {
	Storage
	attempts *prometheus.CounterVec
}

func (c *countedStorage) CreateBooking(ctx context.Context, b store.NewBooking, now time.Time) (store.Booking, error) {
	booked, err := c.Storage.CreateBooking(ctx, b, now)
	c.attempts.WithLabelValues(bookingResult(err)).Inc()
	return booked, err
}

func bookingResult(err error) string {
	switch {
	case err == nil:
		return "created"
	case errors.Is(err, store.ErrTimeTaken):
		return "taken"
	case errors.Is(err, store.ErrNoPrice):
		return "no_price" // the club is not set up: our mistake, not the client's
	case errors.Is(err, store.ErrKeyUsed):
		return "repeat" // the same request came twice at once
	case errors.Is(err, store.ErrUnknownUser), errors.Is(err, store.ErrNotFound):
		return "refused" // no such user or court
	default:
		return "error"
	}
}
