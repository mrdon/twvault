package dos

import (
	"path/filepath"
	"strings"
	"testing"
)

// No DOS path reaches outside the mapped C: drive: a server runs games
// for untrusted players, and the host directory is all they may touch.
// DOS ignores trailing spaces in names, so ".. " must count as "..".
func TestResolveStaysInRoot(t *testing.T) {
	root := t.TempDir()
	f := NewFS(root)
	paths := []string{
		`..\..\etc\passwd`, `C:\..\..\x`, `D:..\x`, `\..\x`, `../../x`,
		`.. \.. \x`, `..  \x`, `.. .\x`, `... \x`, `C:\GAME\.. \.. \x`,
	}
	check := func() {
		for _, p := range paths {
			got := f.Resolve(p)
			rel, err := filepath.Rel(root, got)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				t.Errorf("cwd %q: Resolve(%q) = %q, outside %q", f.cwd, p, got, root)
			}
		}
	}
	check()
	f.cwd = "GAME"
	check()
}
