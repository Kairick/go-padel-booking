package httpapi

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

// One trace per request, named after its route; the log has the same number. A number
// from the client is not used. The metrics see the route all the same.
func TestTraceRequests(t *testing.T) {
	const foreign = "0af7651916cd43dd8448eb211c80319c"
	for _, tt := range []struct{ method, path, span string }{
		{"POST", "/bookings/7/cancel", "POST /bookings/{id}/cancel"},
		{"GET", "/nope/7", "no route"},
		{"INVENTED", "/clubs", "no route"},
		{"GET", "/health", ""},
		{"GET", "/ready", ""},
	} {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			spans := tracetest.NewSpanRecorder()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans))
			reg := prometheus.NewRegistry()
			line := logLine(t, func(l *slog.Logger) http.Handler {
				h := TraceRequests(tp, MeasureRequests(reg, NewRouter(l, &fakePinger{}, nil, nil, time.Now)))
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					r.Header.Set("traceparent", "00-"+foreign+"-b7ad6b7169203331-01")
					h.ServeHTTP(w, r)
				})
			}, tt.method, tt.path)

			ended := spans.Ended()
			if tt.span == "" {
				if len(ended) != 0 || line["trace_id"] != nil {
					t.Errorf("%d spans, trace_id %v, want none", len(ended), line["trace_id"])
				}
				return
			}
			if len(ended) != 1 || ended[0].Name() != tt.span {
				t.Fatalf("got %v, want one span %q", ended, tt.span)
			}
			if id := ended[0].SpanContext().TraceID().String(); line["trace_id"] != id || id == foreign {
				t.Errorf("trace_id in the log is %v, the trace is %s", line["trace_id"], id)
			}
			counts, _ := series(t, reg)
			if _, ok := counts["POST /bookings/{id}/cancel 401"]; ok != (tt.path == "/bookings/7/cancel") {
				t.Errorf("metrics: %v", counts)
			}
		})
	}
}

// The handler gets the trace in its ctx: that is how the queries find it. Without
// tracing there is nothing in ctx and in the log.
func TestTraceInContext(t *testing.T) {
	for _, on := range []bool{true, false} {
		var tp trace.TracerProvider = noop.NewTracerProvider()
		if on {
			tp = sdktrace.NewTracerProvider()
		}
		h := TraceRequests(tp, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			if got := trace.SpanFromContext(r.Context()).IsRecording(); got != on {
				t.Errorf("tracing %v: recording is %v", on, got)
			}
		}))
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/clubs", nil))
	}
}
