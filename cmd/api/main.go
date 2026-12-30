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
	"os/signal"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/exaring/otelpgx"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"

	"github.com/Kairick/go-padel-booking/internal/config"
	"github.com/Kairick/go-padel-booking/internal/httpapi"
	"github.com/Kairick/go-padel-booking/internal/payment"
	"github.com/Kairick/go-padel-booking/internal/queue"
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
	logger.Info("stopped")
}

// stopTimeout is how long a stop waits for the requests in flight. Owner's decision:
// enough for a booking (up to 3 seconds of queries), a very slow client is cut off.
// Docker kills the process 10 seconds after SIGTERM, so it must be less than that.
const stopTimeout = 8 * time.Second

// closeTimeout is for closing the database pool after that: together still less than 10.
const closeTimeout = time.Second

// run works until Ctrl+C or SIGTERM (docker stop, Kubernetes), then stops cleanly.
func run(cfg config.Config, logger *slog.Logger) error {
	// These signals cancel ctx instead of killing the process at once.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// After the first signal give them their usual meaning back: a second Ctrl+C kills.
	context.AfterFunc(ctx, stop)

	traces, stopTraces, err := newTracing(ctx, cfg.TracesURL, logger)
	if err != nil {
		return err
	}
	defer stopTraces() // the very last: after the requests
	pool, err := openPool(cfg.DatabaseURL, traces)
	if err != nil {
		return err
	}
	defer closePool(pool.Close, logger, closeTimeout)
	checkDatabase(pool, logger)

	st := store.New(pool)
	pay := newPayments(cfg.StripeKey, cfg.StripeWebhookSecret, logger)
	freed, err := newQueue(ctx, cfg.QueueURL, logger)
	if err != nil {
		return err
	}
	reg := newRegistry()
	router := httpapi.NewRouter(logger, pool, httpapi.CountBookings(reg, st), pay, time.Now)
	srv := &http.Server{
		Addr:    ":" + strconv.Itoa(cfg.Port),
		Handler: httpapi.TraceRequests(traces, httpapi.MeasureRequests(reg, router)),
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
	metricsLn, err := net.Listen("tcp", ":"+strconv.Itoa(cfg.MetricsPort))
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("metrics: %w", err)
	}
	// Stopped last but the database: the last requests are measured too.
	defer startMetrics(metricsLn, reg, logger)()
	logger.Info("listening", "addr", ln.Addr().String(), "metrics", metricsLn.Addr().String())

	last := worker.NewLastSuccess(reg)
	courts := worker.CountBacklog(reg, logger, st, freed, worker.Courts(logger, traces.Tracer("worker"), st, freed))
	courts = worker.Watch(last, "courts", time.Now(), courts) // outside: a failed count is seen too
	jobs := []job{{time.NewTicker(worker.CourtsInterval).C, courts}}
	if pay != nil {
		stripe := worker.Watch(last, "stripe", time.Now(), worker.Stripe(logger, st, pay))
		jobs = append(jobs, job{time.NewTicker(worker.StripeInterval).C, stripe})
	}
	workers := startWorkers(ctx, logger, jobs)

	err = serve(ctx, srv, ln, logger, stopTimeout)
	stop()         // if the server failed by itself, the workers do not know yet
	workers.Wait() // their last passes are at most 5 seconds and run while serve waits
	return err     // then the deferred closePool: nobody needs the database any more
}

// job is what one worker does and when.
type job struct {
	ticks <-chan time.Time
	pass  worker.Pass
}

// startWorkers runs every job beside the server, each in its own goroutine
// (↔ asyncio.create_task): one that is stuck does not hold up the others. Wait on the
// result returns when all of them have stopped.
func startWorkers(ctx context.Context, logger *slog.Logger, jobs []job) *sync.WaitGroup {
	var workers sync.WaitGroup // counts those still running
	for _, j := range jobs {
		workers.Go(func() { worker.Run(ctx, j.ticks, logger, j.pass, time.Now) })
	}
	return &workers
}

// serve answers requests until ctx is cancelled, then takes no new ones and waits up
// to timeout for those in flight. An error: the server failed, or some were cut off.
func serve(ctx context.Context, srv *http.Server, ln net.Listener, logger *slog.Logger, timeout time.Duration) error {
	failed := make(chan error, 1) // room for one value: the goroutine never waits for a reader
	go func() { failed <- srv.Serve(ln) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	logger.Info("stopping, waiting for requests in flight", "timeout", timeout.String())
	stopCtx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := srv.Shutdown(stopCtx); err != nil {
		_ = srv.Close() // closes the connections, which also cancels the queries of their handlers
		return fmt.Errorf("stop: some requests were cut off after %v: %w", timeout, err)
	}
	return nil
}

// payments is what the parts of the service need from Stripe together.
type payments interface {
	httpapi.Payments
	worker.Pages
}

// newPayments returns nil if there is no key. The type is the interface on purpose: a nil
// *payment.Stripe put into it would not be equal to nil, and the checks for nil would miss it.
func newPayments(key, webhookSecret string, logger *slog.Logger) payments {
	if key == "" {
		logger.Warn("STRIPE_SECRET_KEY is not set, payments are off")
		return nil
	}
	if webhookSecret == "" {
		logger.Warn("STRIPE_WEBHOOK_SECRET is not set, paid bookings will not be confirmed")
	}
	return payment.New(key, webhookSecret)
}

// newQueue returns nil if there is no queue. The type is the interface, see newPayments.
func newQueue(ctx context.Context, url string, logger *slog.Logger) (worker.Queue, error) {
	if url == "" {
		logger.Warn("SQS_QUEUE_URL is not set, messages about freed courts wait in the database")
		return nil, nil
	}
	return queue.New(ctx, url)
}

// openPool creates the one pool for the whole process, shared by all requests.
// It only parses the URL (a malformed one stops startup); connections open on
// demand. pgx's parse error is not passed on: for some typos (e.g. a missing
// "@host") it quotes the URL with the password in it.
//
// Every query made with the ctx of a traced request becomes a step of its trace: the
// text with $1, never the values. Without a trace in ctx, as in the workers, nothing is
// recorded.
func openPool(databaseURL string, traces trace.TracerProvider) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("database: DATABASE_URL is not a valid PostgreSQL URL (details hidden: they may contain the password)")
	}
	cfg.ConnConfig.Tracer = otelpgx.NewTracer(otelpgx.WithTracerProvider(traces),
		otelpgx.WithDisableAcquireTracer(), otelpgx.WithDisableConnectionDetailsInAttributes()) // less noise
	return pgxpool.NewWithConfig(context.Background(), cfg)
}

// closePool waits for the pool to close, but not longer than timeout. If the database
// hangs, pgx can wait for its connections up to 15 seconds, and Docker would kill the
// process first. The end of the process closes the connections anyway.
func closePool(closeFn func(), logger *slog.Logger, timeout time.Duration) {
	closed := make(chan struct{})
	go func() {
		defer close(closed)
		closeFn()
	}()
	select {
	case <-closed:
	case <-time.After(timeout):
		logger.Warn("database connections did not close in time", "timeout", timeout.String())
	}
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
