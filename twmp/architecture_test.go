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
// records, so only the win checks may use it; a player's screen, the
// event stream and rivals must not (docs/events.md, fog of war). Tests
// may. Nothing in twmp reads the data files' layout (twdata) directly
// either: it could read anyone's records the same way.
//
// The one exception is twmp-botdiag, the bot review skill's tool
// (.claude/skills/twmp-bot-review): a sysop's diagnostic, run by hand
// on a copy of a game fetched from production, that dumps every
// trader and sets a replayed rival's turns. The server never builds or
// runs it, so nothing it reads reaches a player or a rival in a game.
const botdiag = "twmp/cmd/twmp-botdiag"

func TestOnlyTheRefereeReadsTheCensus(t *testing.T) {
	const census = "github.com/mrdon/twvault/internal/tw103d/census"
	const twdata = "github.com/mrdon/twvault/internal/tw103d/twdata"
	allowed := []string{"twmp/internal/victory", "internal/tw103d/census", botdiag}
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
			// dist is gitignored scratch output (diagnostic tools on
			// copies of a game): never built into twmp.
			if strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "node_modules" || d.Name() == "dist" {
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
			p, _ := strconv.Unquote(imp.Path.Value)
			if p == twdata && strings.HasPrefix(filepath.ToSlash(rel), "twmp/") && !strings.HasPrefix(filepath.ToSlash(rel), botdiag+"/") {
				t.Errorf("%s reads the data files' layout: only the census and twvault's packages may", rel)
			}
			if p != census {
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
