// Command twsite writes the site's static history pages into web/static
// from history/*.yaml: the Versions index and a page per version, the
// Trade Wars Helper pages, the Modern helpers page, and the JSON the play
// page's field guide loads. "make web-build" runs it before cmd/twweb is
// built, so the pages are embedded and deployed with the rest of the site;
// the output is not committed, which keeps history/ the only copy of the
// text.
//
// It is a command rather than a go:generate step because the web build is
// already driven by make (locally, in CI and in the Dockerfile), and its
// output belongs to that build, not to the source tree.
//
//	twsite -history history -out web/static
package main

import (
	"embed"
	"flag"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"strings"

	"github.com/mrdon/twvault/internal/game"
)

//go:embed templates/*.html
var templateFS embed.FS

// outDirs are the directories under -out that twsite owns: it empties
// them before writing, so a page for a removed history file goes away.
var outDirs = []string{"versions", "helpers", "guide", "guides"}

func main() {
	hist := flag.String("history", "history", "the history directory")
	out := flag.String("out", "web/static", "the site's static directory")
	flag.Parse()
	if err := generate(*hist, *out); err != nil {
		fmt.Fprintln(os.Stderr, "twsite:", err)
		os.Exit(1)
	}
}

// generator holds what every page draws on.
type generator struct {
	hist     *History
	versions map[string]game.Version
	order    []game.Version // catalogue order: by game, then version
	helpers  []game.Helper
	served   map[string]bool // archive files twweb serves under /archives/
	tmpl     *template.Template
	out      string
}

func generate(histDir, out string) error {
	h, err := loadHistory(histDir)
	if err != nil {
		return err
	}
	g := &generator{hist: h, versions: map[string]game.Version{}, order: game.All(),
		helpers: game.AllHelpers(), served: map[string]bool{}, out: out}
	for _, v := range g.order {
		g.versions[v.ID] = v
		g.serve(v.Archives)
	}
	for _, hp := range g.helpers {
		g.serve(hp.Archives)
	}
	for id := range h.Games {
		if _, ok := g.versions[id]; !ok {
			return fmt.Errorf("history/games/%s.yaml: no such version in the catalogue", id)
		}
	}
	for id := range h.Helpers {
		if g.helper(id) == nil {
			return fmt.Errorf("history/helpers/%s.yaml: no such helper in the catalogue", id)
		}
	}
	g.tmpl, err = template.New("").Funcs(g.funcs()).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return err
	}
	for _, d := range outDirs {
		if err := os.RemoveAll(filepath.Join(out, d)); err != nil {
			return err
		}
	}
	steps := []func() error{g.versionPages, g.helperPages, g.guides, g.gameHistories, g.playerGuides}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}

// serve records the archives twweb's /archives/ handler serves whole
// (cmd/twweb/archives.go: an archive listed without a file filter), so
// a citation can link to the archive it quotes.
func (g *generator) serve(as []game.Archive) {
	for _, a := range as {
		if len(a.Files) == 0 {
			g.served[a.File] = true
		}
	}
}

func (g *generator) helper(id string) *game.Helper {
	for i := range g.helpers {
		if g.helpers[i].ID == id {
			return &g.helpers[i]
		}
	}
	return nil
}

func (g *generator) write(name string, data []byte) error {
	p := filepath.Join(g.out, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

func (g *generator) render(name, tmpl string, data any) error {
	var b strings.Builder
	if err := g.tmpl.ExecuteTemplate(&b, tmpl, data); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return g.write(name, []byte(b.String()))
}

// playURL opens the play page with a version (and helper) preselected.
func playURL(version, helper string) string {
	u := "/?v=" + version
	if helper != "" {
		u += "&h=" + helper
	}
	return u
}

func (g *generator) funcs() template.FuncMap {
	return template.FuncMap{
		"play":     playURL,
		"inline":   inline,
		"paras":    paras,
		"sentence": sentence,
		// multiline: hard-wrapped or column-aligned source text keeps its
		// lines; single-line text flows as a paragraph.
		"multiline": func(s string) bool { return strings.Contains(strings.TrimSpace(s), "\n") },
		"trim":      strings.TrimSpace,
	}
}
