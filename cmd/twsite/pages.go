package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/mrdon/twvault/internal/game"
)

// Page is what the shared layout needs.
type Page struct {
	Title string
	Nav   string // the top-nav item to mark: "versions", "helpers" or "guides"
}

type versionRow struct {
	V     game.Version
	Notes string // the version page, if history has one
}

type gameGroup struct {
	Game string
	Rows []versionRow
}

type versionLink struct {
	Label, URL string
	Year       int
	On         bool
}

type archiveLink struct{ Name, URL string }

type versionPage struct {
	Page
	V        game.Version
	E        *Entry
	List     []versionLink
	Helpers  []game.Helper
	HasPage  map[string]bool // helper IDs with a page
	Archives []archiveLink
	Releases []Release // newest first
	Topics   []NoteTopic
	Keys     []CommandGroup
}

func versionURL(id string) string { return "/versions/" + id + ".html" }
func helperURL(id string) string  { return "/helpers/" + id + ".html" }

func (g *generator) versionPages() error {
	var idx []gameGroup
	var list []versionLink
	for _, v := range g.order {
		if len(idx) == 0 || idx[len(idx)-1].Game != v.Game() {
			idx = append(idx, gameGroup{Game: v.Game()})
		}
		row := versionRow{V: v}
		if g.hist.Games[v.ID] != nil {
			row.Notes = versionURL(v.ID)
			list = append(list, versionLink{Label: v.Label(), URL: row.Notes, Year: v.Year})
		}
		idx[len(idx)-1].Rows = append(idx[len(idx)-1].Rows, row)
	}
	if err := g.render("versions/index.html", "versions", struct {
		Page
		Games []gameGroup
	}{Page{Title: "Versions", Nav: "versions"}, idx}); err != nil {
		return err
	}
	for _, id := range sortedKeys(g.hist.Games) {
		v, e := g.versions[id], g.hist.Games[id]
		p := versionPage{Page: Page{Title: v.Title(), Nav: "versions"}, V: v, E: e,
			HasPage: map[string]bool{}, Topics: noteTopics(e.Notes), Keys: groups(e.Commands)}
		for _, l := range list {
			l.On = l.URL == versionURL(id)
			p.List = append(p.List, l)
		}
		for _, h := range g.helpers {
			if h.WorksWith(v) {
				p.Helpers = append(p.Helpers, h)
				p.HasPage[h.ID] = g.hist.Helpers[h.ID] != nil
			}
		}
		p.Archives = g.archiveLinks(v.Archives)
		for i := len(e.Releases) - 1; i >= 0; i-- {
			p.Releases = append(p.Releases, e.Releases[i])
		}
		if err := g.render("versions/"+id+".html", "version", p); err != nil {
			return err
		}
	}
	return nil
}

func (g *generator) archiveLinks(as []game.Archive) []archiveLink {
	var out []archiveLink
	for _, a := range as {
		if g.served[a.File] {
			out = append(out, archiveLink{Name: path.Base(a.File), URL: "/archives/" + a.File})
		}
	}
	return out
}

type helperRow struct {
	H     game.Helper
	E     *Entry
	Games []game.Version
}

type helperPage struct {
	Page
	helperRow
	All      []helperRow
	Archives []archiveLink
	Groups   []CommandGroup
	Releases []Release // newest first
	Topics   []NoteTopic
}

// featured is the release the helpers index quotes and whose
// introductory commands it lists: the newest one the vault ships.
const featured = "twhelp90"

func (g *generator) helperRows() []helperRow {
	var rows []helperRow
	for _, h := range g.helpers {
		e := g.hist.Helpers[h.ID]
		if e == nil {
			continue
		}
		r := helperRow{H: h, E: e}
		for _, v := range g.order {
			if h.WorksWith(v) {
				r.Games = append(r.Games, v)
			}
		}
		rows = append(rows, r)
	}
	return rows
}

func (g *generator) helperPages() error {
	rows := g.helperRows()
	var top helperRow
	for _, r := range rows {
		if r.H.ID == featured {
			top = r
		}
	}
	var intro []CommandGroup
	if top.E != nil {
		intro = groups(top.E.Commands)[:1]
	}
	if err := g.render("helpers/twhelp.html", "twhelp", struct {
		Page
		Rows     []helperRow
		Top      helperRow
		Intro    []CommandGroup
		DefaultV string
	}{Page{Title: "Trade Wars Helper", Nav: "helpers"}, rows, top, intro, defaultGame(top)}); err != nil {
		return err
	}
	for _, r := range rows {
		p := helperPage{Page: Page{Title: r.H.Name, Nav: "helpers"}, helperRow: r, All: rows,
			Archives: g.archiveLinks(r.H.Archives), Groups: groups(r.E.Commands), Topics: noteTopics(r.E.Notes)}
		for i := len(r.E.Releases) - 1; i >= 0; i-- {
			p.Releases = append(p.Releases, r.E.Releases[i])
		}
		if err := g.render("helpers/"+r.H.ID+".html", "helper", p); err != nil {
			return err
		}
	}
	return g.outsidePages()
}

type helperSection struct {
	Title string
	Rows  []*Outside
}

// outsidePages writes the helpers directory (Trade Wars Helper, which
// playable here, then the rest by section) and a page for each helper the
// vault can't run.
func (g *generator) outsidePages() error {
	var secs []helperSection
	for _, id := range sections {
		sec := helperSection{Title: sectionTitles[id]}
		for _, o := range g.hist.Outside {
			if o.Section == id {
				sec.Rows = append(sec.Rows, o)
			}
		}
		if len(sec.Rows) > 0 {
			secs = append(secs, sec)
		}
	}
	if err := g.render("helpers/index.html", "helpers", struct {
		Page
		TWHelpYears string
		Sections    []helperSection
	}{Page{Title: "Helpers", Nav: "helpers"}, g.twhelpYears(), secs}); err != nil {
		return err
	}
	for _, o := range g.hist.Outside {
		if g.helper(o.ID) != nil || o.ID == "twhelp" {
			return fmt.Errorf("history/outside/%s.yaml: the id is taken by a helper the vault runs", o.ID)
		}
		var web []Source
		for _, s := range o.Sources {
			if s.URL != "" {
				web = append(web, s)
			}
		}
		if err := g.render("helpers/"+o.ID+".html", "tool", struct {
			Page
			O   *Outside
			Web []Source
		}{Page{Title: o.Name, Nav: "helpers"}, o, web}); err != nil {
			return err
		}
	}
	return nil
}

// twhelpYears spans the Trade Wars Helper releases the vault ships.
func (g *generator) twhelpYears() string {
	lo, hi := 0, 0
	for _, h := range g.helpers {
		if lo == 0 || h.Year < lo {
			lo = h.Year
		}
		if h.Year > hi {
			hi = h.Year
		}
	}
	if lo == hi {
		return fmt.Sprint(lo)
	}
	return fmt.Sprintf("%d–%d", lo, hi)
}

// defaultGame is the version a helper's Play link opens: 1.03d, which
// every Trade Wars Helper release works with, else its first.
func defaultGame(r helperRow) string {
	for _, v := range r.Games {
		if v.ID == "1.03d" {
			return v.ID
		}
	}
	if len(r.Games) > 0 {
		return r.Games[0].ID
	}
	return ""
}

// shortName drops the leading product name a helper's title repeats,
// for the field guide's tab: "Trade Wars Helper 8.8" -> "TWHELP 8.8".
func shortName(name string) string {
	if v, ok := strings.CutPrefix(name, "Trade Wars Helper "); ok {
		return "TWHELP " + v
	}
	return name
}
