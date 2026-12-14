// Command api runs the padel booking HTTP server.
package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Kairick/go-padel-booking/internal/config"
	"github.com/Kairick/go-padel-booking/internal/httpapi"
)

func main() {
	// main only reports the error and sets the exit code; the work is in run.
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	slog.SetDefault(newLogger(cfg))

	srv := &http.Server{
		Addr:    ":" + strconv.Itoa(cfg.Port),
		Handler: httpapi.NewRouter(),
		// Without it a client can hold a connection open by sending headers slowly (Slowloris).
		ReadHeaderTimeout: 5 * time.Second,
		// Closes idle keep-alive connections; with it and ReadTimeout both zero they live forever.
		IdleTimeout: 60 * time.Second,
	}
	slog.Info("listening", "addr", srv.Addr)
	return srv.ListenAndServe()
}

// newLogger builds a text (for people) or JSON (for machines) logger to stdout.
func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}
