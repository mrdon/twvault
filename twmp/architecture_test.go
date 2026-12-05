package twmp_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const twmpPath = "github.com/mrdon/twvault/twmp"

// TestNothingImportsTwmp keeps the dependency one way: twmp builds on
// twvault, and twvault never depends on twmp, so twmp can be deleted or
// moved to its own repository without touching the rest.
func TestNothingImportsTwmp(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			switch {
			case rel == "twmp", strings.HasPrefix(d.Name(), "."),
				d.Name() == "testdata", d.Name() == "node_modules", rel == "dist":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == twmpPath || strings.HasPrefix(p, twmpPath+"/") {
				t.Errorf("%s imports %s: only twmp may depend on twvault, not the reverse", rel, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestOnlyTheRefereeReadsTheCensus: the census reads every trader's
// records, so only the win checks (and turns, which take it for them)
// may use it; a player's screen, the event stream and rivals must not
// (docs/events.md, fog of war). Tests may.
func TestOnlyTheRefereeReadsTheCensus(t *testing.T) {
	const census = "github.com/mrdon/twvault/internal/tw103d/census"
	allowed := []string{"twmp/internal/victory", "twmp/internal/turns", "internal/tw103d/census"}
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			if p, _ := strconv.Unquote(imp.Path.Value); p != census {
				continue
			}
			ok := false
			for _, a := range allowed {
				ok = ok || strings.HasPrefix(filepath.ToSlash(rel), a+"/")
			}
			if !ok {
				t.Errorf("%s reads the census: only the referee may", rel)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
