package assist_test

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// starStore keeps the stars in memory, as the account does.
type starStore struct {
	mu    sync.Mutex
	ids   []string // nil: never chosen
	saves int
}

func (s *starStore) Load(context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.ids), nil
}

func (s *starStore) Save(_ context.Context, ids []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ids, s.saves = slices.Clone(ids), s.saves+1
	return nil
}

func (s *starStore) get() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.ids)
}

func starredIn(v assist.View, id string) bool {
	it, _ := itemByID(v, id)
	return it.Starred
}

func TestStarsDefaults(t *testing.T) {
	c := playWith(t, assist.Options{Stars: &starStore{}})
	v := c.ready(t)
	for _, id := range []string{"goto", "smartmove", "explore"} {
		if !starredIn(v, id) {
			t.Errorf("%s not starred by default", id)
		}
	}
	for _, s := range v.Sections {
		for _, it := range s.Items {
			if want := s.ID == assist.SectionHere; it.Pinned != want {
				t.Errorf("%s in %s: pinned %v", it.ID, s.ID, it.Pinned)
			}
			if (s.ID == assist.SectionReports || s.ID == assist.SectionSettings) && it.Starred {
				t.Errorf("%s in %s starred: not an action", it.ID, s.ID)
			}
		}
	}
}

func TestStarToggleSavesAndReloads(t *testing.T) {
	st := &starStore{}
	c := playWith(t, assist.Options{Stars: st})
	v := c.ready(t)
	if starredIn(v, "smartmove") == false {
		t.Fatal("smart move starts starred")
	}
	n := c.quiet()
	c.in <- assist.Input{Star: "smartmove", Starred: false}
	v = c.v.after(t, n, "unstarred", func(v assist.View) bool { return !starredIn(v, "smartmove") })
	if !starredIn(v, "goto") {
		t.Fatal("unstarring one dropped the other defaults")
	}
	// Starring works by ID: an item not offered here is kept for later.
	n = c.quiet()
	c.in <- assist.Input{Star: "pair:3:2", Starred: true}
	c.v.after(t, n, "starred", func(assist.View) bool { return slices.Contains(st.get(), "pair:3:2") })
	got := st.get()
	if slices.Contains(got, "smartmove") || !slices.Contains(got, "goto") || !slices.Contains(got, "explore") {
		t.Fatalf("saved %v", got)
	}
	c.hangUp(t)

	// The next call, in any game, reads them back.
	c2 := playWith(t, assist.Options{Stars: st})
	v = c2.ready(t)
	if starredIn(v, "smartmove") || !starredIn(v, "goto") {
		t.Fatalf("stars not reloaded: smartmove %v goto %v", starredIn(v, "smartmove"), starredIn(v, "goto"))
	}
}

func TestStarKeepsReportAndKeys(t *testing.T) {
	c := playWith(t, assist.Options{Stars: &starStore{ids: []string{}}})
	v := c.run(t, "P", "4") // a report: Path to 4
	if v.Report == nil {
		t.Fatal("no report")
	}
	if starredIn(v, "goto") {
		t.Fatal("an empty list of stars starred goto")
	}
	n := c.quiet()
	c.in <- assist.Input{Star: "goto", Starred: true}
	v = c.v.after(t, n, "starred", func(v assist.View) bool { return starredIn(v, "goto") })
	if v.Report == nil {
		t.Fatal("starring closed the report")
	}
	// Keys work for every item, starred or not.
	if it, ok := itemByID(v, "smartmove"); !ok || it.Key != "M" || it.Starred {
		t.Fatalf("smart move: %+v", it)
	}
}
