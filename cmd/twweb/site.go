package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mrdon/twvault/internal/game"
)

// asset is one static file, with its compressed forms.
type asset struct {
	name, ctype, hash string
	data, br          []byte // br: a pre-built name.br, if the build made one

	gzOnce sync.Once
	gz     []byte // name.gz if present, else gzipped on first use
}

// compressible reports whether gzip helps (archives and fonts are already
// compressed).
func (a *asset) compressible() bool {
	switch {
	case strings.HasPrefix(a.ctype, "text/"), strings.Contains(a.ctype, "javascript"),
		strings.Contains(a.ctype, "json"), a.ctype == "application/wasm", a.ctype == "image/svg+xml":
		return len(a.data) > 512
	}
	return false
}

func (a *asset) gzipped() []byte {
	a.gzOnce.Do(func() {
		if a.gz != nil || !a.compressible() {
			return
		}
		var b bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&b, gzip.BestCompression)
		zw.Write(a.data)
		zw.Close()
		a.gz = b.Bytes()
	})
	return a.gz
}

// content is a loaded copy of the front end.
type content struct {
	files map[string]*asset
	index []byte
	hash  string // of index
}

// site serves the front end. Every file is also served at
// /s/<content hash>/<name>, which the page uses and which is cached
// forever; plain URLs are revalidated.
type site struct {
	src    fs.FS
	reload bool // re-read src on each page load (serving from disk)
	cur    atomic.Pointer[content]
	files  map[string]*asset // of the first load, for startup checks
}

func init() {
	// Not every system's MIME table knows these.
	mime.AddExtensionType(".wasm", "application/wasm")
	mime.AddExtensionType(".js", "text/javascript; charset=utf-8")
	mime.AddExtensionType(".woff", "font/woff")
	mime.AddExtensionType(".woff2", "font/woff2")
	mime.AddExtensionType(".txt", "text/plain; charset=utf-8")
}

// loadSite reads the front end from src. With reload, each page load
// re-reads it (see ServeHTTP).
func loadSite(src fs.FS, reload bool) (*site, error) {
	s := &site{src: src, reload: reload}
	c, err := loadContent(src)
	if err != nil {
		return nil, err
	}
	s.cur.Store(c)
	s.files = c.files
	return s, nil
}

func loadContent(src fs.FS) (*content, error) {
	c := &content{files: map[string]*asset{}}
	extra := map[string][]byte{}
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".go") {
			return err
		}
		data, err := fs.ReadFile(src, p)
		if err != nil {
			return err
		}
		if strings.HasSuffix(p, ".gz") || strings.HasSuffix(p, ".br") {
			extra[p] = data
			return nil
		}
		sum := sha256.Sum256(data)
		ctype := mime.TypeByExtension(path.Ext(p))
		if ctype == "" {
			ctype = "application/octet-stream"
		}
		c.files[p] = &asset{name: p, ctype: ctype, hash: hex.EncodeToString(sum[:6]), data: data}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for p, data := range extra {
		if a := c.files[p[:len(p)-3]]; a != nil {
			if strings.HasSuffix(p, ".br") {
				a.br = data
			} else {
				a.gz = data
			}
		}
	}
	return c, c.renderIndex()
}

func (c *content) url(name string) string {
	if a := c.files[name]; a != nil {
		return "/s/" + a.hash + "/" + name
	}
	return "/" + name
}

// regKeys are the TW registration codes set in the environment (see
// game.RegKeyEnvs), as JSON for the page to pass to the engine, which then
// offers the registered versions; "" when none is set. The game runs in
// the visitor's browser, so anyone can read the codes from the page.
var regKeys = func() string {
	keys := map[string]string{}
	for _, env := range game.RegKeyEnvs() {
		if k := os.Getenv(env); k != "" {
			keys[env] = k
		}
	}
	if len(keys) == 0 {
		return ""
	}
	b, _ := json.Marshal(keys)
	return string(b)
}()

