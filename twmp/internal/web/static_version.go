package web

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
)

// Static files are cached for an hour (cacheStatic), so their URLs carry
// a hash of their contents: a deploy that changes a file changes its URL,
// and browsers fetch the new one at once instead of running stale code.
var staticVersions = func() map[string]string {
	out := map[string]string{}
	static, _ := fs.Sub(staticFS, "static")
	_ = fs.WalkDir(static, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(static, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		out[p] = hex.EncodeToString(sum[:5])
		return nil
	})
	return out
}()

// staticURL is the versioned URL of a file under static/.
func staticURL(name string) string {
	v, ok := staticVersions[name]
	if !ok {
		panic("no static file " + name)
	}
	return "/static/" + name + "?v=" + v
}
