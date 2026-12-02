// Command twmp is the server for turn-based multiplayer TradeWars: players
// take turns one at a time in small invite-only universes, as BBS callers
// did, while the server runs the game on twvault's emulator. It is a
// skeleton: it only answers health checks so far.
//
//	twmp                       # listen on $PORT (default 8090), as on Dokku
//	twmp -addr 127.0.0.1:9000
package main

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/mrdon/twvault/internal/log"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "twmp:", err)
		os.Exit(1)
	}
}

func run() error {
	def := "127.0.0.1:8090"
	if port := os.Getenv("PORT"); port != "" {
		def = ":" + port // Dokku sets PORT and routes to it
	}
	addr := flag.String("addr", def, "address to listen on")
	flag.Parse()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Info("twmp listening", "addr", *addr)
	fmt.Fprintf(os.Stderr, "twmp listening on http://%s\n", *addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
