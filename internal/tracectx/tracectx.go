// Package tracectx carries a trace through places where ctx does not get, such as a table
// or a queue: as a string that is kept next to the data.
package tracectx

import (
	"context"

	"go.opentelemetry.io/otel/propagation"
)

const key = "traceparent" // the name in the standard, W3C Trace Context

// String returns the trace of ctx and its current step as a string; empty if there is none.
func String(ctx context.Context) string {
	m := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, m)
	return m[key]
}

// With returns ctx in which the trace from s goes on: the next step belongs to it. If s
// is empty or broken, ctx is returned as it was.
func With(ctx context.Context, s string) context.Context {
	return propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{key: s})
}
