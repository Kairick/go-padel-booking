package httpapi

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/otel/trace"
)

// logRequests wraps next and logs one line per request: method, path, status, duration,
// and the number of its trace, if there is one.
func logRequests(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := newStatusRecorder(w)

		// In defer, so the line is written even when the request ends with a panic
		// that recoverPanics passes on (an aborted connection).
		defer func() {
			line := []any{
				"method", r.Method,
				"path", r.URL.Path,
				"status", rec.Status(),
				"duration", time.Since(start),
			}
			if sc := trace.SpanContextFromContext(r.Context()); sc.HasTraceID() {
				line = append(line, "trace_id", sc.TraceID().String())
			}
			logger.Info("request", line...)
		}()

		next.ServeHTTP(rec, r) // the handler writes through rec, so rec sees the status
	})
}

// recoverPanics turns a panic in next into an ERROR log line with the stack
// and a 500 response, so the server answers instead of dropping the connection.
// If the response has already started (status sent), a 500 can no longer be sent:
// then the connection is aborted, so the client sees a broken response, not a "success".
func recoverPanics(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := newStatusRecorder(w)
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if p == http.ErrAbortHandler {
				panic(p)
			}
			logger.Error("panic", "err", p, "stack", string(debug.Stack()))
			if rec.WroteHeader {
				panic(http.ErrAbortHandler) // too late for a 500: drop the connection
			}
			http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		}()

		next.ServeHTTP(rec, r) // through rec, to know whether the response has started
	})
}
