package httpapi

import (
	"net/http"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/trace"
)

// TraceRequests makes a trace of every request and puts it into the context of the
// request: whoever gets this ctx, such as the database, adds its steps to it. It passes a
// copy of the request on, so MeasureRequests must be inside. A trace number that the
// client sends is ignored: anybody could send any.
func TraceRequests(tp trace.TracerProvider, next http.Handler) http.Handler {
	return otelhttp.NewHandler(next, "",
		otelhttp.WithTracerProvider(tp),
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string {
			if r.Pattern == "" { // before the mux, and for 404 and 405
				return "no route"
			}
			return r.Pattern
		}),
		// Asked every few seconds by Docker or Kubernetes, nothing to see there.
		otelhttp.WithFilter(func(r *http.Request) bool { return r.URL.Path != "/health" && r.URL.Path != "/ready" }),
	)
}
