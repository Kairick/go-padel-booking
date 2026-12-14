package httpapi

import (
	"log/slog"
	"net/http"
	"time"
)

// logRequests wraps next and logs one line per request: method, path, status, duration.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := newStatusRecorder(w)

		next.ServeHTTP(rec, r) // the handler writes through rec, so rec sees the status

		logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.Status(),
			"duration", time.Since(start),
		)
	})
}

// recoverPanics turns a panic in next into an ERROR log line with the stack
// and a 500 response, so the server answers instead of dropping the connection.
func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// [owner] TODO: before next.ServeHTTP, defer a function that:
		//   1. calls recover(); nil means there was no panic, then just return
		//   2. if the value is http.ErrAbortHandler, panics with it again (deliberate abort, not ours)
		//   3. logs it:   logger.Error("panic", "err", p, "stack", string(debug.Stack()))
		//   4. answers:   http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		// debug is the package "runtime/debug": add it to the imports at the top.

		next.ServeHTTP(w, r)
	})
}
