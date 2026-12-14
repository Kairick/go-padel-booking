// Command api runs the padel booking HTTP server.
package main

import (
	"log"
	"net/http"
	"time"

	"github.com/Kairick/go-padel-booking/internal/httpapi"
)

func main() {
	srv := &http.Server{
		Addr:    ":8080", // hardcoded until config (stage 0c-4)
		Handler: httpapi.NewRouter(),
		// Without it a client can hold a connection open by sending headers slowly (Slowloris).
		ReadHeaderTimeout: 5 * time.Second,
		// Closes idle keep-alive connections; with it and ReadTimeout both zero they live forever.
		IdleTimeout: 60 * time.Second,
	}
	log.Printf("listening on %s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}
