package httpapi

import (
	"log/slog"
	"net/http"
)

// health answers "is the process alive?". It never touches the database:
// restarting the process would not bring a missing database back.
// The closure gives the handler access to logger.
func health(logger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeStatus(w, logger, http.StatusOK, "ok")
	}
}
