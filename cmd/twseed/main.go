// Command twseed makes the pre-made games ("seeds") the browser build
// starts from: for each version with a first-run setup it installs the
// version into a scratch directory, runs the original setup programs and
// the first daily maintenance in the emulator, as twvault does on first
// play, and packages what they created as <out>/<version>.zip, listed in
// <out>/index.json with its SHA-256 (see game.MakeSeed).
//
//	twseed -out web/static/seeds            # every version with a setup
//	twseed -out web/static/seeds 1.03d 3.09 # just these
//
// Setup programs pick random universes, so each run makes a different
// (but genuine) game; the index records when it was made.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "twseed:", err)
		os.Exit(1)
	}
}

func run() error {
	out := flag.String("out", "web/static/seeds", "directory to write the seeds and index.json to")
	jobs := flag.Int("j", min(runtime.NumCPU(), 8), "versions to set up at once")
	logPath := flag.String("log", os.Getenv("TW_LOG"), "write a log to this file")
	flag.Parse()
	if err := log.Init(*logPath, slog.LevelInfo); err != nil {
		return err
	}
	vs, err := pickVersions(flag.Args())
	if err != nil {
		return err
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "twseed-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	idx := game.SeedIndex{Built: time.Now().UTC().Truncate(time.Second), Seeds: map[string]game.SeedEntry{}}
	var (
		mu   sync.Mutex
		errs []error
		wg   sync.WaitGroup
		sem  = make(chan struct{}, max(*jobs, 1))
	)
	for _, v := range vs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			e, err := seed(v, *out, filepath.Join(tmp, v.ID))
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", v.ID, err))
				return
			}
			idx.Seeds[v.ID] = e
		}()
	}
	wg.Wait()
	// The index lists the seeds that were made even if some failed (the
	// browser sets those versions up itself).
	b, err := json.MarshalIndent(idx, "", "\t")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(*out, "index.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	return errors.Join(errs...)
}

// pickVersions returns the named versions, or every one with a setup.
func pickVersions(ids []string) ([]game.Version, error) {
	var vs []game.Version
	if len(ids) == 0 {
		for _, v := range game.All() {
			if v.HasSetup() && v.Seed == "" {
				vs = append(vs, v)
			}
		}
		return vs, nil
	}
	for _, id := range ids {
		v, err := game.Lookup(id)
		if err != nil {
			return nil, err
		}
		if !v.HasSetup() {
			return nil, fmt.Errorf("%s has no first-run setup to seed", v.ID)
		}
		if v.Seed != "" {
			return nil, fmt.Errorf("%s starts from %s's seed", v.ID, v.Seed)
		}
		vs = append(vs, v)
	}
	return vs, nil
}

func seed(v game.Version, out, tmp string) (game.SeedEntry, error) {
	start := time.Now()
	data, info, err := game.MakeSeed(v, tmp, func(msg string) { log.Info("seed status", "version", v.ID, "msg", msg) })
	if err != nil {
		return game.SeedEntry{}, err
	}
	name := v.ID + ".zip"
	if err := os.WriteFile(filepath.Join(out, name), data, 0o644); err != nil {
		return game.SeedEntry{}, err
	}
	sum := sha256.Sum256(data)
	e := game.SeedEntry{File: name, SHA256: hex.EncodeToString(sum[:]), Size: len(data), Daily: info.Daily}
	fmt.Fprintf(os.Stderr, "%-12s %6.1fs %8d bytes  maintenance:%v\n", v.ID, time.Since(start).Seconds(), len(data), info.Daily)
	return e, nil
}
