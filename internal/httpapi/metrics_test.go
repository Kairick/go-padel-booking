package httpapi

import (
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// series returns how many requests each pair "route status" has, and the total time.
func series(t *testing.T, reg *prometheus.Registry) (counts map[string]uint64, seconds float64) {
	t.Helper()
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	counts = map[string]uint64{}
	for _, f := range families {
		if f.GetName() != "http_request_duration_seconds" {
			t.Errorf("unexpected metric %s", f.GetName())
		}
		for _, m := range f.GetMetric() {
			key := ""
			for _, l := range m.GetLabel() { // sorted by name: route, status
				key += l.GetValue() + " "
			}
			counts[key[:len(key)-1]] = m.GetHistogram().GetSampleCount()
			seconds += m.GetHistogram().GetSampleSum()
		}
	}
	return counts, seconds
}

// The real router: whatever the client puts into the path or the method, the number of
// series does not grow.
func TestMeasureRequestsRoutes(t *testing.T) {
	reg := prometheus.NewRegistry()
	h := MeasureRequests(reg, NewRouter(slog.New(slog.DiscardHandler), &fakePinger{}, nil, nil, time.Now))
	for _, r := range [][2]string{
		{"GET", "/health"}, {"HEAD", "/health"},
		{"POST", "/bookings/1/cancel"}, {"POST", "/bookings/2/cancel"}, // 401, no user
		{"GET", "/nope/1"}, {"GET", "/nope/2"}, {"POST", "/health"}, {"INVENTED", "/health"},
	} {
		h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(r[0], r[1], nil))
	}

	got, _ := series(t, reg)
	want := map[string]uint64{
		"GET /health 200":                2,
		"POST /bookings/{id}/cancel 401": 2,
		"none 404":                       2,
		"none 405":                       2,
	}
	if !maps.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// The time is in seconds, the answer reaches the client, and a request that ends with a
// panic is measured too.
func TestMeasureRequests(t *testing.T) {
	const pause = 20 * time.Millisecond
	reg := prometheus.NewRegistry()
	h := MeasureRequests(reg, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(pause)
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "booked")
		panic(http.ErrAbortHandler)
	}))
	w := httptest.NewRecorder()
	begin := time.Now()
	func() {
		defer func() {
			if p := recover(); p != http.ErrAbortHandler {
				t.Errorf("panic = %v, want it passed on", p)
			}
		}()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	}()
	most := time.Since(begin)

	if w.Code != http.StatusCreated || w.Body.String() != "booked" {
		t.Errorf("the client got %d %q", w.Code, w.Body)
	}
	counts, seconds := series(t, reg)
	if !maps.Equal(counts, map[string]uint64{"none 201": 1}) {
		t.Errorf("got %v", counts)
	}
	if seconds < pause.Seconds() || seconds > most.Seconds() {
		t.Errorf("got %v seconds, want from %v to %v", seconds, pause.Seconds(), most.Seconds())
	}
}
