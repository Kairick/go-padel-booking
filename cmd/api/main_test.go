package main

import (
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel/trace/noop"
)

// Typos seen in review: for some of them pgx's own error quotes the password.
func TestOpenPoolHidesPassword(t *testing.T) {
	for _, url := range []string{
		"postgres://padel:s3cret/padel",                             // "@host" missing
		"postgres://padel:s3cret",                                   // no host at all
		"postgres://padel:s3cret@localhost:notaport/padel",          // bad port
		"postgres://padel:s3cret@localhost:5432/padel?sslmode=nope", // bad option
	} {
		pool, err := openPool(url, noop.NewTracerProvider())
		if err == nil {
			pool.Close()
			t.Errorf("openPool(%q): want an error", url)
			continue
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("error shows the password: %v", err)
		}
		if !strings.Contains(err.Error(), "DATABASE_URL") {
			t.Errorf("error should name DATABASE_URL: %v", err)
		}
	}
}

// Without a key the router must see a plain nil and answer 503, not call a nil *Stripe.
func TestNewPayments(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	if p := newPayments("", "", logger); p != nil {
		t.Errorf("no key: got %T, want nil", p)
	}
	if p := newPayments("sk_test_1", "", logger); p == nil {
		t.Error("with a key: got nil")
	}
}
