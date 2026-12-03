package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// The history/*.yaml format, as history/README.md describes it. Decoding
// is strict (unknown fields are errors) so a typo in a hand-collected
// file fails the build instead of silently dropping a quote.

// Source says where a quote came from: a member of a bundled archive
// ("ARCHIVE!MEMBER", relative to archives/) and its lines, or a URL.
type Source struct {
	File  string `yaml:"file"`
	Lines string `yaml:"lines"`
	URL   string `yaml:"url"`
	Title string `yaml:"title"` // an outside page's title
	Read  string `yaml:"read"`  // when an outside page was read
}

type Blurb struct {
	Text   string `yaml:"text"`
	Source Source `yaml:"source"`
}

type Release struct {
	Version string   `yaml:"version"`
	Date    string   `yaml:"date"`
	Items   []string `yaml:"items"`
	Source  Source   `yaml:"source"`
}

type Command struct {
	Group          string   `yaml:"group"`
	Keys           string   `yaml:"keys"`
	Text           string   `yaml:"text"`
	RegisteredOnly bool     `yaml:"registered_only"`
	Games          []string `yaml:"games"`
	Source         Source   `yaml:"source"`
}

type Note struct {
	Topic  string `yaml:"topic"`
	Text   string `yaml:"text"`
	Source Source `yaml:"source"`
}

// Entry is one history file: a game version or a helper release.
type Entry struct {
	ID             string    `yaml:"id"`
	Name           string    `yaml:"name"`
	Author         string    `yaml:"author"`
	Released       string    `yaml:"released"`
	ReleasedSource *Source   `yaml:"released_source"`
	Blurbs         []Blurb   `yaml:"blurbs"`
	Releases       []Release `yaml:"releases"`
	Commands       []Command `yaml:"commands"`
	Notes          []Note    `yaml:"notes"`
}

// History is everything under history/.
type History struct {
	Games   map[string]*Entry // by version ID
	Helpers map[string]*Entry // by helper ID
	About   map[string]*About // by game name
	Outside []*Outside        // helpers the vault can't run, in list order
}

func loadHistory(dir string) (*History, error) {
	h := &History{}
	var err error
	if h.Games, err = loadDir(filepath.Join(dir, "games")); err != nil {
		return nil, err
	}
	if h.Helpers, err = loadDir(filepath.Join(dir, "helpers")); err != nil {
		return nil, err
	}
	if h.About, err = loadAbout(dir); err != nil {
		return nil, err
	}
	if h.Outside, err = loadOutside(dir); err != nil {
		return nil, err
	}
	return h, nil
}

func loadDir(dir string) (map[string]*Entry, error) {
	names, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("%s: no history files", dir)
	}
	out := map[string]*Entry{}
	for _, n := range names {
		e, err := loadEntry(n)
		if err != nil {
			return nil, err
		}
		out[e.ID] = e
	}
	return out, nil
}

func loadEntry(path string) (*Entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var e Entry
	if err := dec.Decode(&e); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if want := strings.TrimSuffix(filepath.Base(path), ".yaml"); e.ID != want {
		return nil, fmt.Errorf("%s: id %q does not match the file name", path, e.ID)
	}
	if err := e.check(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &e, nil
}

// check enforces the one rule the site depends on: everything it shows
// carries a source it can cite.
func (e *Entry) check() error {
	bad := func(what string, i int, s Source) error {
		if s.File == "" && s.URL == "" {
			return fmt.Errorf("%s %d has no source", what, i+1)
		}
		return nil
	}
	for i, b := range e.Blurbs {
		if err := bad("blurb", i, b.Source); err != nil {
			return err
		}
	}
	for i, r := range e.Releases {
		if err := bad("release", i, r.Source); err != nil {
			return err
		}
	}
	for i, c := range e.Commands {
		if err := bad("command", i, c.Source); err != nil {
			return err
		}
	}
	for i, n := range e.Notes {
		if err := bad("note", i, n.Source); err != nil {
			return err
		}
	}
	return nil
}

// CommandGroup is a run of commands under one heading, in source order.
type CommandGroup struct {
	Name     string
	Commands []Command
}

// groups keeps the source's grouping and order: a group's first
// appearance fixes its place.
func groups(cmds []Command) []CommandGroup {
	var out []CommandGroup
	at := map[string]int{}
	for _, c := range cmds {
		i, ok := at[c.Group]
		if !ok {
			i = len(out)
			at[c.Group] = i
			out = append(out, CommandGroup{Name: c.Group})
		}
		out[i].Commands = append(out[i].Commands, c)
	}
	return out
}

// NoteTopic is the notes on one topic, in source order.
type NoteTopic struct {
	Topic string
	Notes []Note
}

func noteTopics(notes []Note) []NoteTopic {
	var out []NoteTopic
	at := map[string]int{}
	for _, n := range notes {
		i, ok := at[n.Topic]
		if !ok {
			i = len(out)
			at[n.Topic] = i
			out = append(out, NoteTopic{Topic: n.Topic})
		}
		out[i].Notes = append(out[i].Notes, n)
	}
	return out
}

func sortedKeys(m map[string]*Entry) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
