// Command twmp is the server for turn-based multiplayer TradeWars: players
// take turns one at a time in small invite-only universes, as BBS callers
// did, while the server runs the game on twvault's emulator. So far it
// serves accounts (sign-in, the account page, /admin) and universes:
// creating one (its Big Bang runs in the background), sharing and joining.
//
//	twmp                       # listen on $PORT (default 8090), as on Dokku
//	twmp -addr 127.0.0.1:9000
//	twmp -data /data           # where games are kept ($TWMP_DATA)
//	twmp admin grant <email> [role]    # role defaults to admin
//	twmp admin revoke <email> [role]
//
// Settings come from the environment; see twmp/README.md.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	// The image (alpine) has no zoneinfo: embedded, $TZ sets the host's
	// clock, and with it when the game's day turns (its midnight).
	_ "time/tzdata"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/apikeys"
	"github.com/mrdon/twvault/twmp/internal/auth"
	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/config"
	"github.com/mrdon/twvault/twmp/internal/db"
	"github.com/mrdon/twvault/twmp/internal/mail"
	"github.com/mrdon/twvault/twmp/internal/mods"
	"github.com/mrdon/twvault/twmp/internal/news"
	"github.com/mrdon/twvault/twmp/internal/notebooks"
	"github.com/mrdon/twvault/twmp/internal/replays"
	"github.com/mrdon/twvault/twmp/internal/rivalplay"
	"github.com/mrdon/twvault/twmp/internal/scripts"
	"github.com/mrdon/twvault/twmp/internal/sitecfg"
	"github.com/mrdon/twvault/twmp/internal/snapshot"
	"github.com/mrdon/twvault/twmp/internal/turns"
	"github.com/mrdon/twvault/twmp/internal/universes"
	"github.com/mrdon/twvault/twmp/internal/victory"
	"github.com/mrdon/twvault/twmp/internal/waiting"
	"github.com/mrdon/twvault/twmp/internal/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "twmp:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	logTo := os.Getenv("TW_LOG")
	if logTo == "" {
		logTo = "/dev/stderr"
	}
	// TW_LOG_LEVEL=debug logs what's normally too much: every utterance
	// Bridge hears and what the browser did with it (make serve-debug).
	level := slog.LevelInfo
	if strings.EqualFold(os.Getenv("TW_LOG_LEVEL"), "debug") {
		level = slog.LevelDebug
	}
	if err := log.Init(logTo, level); err != nil {
		return fmt.Errorf("TW_LOG: %w", err)
	}
	if len(args) > 0 && args[0] == "admin" {
		return adminCommand(args[1:])
	}
	if len(args) > 0 && args[0] == "feedback" {
		return feedbackCommand(args[1:])
	}
	if len(args) > 0 && args[0] == "bridge-log" {
		return bridgeLogCommand(args[1:], os.Stdout)
	}
	if len(args) > 0 && args[0] == "retag" {
		return retagCommand(args[1:])
	}
	return serve(args)
}

