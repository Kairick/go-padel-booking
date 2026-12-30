package worker

import (
	"errors"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/Kairick/go-padel-booking/internal/queue"
	"github.com/Kairick/go-padel-booking/internal/store"
)

const (
	requestTrace = "0af7651916cd43dd8448eb211c80319c"
	requestStep  = "b7ad6b7169203331"
	fromRequest  = "00-" + requestTrace + "-" + requestStep + "-01"
)

// tracedPass runs one pass of Courts and returns the steps it has recorded.
func tracedPass(t *testing.T, db *fakeHolds, q *fakeQueue) []sdktrace.ReadOnlySpan {
	t.Helper()
	db.t = t
	db.passes = []func() (int64, error){func() (int64, error) { return 0, nil }}
	steps := tracetest.NewSpanRecorder()
	tr := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(steps)).Tracer("test")
	logger := slog.New(slog.DiscardHandler)
	runPass(logger, Courts(logger, tr, db, q), clock)
	return steps.Ended()
}

// request → sent → given: each step hangs on the one before, all in one trace.
func TestTraceThroughQueue(t *testing.T) {
	q := &fakeQueue{}
	steps := tracedPass(t, &fakeHolds{outbox: []store.FreedCourt{{ID: 1, Trace: fromRequest}}}, q)
	if len(steps) != 1 || steps[0].Name() != "send freed court" || len(q.traces) != 1 {
		t.Fatalf("steps %v, messages %q, want one of each", steps, q.traces)
	}
	send := steps[0]
	if send.SpanContext().TraceID().String() != requestTrace || send.Parent().SpanID().String() != requestStep {
		t.Errorf("sending is not a step of the request: %v, parent %v", send.SpanContext(), send.Parent())
	}

	// The same message comes from the queue; club 3 has a waiting list.
	q = &fakeQueue{messages: []queue.Received{{Court: store.FreedCourt{ID: 1, ClubID: 3, Trace: q.traces[0]}}}}
	steps = tracedPass(t, &fakeHolds{}, q)
	if len(steps) != 1 || steps[0].Name() != "give freed court" {
		t.Fatalf("steps %v, want one", steps)
	}
	give := steps[0]
	if give.SpanContext().TraceID().String() != requestTrace || give.Parent().SpanID() != send.SpanContext().SpanID() {
		t.Errorf("giving is not a step after sending: %v, parent %v", give.SpanContext(), give.Parent())
	}
	if a := give.Attributes(); len(a) != 1 || a[0] != attribute.Int("given", 1) || give.Status().Code != codes.Unset {
		t.Errorf("attributes %v, status %v", a, give.Status())
	}
}

// No trace, or a broken one: a new trace begins, the work is done.
func TestTraceBeginsInWorker(t *testing.T) {
	for _, from := range []string{"", "nonsense"} {
		db, q := &fakeHolds{outbox: []store.FreedCourt{{ID: 1, Trace: from}}}, &fakeQueue{}
		steps := tracedPass(t, db, q)
		if len(steps) != 1 || steps[0].Parent().IsValid() || len(db.sent) != 1 {
			t.Fatalf("%q: steps %v, sent %v", from, steps, db.sent)
		}
		if id := steps[0].SpanContext().TraceID().String(); !strings.Contains(q.traces[0], id) {
			t.Errorf("%q: the message has %q, the trace is %s", from, q.traces[0], id)
		}
	}
}

// An empty pass and a failed sending record nothing: there would be one every 2 seconds.
// A failed giving is recorded as an error.
func TestTraceOfFailures(t *testing.T) {
	if steps := tracedPass(t, &fakeHolds{}, &fakeQueue{}); len(steps) != 0 {
		t.Errorf("an empty pass: %v", steps)
	}
	if steps := tracedPass(t, &fakeHolds{outbox: []store.FreedCourt{{ID: 1}}}, &fakeQueue{failOn: 1}); len(steps) != 0 {
		t.Errorf("not sent: %v", steps)
	}
	for _, q := range []*fakeQueue{
		{messages: []queue.Received{{Court: store.FreedCourt{ClubID: 2}}}}, // the database fails
		{messages: []queue.Received{{Court: store.FreedCourt{ClubID: 1}}}, deleteErr: errors.New("queue is down")},
	} {
		if steps := tracedPass(t, &fakeHolds{}, q); len(steps) != 1 || steps[0].Status().Code != codes.Error {
			t.Errorf("not given: %v, want one step with an error", steps)
		}
	}
}
