package guides

import (
	"strings"
	"testing"
)

func index(t *testing.T) *Index {
	t.Helper()
	ix, err := Default()
	if err != nil {
		t.Fatal(err)
	}
	return ix
}

// A file's sections are contiguous, cover it whole, have unique IDs and
// stay near the size asked for.
func TestSectionsCoverEachFile(t *testing.T) {
	for _, g := range All {
		secs, err := g.Sections()
		if err != nil {
			t.Fatal(err)
		}
		ids := map[string]bool{}
		var text strings.Builder
		file := ""
		for i, s := range secs {
			if ids[s.ID] {
				t.Errorf("%s: duplicate section %s", g.ID, s.ID)
			}
			ids[s.ID] = true
			if s.File != file {
				file = s.File
				if s.Start != 0 {
					t.Errorf("%s/%s starts at %d", g.ID, s.ID, s.Start)
				}
			} else if prev := secs[i-1]; prev.End != s.Start {
				t.Errorf("%s: gap between %s and %s", g.ID, prev.ID, s.ID)
			}
			if s.Title == "" || len(s.Text) != s.End-s.Start {
				t.Errorf("%s/%s: title %q, %d bytes for %d-%d", g.ID, s.ID, s.Title, len(s.Text), s.Start, s.End)
			}
			if len(s.Text) > 3*maxSection {
				t.Errorf("%s/%s is %d bytes", g.ID, s.ID, len(s.Text))
			}
			text.WriteString(s.Text)
		}
		var whole strings.Builder
		for _, f := range g.Files {
			data, _ := f.Read()
			s, _ := g.Text(data)
			whole.WriteString(s)
		}
		if text.String() != whole.String() {
			t.Errorf("%s: sections don't join to the files", g.ID)
		}
	}
}

// Iago's headings name his sections; TWTIPS's numbered ones too.
func TestSectionTitles(t *testing.T) {
	ix := index(t)
	want := map[string]bool{"Ferrengi": false, "Attacks/invasions": false, "Your ship: StarMaster": false}
	for _, s := range ix.Sections() {
		if _, ok := want[s.Title]; ok {
			want[s.Title] = true
		}
	}
	for title, seen := range want {
		if !seen {
			t.Errorf("no section titled %q", title)
		}
	}
}

// Real questions find the sections that answer them.
func TestSearch(t *testing.T) {
	ix := index(t)
	for _, tc := range []struct {
		query string
		want  []string // one of the top 3 hits' guide/title/text has each
	}{
		{"attack a planet", []string{"planet"}},
		{"photon missile", []string{"photon"}},
		{"how do I steal from a port", []string{"steal"}},
		{"where is the stardock", []string{"stardock"}},
		{"ferrengi", []string{"Ferrengi"}},
	} {
		hits := ix.Search(tc.query, 3)
		if len(hits) == 0 {
			t.Errorf("%q: no hits", tc.query)
			continue
		}
		for _, w := range tc.want {
			ok := false
			for _, h := range hits {
				s, found := ix.Section(h.Guide, h.Section)
				if !found {
					t.Fatalf("%q: hit %s/%s not found", tc.query, h.Guide, h.Section)
				}
				if strings.Contains(strings.ToLower(s.Title+s.Text), strings.ToLower(w)) {
					ok = true
				}
			}
			if !ok {
				t.Errorf("%q: top hits lack %q: %+v", tc.query, w, hits)
			}
		}
		for _, h := range hits {
			t.Logf("%q: %.2f %s %s %q: %s", tc.query, h.Score, h.Guide, h.Section, h.Title, h.Snippet)
			if h.Snippet == "" || strings.Contains(h.Snippet, "\n") || !strings.HasPrefix(h.URL, Site+h.Guide+".html#s-") {
				t.Errorf("%q: hit %+v", tc.query, h)
			}
		}
	}
	if hits := ix.Search("the of and", 3); len(hits) != 0 {
		t.Errorf("stop words matched %+v", hits)
	}
	if hits := ix.Search("xyzzyplugh", 3); len(hits) != 0 {
		t.Errorf("nonsense matched %+v", hits)
	}
}

func TestSectionLookup(t *testing.T) {
	ix := index(t)
	s := ix.Sections()[0]
	if got, ok := ix.Section(s.Guide, s.ID); !ok || got.Text != s.Text {
		t.Fatal("first section not found")
	}
	if _, ok := ix.Section("iago", "nope-1"); ok {
		t.Fatal("found a section that doesn't exist")
	}
}
