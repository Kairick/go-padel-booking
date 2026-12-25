package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

// startServe runs serve with handler h. stop is the signal, done gives what serve returned.
func startServe(t *testing.T, h http.HandlerFunc, timeout time.Duration) (addr string, stop func(), done <-chan error) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0") // any free port
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	result := make(chan error, 1)
	go func() { result <- serve(ctx, &http.Server{Handler: h}, ln, slog.New(slog.DiscardHandler), timeout) }()
	return ln.Addr().String(), cancel, result
}

type answer struct {
	body string
	err  error
}

func get(addr string) <-chan answer {
	c := make(chan answer, 1)
	go func() {
		resp, err := http.Get("http://" + addr)
		if err != nil {
			c <- answer{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		c <- answer{string(b), err}
	}()
	return c
}

// wait fails the test instead of hanging.
func wait[T any](t *testing.T, c <-chan T, what string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(5 * time.Second):
		t.Fatalf("no %s in 5 seconds", what)
		panic("unreachable")
	}
}

// A request in flight gets its answer, a new one is refused, and there is no error.
func TestServeFinishesRequests(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	addr, stop, done := startServe(t, func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = io.WriteString(w, "booked")
	}, 5*time.Second)
	inFlight := get(addr)
	wait(t, entered, "request")
	stop()

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			break // the port is closed
		}
		_ = conn.Close()
		if time.Now().After(deadline) {
			t.Fatal("still takes new connections after the stop")
		}
	}
	select {
	case err := <-done:
		t.Fatalf("returned before the request was finished: %v", err)
	default:
	}
	close(release)
	if a := wait(t, inFlight, "answer"); a.err != nil || a.body != "booked" {
		t.Errorf("got %q, %v, want the answer", a.body, a.err)
	}
	if err := wait(t, done, "return"); err != nil {
		t.Errorf("a clean stop returned %v", err)
	}
}

// A request that does not finish in time is cut off, its handler is told, and serve
// says so.
func TestServeCutsOffSlowRequests(t *testing.T) {
	entered, cancelled := make(chan struct{}), make(chan struct{})
	addr, stop, done := startServe(t, func(_ http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		close(cancelled)
	}, 50*time.Millisecond)
	inFlight := get(addr)
	wait(t, entered, "request")
	stop()
	if err := wait(t, done, "return"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v, want DeadlineExceeded", err)
	}
	if a := wait(t, inFlight, "end of the request"); a.err == nil {
		t.Errorf("got %q, want a broken connection", a.body)
	}
	wait(t, cancelled, "cancelled handler")
}

// A server that fails by itself does not wait for a signal.
func TestServeReturnsServerError(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_ = ln.Close()
	done := make(chan error, 1)
	go func() {
		done <- serve(context.Background(), &http.Server{}, ln, slog.New(slog.DiscardHandler), time.Second)
	}()
	if err := wait(t, done, "return"); err == nil {
		t.Error("got no error from a closed listener")
	}
}

// closePool waits for the pool, but a pool that hangs does not hold the stop.
func TestClosePool(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	closed := false
	closePool(func() { time.Sleep(20 * time.Millisecond); closed = true }, logger, 5*time.Second)
	if !closed {
		t.Error("did not wait for the pool")
	}
	release, done := make(chan struct{}), make(chan struct{})
	defer close(release)
	go func() {
		defer close(done)
		closePool(func() { <-release }, logger, 20*time.Millisecond)
	}()
	wait(t, done, "return though the pool hangs")
}
