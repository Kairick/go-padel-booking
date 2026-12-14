// Command api runs the padel booking HTTP server.
package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/Kairick/go-padel-booking/internal/config"
	"github.com/Kairick/go-padel-booking/internal/httpapi"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		// No logger yet: its level and format come from this config.
		fmt.Fprintln(os.Stderr, "error: load config:", err)
		os.Exit(1)
	}
	slog.SetDefault(newLogger(cfg))

	// From here on errors go through slog, so they follow LOG_FORMAT.
	if err := run(cfg); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.Config) error {
	srv := &http.Server{
		Addr:    ":" + strconv.Itoa(cfg.Port),
		Handler: httpapi.NewRouter(),
		// Without it a client can hold a connection open by sending headers slowly (Slowloris).
		ReadHeaderTimeout: 5 * time.Second,
		// Closes idle keep-alive connections; with it and ReadTimeout both zero they live forever.
		IdleTimeout: 60 * time.Second,
	}
	// Bind the port first, so "listening" is logged only when it is really true.
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	slog.Info("listening", "addr", ln.Addr().String())
	return srv.Serve(ln)
}

// newLogger builds a text (for people) or JSON (for machines) logger to stdout.
func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}
