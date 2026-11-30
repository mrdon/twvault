// Command twweb serves tw's browser version: a static site whose games run
// entirely in the visitor's browser (see cmd/twweb-wasm). It serves the
// page, the WebAssembly engine and the original game archives, and never
// runs any game code itself.
//
//	twweb                      # listen on $PORT (default 8080)
//	twweb -dir web/static      # serve the front end from disk (development)
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/web"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "twweb:", err)
		os.Exit(1)
	}
}

func run() error {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	addr := flag.String("addr", ":"+port, "listen address")
	dir := flag.String("dir", "", "serve the front end from this directory instead of the embedded copy")
	logPath := flag.String("log", os.Getenv("TW_LOG"), "write a log to this file (e.g. /dev/stdout)")
	flag.Parse()
	if err := log.Init(*logPath, slog.LevelInfo); err != nil {
		return err
	}

	var static fs.FS
	if *dir != "" {
		static = os.DirFS(*dir)
	} else {
		sub, err := fs.Sub(web.Static, "static")
		if err != nil {
			return err
		}
		static = sub
	}
	site, err := loadSite(static, *dir != "")
	if err != nil {
		return err
	}
	if site.files["tw.wasm"] == nil {
		log.Warn("tw.wasm missing: run make web-build")
		fmt.Fprintln(os.Stderr, "twweb: warning: tw.wasm is missing (run make web-build)")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write([]byte("ok\n"))
	})
	mux.Handle("GET /archives/", newArchiveHandler())
	mux.Handle("GET /", site)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           withHeaders(mux),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	log.Info("listening", "addr", *addr)
	fmt.Fprintf(os.Stderr, "twweb: listening on %s\n", *addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// withHeaders adds security headers and request logging. The page runs
// only its own scripts and the engine needs to compile WebAssembly.
func withHeaders(h http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; " +
		"style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; " +
		"connect-src 'self'; worker-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hd := w.Header()
		hd.Set("Content-Security-Policy", csp)
		hd.Set("X-Content-Type-Options", "nosniff")
		hd.Set("Referrer-Policy", "no-referrer")
		start := time.Now()
		h.ServeHTTP(w, r)
		log.Info("request", "method", r.Method, "path", r.URL.Path, "dur", time.Since(start))
	})
}
