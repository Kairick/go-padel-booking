package main

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A stop sends what is still in memory. If nobody takes it, the stop does not wait long.
func TestTracing(t *testing.T) {
	for _, hangs := range []bool{false, true} {
		got, release := make(chan string, 10), make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			got <- r.URL.Path
			if hangs {
				<-release
			}
		}))
		var logs bytes.Buffer
		tp, stop, err := newTracing(context.Background(), srv.URL, slog.New(slog.NewTextHandler(&logs, nil)))
		if err != nil {
			t.Fatal(err)
		}
		_, span := tp.Tracer("test").Start(context.Background(), "a request")
		span.End()
		begin := time.Now()
		stop()
		if took := time.Since(begin); took > flushTimeout+time.Second {
			t.Errorf("hangs %v: the stop took %v", hangs, took)
		}
		if path := wait(t, got, "traces"); path != "/v1/traces" {
			t.Errorf("sent to %s", path)
		}
		if strings.Contains(logs.String(), "the last ones are not sent") != hangs {
			t.Errorf("hangs %v, log: %s", hangs, logs.String())
		}
		close(release)
		srv.Close()
	}
}

func TestTracingOff(t *testing.T) {
	tp, stop, err := newTracing(context.Background(), "", slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if _, span := tp.Tracer("test").Start(context.Background(), "a request"); span.IsRecording() {
		t.Error("records without an address")
	}
}
