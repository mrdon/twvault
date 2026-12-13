package twtext

import (
	"encoding/json"
	"strings"
	"testing"
)

// The evil path's notices, from sessions captured from rivals probing
// it: the day's first jettison of colonists (the second is silent), and
// a planet bust.
func TestEvilNotices(t *testing.T) {
	type notice struct {
		Kind    string `json:"kind"`
		Seq     int    `json:"seq"`
		Count   int    `json:"count"`
		Product string `json:"product"`
		Sector  int    `json:"sector"`
		Planet  string `json:"planet"`
	}
	read := func(name, kind string) []notice {
		var out []notice
		for _, l := range strings.Split(strings.TrimSpace(decodeSession(t, name, "notice")), "\n") {
			var n notice
			if json.Unmarshal([]byte(l), &n) == nil && n.Kind == kind {
				out = append(out, n)
			}
		}
		return out
	}
	if got := read("103d_jettison.jsonl", "jettisoned"); len(got) != 1 || got[0] != (notice{Kind: "jettisoned", Seq: 23, Count: 20, Product: "colonists"}) {
		t.Errorf("jettisoned: %+v", got)
	}
	if got := read("103d_planet_bust.jsonl", "planet_destroyed"); len(got) != 1 || got[0] != (notice{Kind: "planet_destroyed", Seq: 35, Sector: 230, Planet: "Rock"}) {
		t.Errorf("planet_destroyed: %+v", got)
	}
	// SSM typed 100 at the swipe prompt; the game read "10" and stole
	// 10. The notice counts what the game read, not what was typed.
	want := []notice{{Kind: "stole", Seq: 13, Count: 10, Product: "equipment", Sector: 668}, {Kind: "stole", Seq: 26, Count: 10, Product: "equipment", Sector: 668}}
	if got := read("103d_steal_two_digits.jsonl", "stole"); len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("stole: %+v", got)
	}
}

// A planet bust is news, but not a kill: the Daily Journal the next
// day, from a captured session.
func TestPlanetBustNews(t *testing.T) {
	var kinds []string
	for _, l := range strings.Split(strings.TrimSpace(decodeSession(t, "103d_planet_news.jsonl", "news")), "\n") {
		var n struct{ Kind, Who, Planet string }
		json.Unmarshal([]byte(l), &n)
		kinds = append(kinds, n.Kind+":"+n.Who+":"+n.Planet)
	}
	if got := strings.Join(kinds, " "); !strings.Contains(got, "planet_destroyed:Cap Bust:Rock") || strings.Contains(got, "destroyed:Cap Bust ") {
		t.Errorf("news: %s", got)
	}
}
