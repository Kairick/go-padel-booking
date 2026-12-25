// Command api runs the padel booking HTTP server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Kairick/go-padel-booking/internal/config"
	"github.com/Kairick/go-padel-booking/internal/httpapi"
	"github.com/Kairick/go-padel-booking/internal/store"
	"github.com/Kairick/go-padel-booking/internal/worker"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		// No logger yet: its level and format come from this config.
		fmt.Fprintln(os.Stderr, "error: load config:", err)
		os.Exit(1)
	}
	logger := newLogger(cfg)
	slog.SetDefault(logger) // for code that logs via the slog package functions

	// From here on errors go through slog, so they follow LOG_FORMAT.
	if err := run(cfg, logger); err != nil {
		logger.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.Config, logger *slog.Logger) error {
	pool, err := openPool(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	checkDatabase(pool, logger)

	st := store.New(pool)
	// Runs beside the server until the process ends (↔ asyncio.create_task).
	go worker.Run(time.NewTicker(worker.Interval).C, logger, st, time.Now)

	srv := &http.Server{
		Addr:    ":" + strconv.Itoa(cfg.Port),
		Handler: httpapi.NewRouter(logger, pool, st, time.Now),
		// Without it a client can hold a connection open by sending headers slowly (Slowloris).
		ReadHeaderTimeout: 5 * time.Second,
		// The whole request, body included: without it a client that sends half of a
		// body holds the connection and the handler forever (Codex review of PR #45).
		ReadTimeout: 10 * time.Second,
		// Closes idle keep-alive connections.
		IdleTimeout: 60 * time.Second,
	}
	// Bind the port first, so "listening" is logged only when it is really true.
	ln, err := net.Listen("tcp", srv.Addr)
	if err != nil {
		return err
	}
	logger.Info("listening", "addr", ln.Addr().String())
	return srv.Serve(ln)
}

// openPool creates the one pool for the whole process, shared by all requests.
// It only parses the URL (a malformed one stops startup); connections open on
// demand. pgx's parse error is not passed on: for some typos (e.g. a missing
// "@host") it quotes the URL with the password in it.
func openPool(databaseURL string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(context.Background(), databaseURL)
	if err != nil {
		return nil, errors.New("database: DATABASE_URL is not a valid PostgreSQL URL (details hidden: they may contain the password)")
	}
	return pool, nil
}

// checkDatabase logs whether the database answers at startup. Not fatal by
// design (owner's choice): the service starts anyway and /ready reports 503
// until the database is back; the pool reconnects by itself.
func checkDatabase(pool *pgxpool.Pool, logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := pool.Ping(ctx); err != nil {
		logger.Warn("database not reachable at start, /ready will report 503", "err", err)
		return
	}
	logger.Info("database reachable")
}

// newLogger builds a text (for people) or JSON (for machines) logger to stdout.
func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.LogLevel}
	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}
