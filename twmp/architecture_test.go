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
