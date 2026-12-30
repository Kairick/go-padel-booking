package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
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
