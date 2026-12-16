package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// Pinger checks that the database answers. *pgxpool.Pool has this method, so
// it satisfies the interface; tests pass a fake instead of a real database.
type Pinger interface {
	Ping(ctx context.Context) error
}

// readyTimeout bounds one readiness check: a hung database must not hang /ready.
const readyTimeout = 2 * time.Second

// ready answers "can this instance serve requests?": 200 if the database
// answers within readyTimeout, 503 if not. Unlike /health it touches the DB,
// so a load balancer stops sending traffic here while the DB is down.
func ready(logger *slog.Logger, db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// r.Context() is cancelled if the client goes away; the timeout is added on top.
		ctx, cancel := context.WithTimeout(r.Context(), readyTimeout)
		defer cancel() // frees the timer even when Ping returns early

		if err := db.Ping(ctx); err != nil {
			logger.Warn("ready: database unavailable", "err", err)
			writeStatus(w, logger, http.StatusServiceUnavailable, "unavailable")
			return
		}
		writeStatus(w, logger, http.StatusOK, "ok")
	}
}
