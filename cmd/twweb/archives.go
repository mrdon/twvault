package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/mrdon/twvault/archives"
	"github.com/mrdon/twvault/internal/game"
)

// archiveHandler serves the original game archives the browser engine
// installs from, at /archives/<path within archives.FS>. Only files a
// game version or helper lists are served, and /archives/index.json lists them (the
// engine globs it for versions installed from loose files). They are sent
// as stored; the engine checks each archive's SHA-256.
type archiveHandler struct {
	allowed map[string]bool
	index   []byte

	mu    sync.Mutex
	etags map[string]string
}

func newArchiveHandler() *archiveHandler {
	h := &archiveHandler{allowed: map[string]bool{}, etags: map[string]string{}}
	vs := game.All()
	for _, h := range game.AllHelpers() {
		vs = append(vs, game.Version{Archives: h.Archives})
	}
	for _, m := range game.AllMods() {
		vs = append(vs, game.Version{Archives: m.Archives})
	}
	for _, v := range vs {
		for _, a := range v.Archives {
			if len(a.Files) == 0 {
				h.allowed[a.File] = true
				continue
			}
			for _, pat := range a.Files {
				names, _ := fs.Glob(archives.FS, path.Join(a.File, pat))
				for _, n := range names {
					h.allowed[n] = true
				}
			}
		}
	}
	names := make([]string, 0, len(h.allowed))
	for n := range h.allowed {
		names = append(names, n)
	}
	sort.Strings(names)
	h.index, _ = json.Marshal(names)
	return h
}

func (h *archiveHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/archives/")
	if name == "index.json" {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-cache")
		w.Write(h.index)
		return
	}
	if !h.allowed[name] {
		http.NotFound(w, r)
		return
	}
	data, err := archives.FS.ReadFile(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	etag := h.etag(name, data)
	hd := w.Header()
	hd.Set("Content-Type", "application/octet-stream")
	// The names are fixed release files and the engine verifies their
	// checksums, but keep a day's cache so a corrected file gets through.
	hd.Set("Cache-Control", "public, max-age=86400")
	hd.Set("ETag", etag)
	if strings.Contains(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	hd.Set("Content-Length", strconv.Itoa(len(data)))
	if r.Method != http.MethodHead {
		w.Write(data)
	}
}

func (h *archiveHandler) etag(name string, data []byte) string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if e, ok := h.etags[name]; ok {
		return e
	}
	sum := sha256.Sum256(data)
	e := `"` + hex.EncodeToString(sum[:8]) + `"`
	h.etags[name] = e
	return e
}
