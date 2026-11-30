//go:build js

package archives

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sync"
	"syscall/js"
	"time"
)

// FS fetches archives over HTTP on demand, so the browser build doesn't
// carry every game in its .wasm. Each name (e.g. "tw2002/2002103D.ZIP")
// is fetched from BaseURL+name on the page's origin; the installer
// verifies archive checksums as it does for embedded ones. Glob (used for
// loose files) matches against BaseURL+"index.json", the server's list of
// the files it serves.
var FS = &fetchFS{}

// BaseURL is where archives are served, relative to the page (or worker)
// that loaded the program.
var BaseURL = "/archives/"

type fetchFS struct {
	once  sync.Once
	index []string
	err   error
}

var (
	_ fs.ReadFileFS = (*fetchFS)(nil)
	_ fs.GlobFS     = (*fetchFS)(nil)
)

// ReadFile downloads one file. It blocks the calling goroutine (not the
// JS event loop) until the download finishes.
func (f *fetchFS) ReadFile(name string) ([]byte, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	return fetch(BaseURL+name, name)
}

// Open returns the whole file, downloaded, as an fs.File.
func (f *fetchFS) Open(name string) (fs.File, error) {
	data, err := f.ReadFile(name)
	if err != nil {
		return nil, err
	}
	return &memFile{Reader: bytes.NewReader(data), name: path.Base(name), size: int64(len(data))}, nil
}

// Glob matches pattern against the server's file index.
func (f *fetchFS) Glob(pattern string) ([]string, error) {
	if _, err := path.Match(pattern, ""); err != nil {
		return nil, err
	}
	f.once.Do(func() {
		var data []byte
		if data, f.err = fetch(BaseURL+"index.json", "index.json"); f.err == nil {
			f.err = json.Unmarshal(data, &f.index)
		}
	})
	if f.err != nil {
		return nil, f.err
	}
	var out []string
	for _, n := range f.index {
		if ok, _ := path.Match(pattern, n); ok {
			out = append(out, n)
		}
	}
	return out, nil
}

// Fetch downloads url (e.g. a seed, see cmd/twweb-wasm). A missing file
// gives an error matching fs.ErrNotExist.
func Fetch(url string) ([]byte, error) { return fetch(url, path.Base(url)) }

func fetch(url, name string) ([]byte, error) {
	resp, err := await(js.Global().Call("fetch", url))
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", url, err)
	}
	if !resp.Get("ok").Bool() {
		if resp.Get("status").Int() == 404 {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}
		return nil, fmt.Errorf("fetch %s: HTTP %d", url, resp.Get("status").Int())
	}
	buf, err := await(resp.Call("arrayBuffer"))
	if err != nil {
		return nil, fmt.Errorf("fetch %s: %w", url, err)
	}
	arr := js.Global().Get("Uint8Array").New(buf)
	data := make([]byte, arr.Get("length").Int())
	js.CopyBytesToGo(data, arr)
	return data, nil
}

// await blocks until a JS promise settles.
func await(p js.Value) (js.Value, error) {
	type result struct {
		v   js.Value
		err error
	}
	ch := make(chan result, 1)
	ok := js.FuncOf(func(_ js.Value, args []js.Value) any {
		ch <- result{v: args[0]}
		return nil
	})
	fail := js.FuncOf(func(_ js.Value, args []js.Value) any {
		msg := "promise rejected"
		if len(args) > 0 {
			msg = args[0].Call("toString").String()
		}
		ch <- result{err: errors.New(msg)}
		return nil
	})
	defer ok.Release()
	defer fail.Release()
	p.Call("then", ok, fail)
	r := <-ch
	return r.v, r.err
}

// memFile is a downloaded file opened through Open.
type memFile struct {
	*bytes.Reader
	name string
	size int64
}

func (m *memFile) Stat() (fs.FileInfo, error) { return m, nil }
func (m *memFile) Close() error               { return nil }

func (m *memFile) Name() string       { return m.name }
func (m *memFile) Size() int64        { return m.size }
func (m *memFile) Mode() fs.FileMode  { return 0o444 }
func (m *memFile) ModTime() time.Time { return time.Time{} }
func (m *memFile) IsDir() bool        { return false }
func (m *memFile) Sys() any           { return nil }
