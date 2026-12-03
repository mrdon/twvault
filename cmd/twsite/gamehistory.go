package main

import (
	"fmt"
	"regexp"
	"strings"
)

// The field guide's History tab: the whole game's story, not just the
// selected version's. Each game gets guide/g/<game>.json with its
// written history (history/about) and every version the vault has, each
// with its own description as its docs give it.

type historyVersion struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Year   int    `json:"year,omitempty"`
	Author string `json:"author,omitempty"`
	Page   string `json:"page,omitempty"`
	Blurb  string `json:"blurb,omitempty"`
}

// historySource is an outside page a write-up summarizes. Archive
// sources aren't listed: the reader can't open them from here.
type historySource struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

type gameHistory struct {
	Game     string           `json:"game"`
	About    string           `json:"about,omitempty"`
	Sources  []historySource  `json:"sources,omitempty"`
	Versions []historyVersion `json:"versions"`
}

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

func gameSlug(game string) string {
	return strings.Trim(nonSlug.ReplaceAllString(strings.ToLower(game), "-"), "-")
}

func gameHistoryURL(game string) string { return "/guide/g/" + gameSlug(game) + ".json" }

func (g *generator) gameHistories() error {
	byGame := map[string]*gameHistory{}
	var games []string
	for _, v := range g.order {
		gh := byGame[v.Game()]
		if gh == nil {
			gh = &gameHistory{Game: v.Game()}
			if a := g.hist.About[v.Game()]; a != nil {
				gh.About = strings.TrimSpace(a.Summary)
				for _, s := range a.Sources {
					if s.URL != "" {
						gh.Sources = append(gh.Sources, historySource{Title: s.Title, URL: s.URL})
					}
				}
			}
			byGame[v.Game()] = gh
			games = append(games, v.Game())
		}
		hv := historyVersion{ID: v.ID, Title: v.Title(), Year: v.Year, Author: v.Author}
		if e := g.hist.Games[v.ID]; e != nil {
			hv.Page = versionURL(v.ID)
			if len(e.Blurbs) > 0 {
				hv.Blurb = e.Blurbs[0].Text
			}
		}
		gh.Versions = append(gh.Versions, hv)
	}
	for name := range g.hist.About {
		if byGame[name] == nil {
			return fmt.Errorf("history/about/%s.yaml: no such game in the catalogue", gameSlug(name))
		}
	}
	for _, name := range games {
		if err := g.writeJSON(strings.TrimPrefix(gameHistoryURL(name), "/"), byGame[name]); err != nil {
			return err
		}
	}
	return nil
}
