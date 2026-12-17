package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/mrdon/twvault/twmp/internal/blob"
	"github.com/mrdon/twvault/twmp/internal/db"
	"github.com/mrdon/twvault/twmp/internal/replays"
)

const retagUsage = `usage: twmp retag <game id>

Tags the game's recorded calls again with this build's highlight tagger
(highlights found before a tagger change). Replays each call: about a
minute per hour played. Needs DATABASE_URL, the data directory
(TWMP_DATA) and the game's registration key, as the server does.`

// retagCommand re-tags one game's recordings (replays.Service.Retag).
func retagCommand(args []string) error {
	if len(args) != 1 {
		return errors.New(retagUsage)
	}
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is not set")
	}
	data := envOr("TWMP_DATA", "twmp-data")
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	s := &replays.Service{Pool: pool, Blobs: blob.FS{Dir: filepath.Join(data, "blobs")},
		WorkDir: filepath.Join(data, "replays")}
	return s.Retag(ctx, args[0], func(line string) { fmt.Println(line) })
}
