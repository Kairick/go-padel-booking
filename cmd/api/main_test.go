package main

import (
	"strings"
	"testing"
)

// Typos seen in review: for some of them pgx's own error quotes the password.
func TestOpenPoolHidesPassword(t *testing.T) {
	for _, url := range []string{
		"postgres://padel:s3cret/padel",                             // "@host" missing
		"postgres://padel:s3cret",                                   // no host at all
		"postgres://padel:s3cret@localhost:notaport/padel",          // bad port
		"postgres://padel:s3cret@localhost:5432/padel?sslmode=nope", // bad option
	} {
		pool, err := openPool(url)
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
