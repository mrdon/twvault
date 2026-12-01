//go:build js && wasm

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"

	"github.com/mrdon/twvault/archives"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
)

// Seeds are pre-made games (see game.MakeSeed and cmd/twseed), served at
// seedBase: first-run setup such as TW2002's BIGBANG is CPU-bound and runs
// several times slower as WebAssembly, so a fresh install starts from the
// result of a genuine setup run made when the site was built.
var seedBase = "/seeds/"

var seedIndex struct {
	once sync.Once
	idx  game.SeedIndex
	err  error
}

// fetchSeed returns the version's seed, checked against the index.
func fetchSeed(id string) ([]byte, error) {
	seedIndex.once.Do(func() {
		var b []byte
		if b, seedIndex.err = archives.Fetch(seedBase + "index.json"); seedIndex.err == nil {
			seedIndex.err = json.Unmarshal(b, &seedIndex.idx)
		}
	})
	if seedIndex.err != nil {
		return nil, seedIndex.err
	}
	e, ok := seedIndex.idx.Seeds[id]
	if !ok || strings.Contains(e.File, "/") {
		return nil, fs.ErrNotExist
	}
	data, err := archives.Fetch(seedBase + e.File)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); !strings.EqualFold(got, e.SHA256) {
		return nil, fmt.Errorf("seed %s: checksum mismatch (got %s)", e.File, got)
	}
	return data, nil
}

// useSeed sets up a freshly installed game from its seed, if the site has
// one; otherwise Prepare runs the setup programs as usual.
func (s *session) useSeed(gs *game.Session) {
	data, err := fetchSeed(gs.Version.SeedID())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			log.Info("no seed; running setup", "version", gs.Version.ID)
		} else {
			log.Warn("seed unavailable; running setup", "version", gs.Version.ID, "err", err)
		}
		return
	}
	s.status("Unpacking a pre-made universe...")
	info, err := gs.ApplySeed(data)
	if err != nil {
		log.Warn("seed failed; running setup", "version", gs.Version.ID, "err", err)
		return
	}
	log.Info("started from seed", "version", info.Version, "built", info.Built)
}
