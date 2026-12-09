package main

import (
	"regexp"

	"github.com/mrdon/twvault/archives/guides"
)

// The player guides (archives/guides): a list at /guides/, and a page
// per guide that shows its files as text, each beside a link to its
// original bytes at /guides/<id>/<name>.

type guidesPage struct {
	Page
	Guides []guides.Guide
}

type guideFile struct {
	Name, Anchor, Raw, Text string
}

type guidePage struct {
	Page
	G     guides.Guide
	Files []guideFile
}

var notAnchor = regexp.MustCompile(`[^A-Za-z0-9]+`)

func (g *generator) playerGuides() error {
	for _, gd := range guides.All {
		p := guidePage{Page: Page{Title: gd.Title, Nav: "guides"}, G: gd}
		for _, f := range gd.Files {
			data, err := f.Read()
			if err != nil {
				return err
			}
			text, err := gd.Text(data)
			if err != nil {
				return err
			}
			raw := "guides/" + gd.ID + "/" + f.Base()
			if err := g.write(raw, data); err != nil {
				return err
			}
			p.Files = append(p.Files, guideFile{Name: f.Base(), Anchor: "f-" + notAnchor.ReplaceAllString(f.Base(), "-"),
				Raw: "/" + raw, Text: text})
		}
		if err := g.render("guides/"+gd.ID+".html", "guide", p); err != nil {
			return err
		}
	}
	return g.render("guides/index.html", "guides",
		guidesPage{Page: Page{Title: "1.03d guides", Nav: "guides"}, Guides: guides.All})
}
