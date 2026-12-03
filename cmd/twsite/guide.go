package main

import (
	"encoding/json"
	"strings"
)

// The play page's field guide loads guide/v/<version>.json for the game
// keys and release notes, and guide/h/<helper>.json for the selected
// helper's commands. Citations are resolved here so the page's script
// only lays them out.

type guideText struct {
	Text string `json:"text"`
}

type guideCmd struct {
	Keys string `json:"k"`
	Text string `json:"t"`
	Reg  bool   `json:"reg,omitempty"`
}

type guideGroup struct {
	Name string     `json:"name"`
	Cmds []guideCmd `json:"cmds"`
}

type guideRelease struct {
	Version string   `json:"version"`
	Date    string   `json:"date,omitempty"`
	Items   []string `json:"items"`
}

type versionGuide struct {
	ID      string        `json:"id"`
	Title   string        `json:"title"`
	Page    string        `json:"page"`
	Keys    []guideGroup  `json:"keys"`
	Latest  *guideRelease `json:"latest,omitempty"`
	Count   int           `json:"releases"`
	Blurbs  []guideText   `json:"blurbs,omitempty"`
	Release string        `json:"released,omitempty"`
	History string        `json:"history"` // the whole game's guide/g file
}

type helperGuide struct {
	ID     string       `json:"id"`
	Name   string       `json:"name"`
	Short  string       `json:"short"`
	Page   string       `json:"page"`
	Usage  []guideText  `json:"usage,omitempty"`
	Groups []guideGroup `json:"groups"`
}

func (g *generator) guideGroups(cmds []Command) []guideGroup {
	var out []guideGroup
	for _, cg := range groups(cmds) {
		gg := guideGroup{Name: cg.Name}
		for _, c := range cg.Commands {
			gg.Cmds = append(gg.Cmds, guideCmd{Keys: c.Keys, Text: c.Text, Reg: c.RegisteredOnly})
		}
		out = append(out, gg)
	}
	return out
}

func (g *generator) guides() error {
	for _, id := range sortedKeys(g.hist.Games) {
		v, e := g.versions[id], g.hist.Games[id]
		vg := versionGuide{ID: id, Title: v.Title(), Page: versionURL(id), Keys: g.guideGroups(e.Commands),
			Count: len(e.Releases), Release: e.Released, History: gameHistoryURL(v.Game())}
		if n := len(e.Releases); n > 0 {
			r := e.Releases[n-1]
			vg.Latest = &guideRelease{Version: r.Version, Date: r.Date, Items: r.Items}
		}
		for _, b := range e.Blurbs {
			vg.Blurbs = append(vg.Blurbs, guideText{Text: b.Text})
		}
		if err := g.writeJSON("guide/v/"+id+".json", vg); err != nil {
			return err
		}
	}
	for _, r := range g.helperRows() {
		hg := helperGuide{ID: r.H.ID, Name: r.H.Name, Short: shortName(r.H.Name), Page: helperURL(r.H.ID),
			Groups: g.guideGroups(r.E.Commands)}
		// The helper's own words on how its commands are typed, shown
		// above the list.
		for _, n := range r.E.Notes {
			if n.Topic == "usage" && strings.Contains(n.Text, "/") && len(hg.Usage) < 2 {
				hg.Usage = append(hg.Usage, guideText{Text: n.Text})
			}
		}
		if err := g.writeJSON("guide/h/"+r.H.ID+".json", hg); err != nil {
			return err
		}
	}
	return nil
}

func (g *generator) writeJSON(name string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return g.write(name, b)
}