// renderIndex fills index.html's {{asset "name"}} links with hashed URLs
// and gives the scripts the engine's URLs.
func (c *content) renderIndex() error {
	idx := c.files["index.html"]
	if idx == nil {
		return fs.ErrNotExist
	}
	t, err := template.New("index").Funcs(template.FuncMap{"asset": c.url}).Parse(string(idx.data))
	if err != nil {
		return err
	}
	urls := map[string]string{}
	for _, n := range []string{"tw.wasm", "wasm_exec.js", "memfs.js", "fsbackend.js", "worker.js"} {
		urls[n] = c.url(n)
	}
	js, _ := json.Marshal(urls)
	var b bytes.Buffer
	if err := t.Execute(&b, map[string]any{"Assets": string(js), "RegKeys": regKeys}); err != nil {
		return err
	}
	c.index = b.Bytes()
	sum := sha256.Sum256(c.index)
	c.hash = hex.EncodeToString(sum[:6])
	return nil
}

func (s *site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	// Serving from disk, every page load re-reads the files, so rebuilt
	// assets and regenerated history pages show up without a restart.
	if s.reload && (strings.HasSuffix(p, "/") || strings.HasSuffix(p, ".html")) {
		if fresh, err := loadContent(s.src); err == nil {
			s.cur.Store(fresh)
		}
	}
	if p == "/" || p == "/index.html" {
		c := s.cur.Load()
		idx := &asset{name: "index.html", ctype: "text/html; charset=utf-8", hash: c.hash, data: c.index}
		serveAsset(w, r, idx, "no-cache")
		return
	}
	c := s.cur.Load()
	name, cache := strings.TrimPrefix(p, "/"), "no-cache"
	hash := ""
	if rest, ok := strings.CutPrefix(p, "/s/"); ok {
		hash, name, _ = strings.Cut(rest, "/")
	}
	// The history pages (cmd/twsite) live in directories with an index:
	// /versions/ serves versions/index.html, and /versions redirects there
	// so the page's links resolve the same either way.
	if strings.HasSuffix(name, "/") {
		name += "index.html"
	} else if c.files[name] == nil && c.files[name+"/index.html"] != nil && hash == "" {
		http.Redirect(w, r, p+"/", http.StatusMovedPermanently)
		return
	}
	a := c.files[name]
	if a == nil || name == "index.html" {
		http.NotFound(w, r)
		return
	}
	if hash != "" && hash == a.hash {
		cache = "public, max-age=31536000, immutable"
	}
	serveAsset(w, r, a, cache)
}

// serveAsset writes a file in the best encoding the client accepts.
func serveAsset(w http.ResponseWriter, r *http.Request, a *asset, cache string) {
	h := w.Header()
	h.Set("Content-Type", a.ctype)
	h.Set("Cache-Control", cache)
	body, etag := a.data, a.hash
	if a.compressible() || a.br != nil {
		h.Add("Vary", "Accept-Encoding")
		switch enc := acceptEncodings(r); {
		case enc["br"] && a.br != nil:
			body, etag = a.br, a.hash+"-br"
			h.Set("Content-Encoding", "br")
		case enc["gzip"] && a.gzipped() != nil:
			body, etag = a.gzipped(), a.hash+"-gz"
			h.Set("Content-Encoding", "gzip")
		}
	}
	etag = `"` + etag + `"`
	h.Set("ETag", etag)
	if match := r.Header.Get("If-None-Match"); match != "" && strings.Contains(match, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method == http.MethodHead {
		return
	}
	w.Write(body)
}

// acceptEncodings parses Accept-Encoding, ignoring q=0 entries.
func acceptEncodings(r *http.Request) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if q := strings.ReplaceAll(params, " ", ""); q == "q=0" || strings.HasPrefix(q, "q=0.0") && strings.Trim(q[2:], "0.") == "" {
			continue
		}
		out[strings.ToLower(name)] = true
	}
	return out
}
