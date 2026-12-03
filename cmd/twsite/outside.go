package main

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// history/outside/<id>.yaml describes a helper the vault can't run (a
// Windows or Java program, a modern client): what it is, where to get
// the original and any version that runs today, and how to start it.
// Like history/about it is written from the sources it lists, not
// quoted, so the sources are required.
type Outside struct {
	ID       string    `yaml:"id"`
	Name     string    `yaml:"name"`
	Section  string    `yaml:"section"` // one of sections
	Order    int       `yaml:"order"`   // place within its section
	Years    string    `yaml:"years"`
	Platform string    `yaml:"platform"`
	Status   string    `yaml:"status"` // short, for the list: "modern", "original only", ...
	Summary  string    `yaml:"summary"`
	History  string    `yaml:"history"`
	Get      []GetLink `yaml:"get"`
	Run      []string  `yaml:"run"`  // download steps, one per platform
	Then     string    `yaml:"then"` // how to start it once installed
	Extra    string    `yaml:"extra"`
	Latest   *Latest   `yaml:"latest"`
	License  string    `yaml:"license"`
	Download string    `yaml:"download"`
	Image    *Image    `yaml:"image"`
	Sources  []Source  `yaml:"sources"`
}

type GetLink struct {
	Label string `yaml:"label"` // "Original", "For modern systems"
	URL   string `yaml:"url"`
	Note  string `yaml:"note"`
}

type Latest struct {
	Name string `yaml:"name"`
	URL  string `yaml:"url"`
	Date string `yaml:"date"`
}

type Image struct {
	Src    string `yaml:"src"`
	Alt    string `yaml:"alt"`
	Width  int    `yaml:"width"`
	Height int    `yaml:"height"`
}

func loadOutside(dir string) ([]*Outside, error) {
	names, err := filepath.Glob(filepath.Join(dir, "outside", "*.yaml"))
	if err != nil {
		return nil, err
	}
	var out []*Outside
	for _, n := range names {
		data, err := os.ReadFile(n)
		if err != nil {
			return nil, err
		}
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		var o Outside
		if err := dec.Decode(&o); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if want := strings.TrimSuffix(filepath.Base(n), ".yaml"); o.ID != want {
			return nil, fmt.Errorf("%s: id %q does not match the file name", n, o.ID)
		}
		if sectionTitles[o.Section] == "" {
			return nil, fmt.Errorf("%s: section %q is not one of %v", n, o.Section, sections)
		}
		if o.Name == "" || strings.TrimSpace(o.Summary) == "" || len(o.Sources) == 0 {
			return nil, fmt.Errorf("%s: needs a name, a summary and its sources", n)
		}
		out = append(out, &o)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Order < out[j].Order })
	return out, nil
}

// sections are the helpers list's groups, in order. The vault's own
// helpers (Trade Wars Helper) come before them all.
var sections = []string{"modern", "windows", "dos"}

var sectionTitles = map[string]string{
	"modern":  "Run today",
	"windows": "Windows era",
	"dos":     "DOS era",
}

var (
	inlineCode = regexp.MustCompile("`([^`]+)`")
	inlineBold = regexp.MustCompile(`\*\*([^*]+)\*\*`)
)

// inline renders the little markup the outside files use: `code` and
// **bold**, on escaped text.
func inline(s string) template.HTML {
	s = html.EscapeString(strings.TrimSpace(s))
	s = inlineCode.ReplaceAllString(s, "<code>$1</code>")
	s = inlineBold.ReplaceAllString(s, "<b>$1</b>")
	return template.HTML(s)
}

// sentence ends s with a full stop unless it already has one.
func sentence(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasSuffix(s, ".") {
		return s
	}
	return s + "."
}

// paras splits blank-line-separated text into paragraphs.
func paras(s string) []template.HTML {
	var out []template.HTML
	for _, p := range regexp.MustCompile(`\n\s*\n`).Split(strings.TrimSpace(s), -1) {
		if p = strings.Join(strings.Fields(p), " "); p != "" {
			out = append(out, inline(p))
		}
	}
	return out
}
