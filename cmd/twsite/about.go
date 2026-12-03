package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// history/about/<game>.yaml is a short written history of a whole game
// (who made it, why, how it was received), summarized from the sources
// it lists: unlike the rest of history/ it is not quoted, so the sources
// are kept with it and shown under it.
type About struct {
	Game    string   `yaml:"game"`
	Summary string   `yaml:"summary"`
	Sources []Source `yaml:"sources"`
}

// loadAbout reads history/about, keyed by game name. The folder is
// optional: a game without a write-up just shows its versions.
func loadAbout(dir string) (map[string]*About, error) {
	names, err := filepath.Glob(filepath.Join(dir, "about", "*.yaml"))
	if err != nil {
		return nil, err
	}
	out := map[string]*About{}
	for _, n := range names {
		data, err := os.ReadFile(n)
		if err != nil {
			return nil, err
		}
		dec := yaml.NewDecoder(bytes.NewReader(data))
		dec.KnownFields(true)
		var a About
		if err := dec.Decode(&a); err != nil {
			return nil, fmt.Errorf("%s: %w", n, err)
		}
		if want := strings.TrimSuffix(filepath.Base(n), ".yaml"); gameSlug(a.Game) != want {
			return nil, fmt.Errorf("%s: game %q does not match the file name", n, a.Game)
		}
		if strings.TrimSpace(a.Summary) == "" || len(a.Sources) == 0 {
			return nil, fmt.Errorf("%s: a write-up needs a summary and its sources", n)
		}
		for i, s := range a.Sources {
			if s.File == "" && s.URL == "" {
				return nil, fmt.Errorf("%s: source %d has neither file nor url", n, i+1)
			}
		}
		out[a.Game] = &a
	}
	return out, nil
}
