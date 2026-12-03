package game

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
)

// A seed is a pre-made game: what a version's first-run setup (and the
// first daily maintenance after it) did to a fresh install, packaged as a
// zip of the files it created or changed. It is made once, at build time,
// by a genuine run of the original setup programs (cmd/twseed), so the
// browser build, where setup runs several times slower, can start the
// game straight away. Applying it to a fresh install of the same version
// gives the same game directory the setup left.

// seedManifest is the zip entry describing the seed.
const seedManifest = ".tw-seed.json"

// seedEpoch is every zip entry's modification time, so a seed's bytes
// depend only on the files' contents.
var seedEpoch = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

// SeedInfo describes a seed.
type SeedInfo struct {
	Version string    `json:"version"`
	Built   time.Time `json:"built"`
	// Daily is set when the seed includes the first daily maintenance.
	Daily bool `json:"daily"`
	// Deleted lists files of the fresh install that setup removed.
	Deleted []string `json:"deleted,omitempty"`
}

// MakeSeed installs v into a new directory under tmp, runs its first-run
// setup and maintenance there (Prepare), and returns the seed. status
// receives progress messages.
func MakeSeed(v Version, tmp string, status func(string)) ([]byte, SeedInfo, error) {
	info := SeedInfo{Version: v.ID, Built: time.Now().UTC().Truncate(time.Second)}
	if !v.HasSetup() {
		return nil, info, fmt.Errorf("%s has no first-run setup", v.ID)
	}
	dirs := Dirs{Data: tmp}
	if err := dirs.Install(v, status); err != nil {
		return nil, info, err
	}
	dir := dirs.GameDir(v)
	before, err := hashTree(dir)
	if err != nil {
		return nil, info, err
	}
	s := &Session{Version: v, GameDir: dir, Caller: Caller{Name: sysopName, Node: 1}}
	if err := s.Prepare(status); err != nil {
		return nil, info, err
	}
	if !s.SetUp() {
		return nil, info, fmt.Errorf("%s: setup did not create %s", v.ID, v.SetupCheck)
	}
	info.Daily = len(v.Daily) > 0 && MaintainedToday(dir)
	after, err := hashTree(dir)
	if err != nil {
		return nil, info, err
	}
	var changed []string
	for p, h := range after {
		if before[p] != h {
			changed = append(changed, p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			info.Deleted = append(info.Deleted, p)
		}
	}
	sort.Strings(changed)
	sort.Strings(info.Deleted)
	data, err := writeSeed(dir, changed, info)
	return data, info, err
}

// hashTree maps each file under dir ('/'-separated path, directories with
// a trailing '/') to its SHA-256, leaving out tw's own .tw-* files.
func hashTree(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(path.Base(rel), ".tw-") {
			return nil
		}
		if d.IsDir() {
			out[rel+"/"] = "dir"
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		out[rel] = hex.EncodeToString(sum[:])
		return nil
	})
	return out, err
}

func writeSeed(dir string, names []string, info SeedInfo) ([]byte, error) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	add := func(name string, data []byte) error {
		method := zip.Deflate
		if strings.HasSuffix(name, "/") {
			method = zip.Store
		}
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: method, Modified: seedEpoch})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	manifest, err := json.MarshalIndent(info, "", "\t")
	if err != nil {
		return nil, err
	}
	if err := add(seedManifest, manifest); err != nil {
		return nil, err
	}
	for _, n := range names {
		var data []byte
		if !strings.HasSuffix(n, "/") {
			if data, err = os.ReadFile(filepath.Join(dir, filepath.FromSlash(n))); err != nil {
				return nil, err
			}
		}
		if err := add(n, data); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// ApplySeed unpacks a seed for s.Version over its fresh install, so the
// first-run setup is done. If the seed included the first maintenance, it
// counts as maintenance done on the day the seed was built: the game's own
// files say so, and a game whose maintenance is days stale refuses play
// (EXTERN errors), so Prepare runs it again unless the seed is from today.
// On error the game is left not set up, so Prepare runs the setup.
func (s *Session) ApplySeed(data []byte) (info SeedInfo, err error) {
	defer func() {
		if err != nil {
			os.Remove(filepath.Join(s.GameDir, filepath.FromSlash(s.Version.SetupCheck)))
		}
	}()
	r, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return info, fmt.Errorf("seed: %w", err)
	}
	files := map[string]*zip.File{}
	for _, f := range r.File {
		files[f.Name] = f
	}
	mf := files[seedManifest]
	if mf == nil {
		return info, errors.New("seed: no manifest")
	}
	if b, err := readZipFile(mf); err != nil {
		return info, fmt.Errorf("seed: %w", err)
	} else if err := json.Unmarshal(b, &info); err != nil {
		return info, fmt.Errorf("seed manifest: %w", err)
	}
	if info.Version != s.Version.SeedID() {
		return info, fmt.Errorf("seed is for %s, not %s", info.Version, s.Version.SeedID())
	}
	for _, f := range r.File {
		if f.Name == seedManifest {
			continue
		}
		if err := extractSeedFile(s.GameDir, f); err != nil {
			return info, err
		}
	}
	for _, n := range info.Deleted {
		if fs.ValidPath(strings.TrimSuffix(n, "/")) {
			os.Remove(filepath.Join(s.GameDir, filepath.FromSlash(n)))
		}
	}
	if !s.SetUp() {
		return info, fmt.Errorf("seed for %s has no %s", s.Version.ID, s.Version.SetupCheck)
	}
	if info.Daily {
		err = writeMaintained(s.GameDir, info.Built.Local())
	} else {
		err = os.Remove(filepath.Join(s.GameDir, lastMaintFile))
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
	}
	log.Info("applied seed", "version", info.Version, "built", info.Built, "files", len(r.File)-1)
	return info, err
}

func extractSeedFile(dir string, f *zip.File) error {
	name := strings.TrimSuffix(f.Name, "/")
	if !fs.ValidPath(name) || strings.HasPrefix(path.Base(name), ".tw-") {
		return fmt.Errorf("seed: bad file name %q", f.Name)
	}
	dst := filepath.Join(dir, filepath.FromSlash(name))
	if strings.HasSuffix(f.Name, "/") {
		return os.MkdirAll(dst, 0o755)
	}
	b, err := readZipFile(f)
	if err != nil {
		return fmt.Errorf("seed %s: %w", f.Name, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, b, 0o644)
}

func readZipFile(f *zip.File) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

// SeedIndex is the list of seeds served to the browser build, as
// seeds/index.json.
type SeedIndex struct {
	Built time.Time            `json:"built"`
	Seeds map[string]SeedEntry `json:"seeds"` // by version ID
}

// SeedEntry is one seed in the index.
type SeedEntry struct {
	File   string `json:"file"` // relative to the index
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
	Daily  bool   `json:"daily"`
}
