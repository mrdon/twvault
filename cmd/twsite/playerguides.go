package main

import (
	"regexp"

	"github.com/mrdon/twvault/archives/guides"
)

// The player guides (archives/guides): a list at /guides/, and a page
// per guide that shows its files as text, each beside a link to its
// original bytes at /guides/<id>/<name>. Each section of a file
// (guides.Section) is marked with its anchor, so search hits and the
// helper's answers can link to the passage.

type guidesPage struct {
	Page
	Guides []guides.Guide
}

type guideFile struct {
	Name, Anchor, Raw string
	Sections          []guideSection
}

type guideSection struct {
	Anchor, Text string
}

type guidePage struct {
	Page
	G     guides.Guide
	Files []guideFile
}

var notAnchor = regexp.MustCompile(`[^A-Za-z0-9]+`)

func (g *generator) playerGuides() error {
	for _, gd := range guides.All {
		secs, err := gd.Sections()
		if err != nil {
			return err
		}
		p := guidePage{Page: Page{Title: gd.Title, Nav: "guides"}, G: gd}
		for _, f := range gd.Files {
			data, err := f.Read()
			if err != nil {
				return err
			}
			raw := "guides/" + gd.ID + "/" + f.Base()
			if err := g.write(raw, data); err != nil {
				return err
			}
			gf := guideFile{Name: f.Base(), Anchor: "f-" + notAnchor.ReplaceAllString(f.Base(), "-"), Raw: "/" + raw}
			for _, s := range secs {
				if s.File == f.Base() {
					gf.Sections = append(gf.Sections, guideSection{Anchor: s.Anchor(), Text: s.Text})
				}
			}
			p.Files = append(p.Files, gf)
		}
		if err := g.render("guides/"+gd.ID+".html", "guide", p); err != nil {
			return err
		}
	}
	return g.render("guides/index.html", "guides",
		guidesPage{Page: Page{Title: "1.03d guides", Nav: "guides"}, Guides: guides.All})
}
