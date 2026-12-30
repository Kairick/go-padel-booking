package tracectx

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel/trace"
)

const valid = "00-0af7651916cd43dd8448eb211c80319c-b7ad6b7169203331-01"

func TestRoundTrip(t *testing.T) {
	ctx := With(context.Background(), valid)
	sc := trace.SpanContextFromContext(ctx)
	if sc.TraceID().String() != "0af7651916cd43dd8448eb211c80319c" || sc.SpanID().String() != "b7ad6b7169203331" || !sc.IsSampled() {
		t.Errorf("got %+v", sc)
	}
	if got := String(ctx); got != valid {
		t.Errorf("got %q, want %q", got, valid)
	}
}

func TestNoTrace(t *testing.T) {
	if got := String(context.Background()); got != "" {
		t.Errorf("got %q without a trace", got)
	}
	for _, s := range []string{"", "nonsense", "00-00000000000000000000000000000000-b7ad6b7169203331-01"} {
		if ctx := With(context.Background(), s); trace.SpanContextFromContext(ctx).IsValid() {
			t.Errorf("%q gave a trace", s)
		}
	}
}
