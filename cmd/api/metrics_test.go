package main

import (
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
)

// /metrics gives the metrics of the registry until stop.
func TestStartMetrics(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	stop := startMetrics(ln, newRegistry(), slog.New(slog.DiscardHandler))
	defer stop()
	url := ln.Addr().String() + "/metrics"

	a := wait(t, get(url), "answer")
	if a.err != nil || !strings.Contains(a.body, "\ngo_goroutines ") {
		t.Errorf("got %q, %v, want the metrics of Go", a.body, a.err)
	}
	stop()
	http.DefaultClient.CloseIdleConnections()
	if a := wait(t, get(url), "answer after the stop"); a.err == nil {
		t.Error("still answers after the stop")
	}
}