func serve(args []string) error {
	def := "127.0.0.1:8090"
	if port := os.Getenv("PORT"); port != "" {
		def = ":" + port // Dokku sets PORT and routes to it
	}
	fl := flag.NewFlagSet("twmp", flag.ExitOnError)
	addr := fl.String("addr", def, "address to listen on")
	data := fl.String("data", envOr("TWMP_DATA", "twmp-data"), "directory games are kept in")
	_ = fl.Parse(args)
	if err := checkDataDir(*data); err != nil {
		return err
	}
	cfg, err := config.LoadFor(config.Getenv, *addr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	// Migrate before listening: the health check only passes once the
	// schema is current, so Dokku keeps the old container until then.
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	mailer := mail.New(cfg.SMTP)
	a := auth.New(pool)
	a.MagicTTL, a.SessionTTL = cfg.MagicTTL, cfg.SessionTTL
	a.SecureCookie = cfg.SecureCookies()
	a.IsAdminEmail = cfg.IsAdminEmail
	// Universe files: write-once blobs, plus scratch game directories
	// for Big Bangs in progress and unpacked pristine installs (caches;
	// safe to delete when stopped).
	if !universes.Registered() {
		log.Warn("twmp: TW_1X_KEY is not set; games run unregistered (no ships, citadels or photon missiles)")
	}
	blobs := blob.FS{Dir: filepath.Join(*data, "blobs")}
	games := &universes.Service{Pool: pool, Blobs: blobs, WorkDir: filepath.Join(*data, "work"),
		Bases: &snapshot.Bases{Dir: filepath.Join(*data, "bases"), Blobs: blobs},
		Bang:  universes.Bang, Mods: mods.Registry}
	settings := &sitecfg.Store{DB: pool, Env: cfg.Settings}
	games.Limits = universes.LimitsFrom(settings)
	if err := games.Start(ctx); err != nil {
		return err
	}
	// Untouched games are deleted after the retention period (an admin
	// setting), so thousands of abandoned games don't pile up on disk.
	games.StartExpiry(ctx, time.Hour)
	// Turns: one player at a time per universe, run in this process on
	// the emulator. Their working directories are a cache of the blobs,
	// kept apart from Big Bang scratch space.
	// Every turn is recorded; replaying it once at the end tags its
	// highlights for What happened.
	recs := &replays.Service{Pool: pool, Blobs: blobs, WorkDir: filepath.Join(*data, "replays")}
	// After each turn, the game's news and rankings are read from a
	// throwaway copy of the saved state, for the feed.
	feed := &news.Service{Pool: pool, Blobs: blobs, Bases: games.Bases, WorkDir: filepath.Join(*data, "news")}
	// After each turn, a census of the game's files judges everyone
	// for the game's wins; games past their end date are settled.
	judge := victory.Start(ctx, pool)
	plays := &turns.Service{Pool: pool, Blobs: blobs, Bases: games.Bases,
		WorkDir: filepath.Join(*data, "turns"), Limits: games.Limits, Recorder: turns.Recorders{recs, feed},
		Referee: judge,
		// Computer rivals play right after a player's turn is saved,
		// never on their own (docs/server.md, "Rivals").
		Rivals: &rivalplay.Hook{Pool: pool, Settings: settings}}
	// Players who found the game busy and asked are emailed when the
	// call ends, if the game is still free a little later: no timer
	// runs while nobody plays (internal/waiting).
	waiters := &waiting.Notifier{DB: pool, Mail: mailer, BaseURL: cfg.BaseURL.String()}
	plays.Freed = waiters.Freed
	// A turn left behind by a crashed server is freed in seconds, not
	// when its lease runs out (turns/presence.go), and the call it left
	// is saved, not lost (turns/salvage.go), which tells the waiters.
	salvage := func(universeID, userID string) {
		if !plays.Salvage(ctx, universeID) {
			waiters.Freed(universeID, userID)
		}
	}
	if plays.Presence, err = turns.StartPresence(ctx, pool, salvage); err != nil {
		return err
	}
	if err := plays.CleanWorkDir(ctx); err != nil {
		return err
	}
	for _, dir := range []string{recs.WorkDir, feed.WorkDir} { // scratch a restart cut short
		if err := os.RemoveAll(dir); err != nil {
			return err
		}
	}
	if err := recs.Start(ctx); err != nil {
		return err
	}
	site, err := web.New(cfg, a, mailer, web.Providers(cfg), games, plays.Play())
	if err != nil {
		return err
	}
	site.SetReplays(recs)
	// The work after each call (saves, the rivals' moves) shows as a
	// log on the play page and the game page.
	plays.CallEnd = site.CallEnd
	site.SetNotebooks(&notebooks.Store{Pool: pool, Blobs: blobs})
	// Players' helper scripts; their own Claude keys only with a secret
	// to seal them (TWMP_SECRET_KEY).
	keys, err := apikeys.New(pool, cfg.SecretKey)
	if err != nil {
		return err
	}
	if !keys.Enabled() {
		log.Warn("twmp: TWMP_SECRET_KEY is not set; players can't add Claude keys to draft helper scripts")
	}
	site.SetScripts(&scripts.Store{Pool: pool}, keys)
	srv := &http.Server{Addr: *addr, Handler: site.Handler(), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		// Suspend live turns first (or hang up those that can't be), so
		// each game is kept for the next server or saved; the HTTP server
		// doesn't track the hijacked WebSocket connections.
		if err := plays.Shutdown(shut); err != nil {
			log.Error("twmp: suspending or hanging up turns", "err", err)
		}
		// Each page hears how its call ended: a suspended call's calls
		// back to the next server by itself.
		if err := site.WaitCalls(shut); err != nil {
			log.Error("twmp: closing calls", "err", err)
		}
		// A fast forward the turns finished still records how it ended.
		if err := site.WaitForwards(shut); err != nil {
			log.Error("twmp: fast forwards", "err", err)
		}
		_ = srv.Shutdown(shut)
		if err := recs.Wait(shut); err != nil {
			log.Error("twmp: tagging turns", "err", err)
		}
		if err := feed.Wait(shut); err != nil {
			log.Error("twmp: reading the news", "err", err)
		}
	}()
	log.Info("twmp listening", "addr", *addr, "data", *data, "base", cfg.BaseURL.String(), "dev", cfg.Dev)
	fmt.Fprintf(os.Stderr, "twmp listening on http://%s (public URL %s)\n", *addr, cfg.BaseURL)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func envOr(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

// checkDataDir makes sure games can be saved before taking any players:
// on Dokku the directory is a mounted volume, and a missing mount or
// wrong ownership would otherwise only show when the first game is lost.
func checkDataDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("data directory: %w", err)
	}
	f, err := os.CreateTemp(dir, ".write-check-*")
	if err != nil {
		return fmt.Errorf("data directory %s is not writable: %w", dir, err)
	}
	name := f.Name()
	f.Close()
	return os.Remove(name)
}
