package assist_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

const pickHome = `
meta = {"name": "Pick", "asks": [{"id": "p", "prompt": "Planet", "kind": "planet"}]}

def main(a):
    p = a["p"]
    ps = planets()
    return "%s %d %s %d %s %s %d" % (p.name, p.number, p.key, p.colonists["organics"], p.here, p.hops, len(ps))
`

// A planet pick offers the player's planets by key with labels, hands
// main the planet's record, and remembers the pick by its key.
func TestPlanetPick(t *testing.T) {
	store := &memStore{}
	c := playStore(t, store, assist.Options{Scripts: scripts(pickHome)}, func(g *fakeGame) {
		g.onHome = map[string]int{"organics": 7}
	})
	atHome(t, c)
	it, ok := scriptItem(c.ready(t), "Pick")
	if !ok || it.Detail != "" {
		t.Fatalf("item %+v", it)
	}
	a := it.Asks[0]
	if !slices.Equal(a.Choices, []string{"4:1"}) || !slices.Equal(a.Labels, []string{"Home #1 (sector 4, here)"}) ||
		a.Default != "4:1" || a.Search {
		t.Fatalf("ask %+v", a)
	}
	if v := c.runID(t, it.ID, "", "0"); v.Note != "Home 1 4:1 7 True 0 1" {
		t.Fatalf("note %q", v.Note)
	}
	// Typed: a name, a #number or a sector find it too; a stranger doesn't.
	for _, typed := range []string{"home", "#1", "4"} {
		if v := c.runID(t, it.ID, typed, "0"); v.NoteKind != assist.NoteDone {
			t.Fatalf("%q: %q", typed, v.Note)
		}
	}
	if v := c.runID(t, it.ID, "Theirs", "0"); v.NoteKind != assist.NoteFailed || !strings.Contains(v.Note, `none of your planets is "Theirs"`) {
		t.Fatalf("theirs: %q", v.Note)
	}
}

// With no planet known the script is listed, saying why, and refused.
func TestPlanetPickNone(t *testing.T) {
	src := strings.Replace(pickHome, `"kind": "planet"`, `"kind": "planet", "citadel": 1`, 1)
	c := playWith(t, assist.Options{Scripts: scripts(pickHome, src)})
	it, ok := scriptItem(c.ready(t), "Pick")
	if !ok || it.Detail != "no planets known" {
		t.Fatalf("item %+v", it)
	}
	if v := c.runID(t, "script:1", "", "0"); v.NoteKind != assist.NoteFailed ||
		v.Note != "Pick needs one of your planets (no planets known): land on one first." {
		t.Fatalf("note %q", v.Note)
	}
	atHome(t, c)
	// Home has no citadel: a Citadel 1 pick still has none to offer.
	v := c.ready(t)
	s := section(t, v, assist.SectionScripts)
	if !slices.Contains(s, "Pick") {
		t.Fatalf("scripts %q", s)
	}
	for _, x := range v.Sections {
		for _, it := range x.Items {
			if it.ID == "script:2" && it.Detail != "no planet with Citadel 1+" {
				t.Fatalf("citadel pick %+v", it)
			}
		}
	}
}

// Optional adds None; main gets None for it.
func TestPlanetPickOptional(t *testing.T) {
	src := `
meta = {"name": "Maybe", "asks": [{"id": "p", "prompt": "Planet", "kind": "planet", "optional": True}]}
def main(a):
    return "got %s" % a["p"]
`
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	it, _ := scriptItem(c.ready(t), "Maybe")
	if a := it.Asks[0]; it.Detail != "" || !slices.Equal(a.Choices, []string{"none"}) || a.Default != "none" || a.Labels[0] != "None" {
		t.Fatalf("item %+v", it)
	}
	if v := c.runID(t, it.ID, "", "0"); v.Note != "got None" {
		t.Fatalf("note %q", v.Note)
	}
}

// Hundreds of planets: the pick lists the nearest few and searches the
// rest; planets() has them all.
func TestPlanetPickMany(t *testing.T) {
	src := `
meta = {"name": "Count", "asks": [{"id": "p", "prompt": "Planet", "kind": "planet"}]}
def main(a):
    return "%s %d" % (a["p"].name, len(planets()))
`
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	var ps []map[string]any
	for i := range 300 {
		ps = append(ps, map[string]any{"type": events.TypePlanet, "number": 100 + i, "sector": 1 + i%4,
			"name": fmt.Sprintf("P%d", i), "owner": "Ann", "products": []any{}})
	}
	c.g.wait(ps, nil)
	v := c.v.until(t, "planets known", func(v assist.View) bool {
		it, ok := scriptItem(v, "Count")
		return ok && len(it.Asks[0].Choices) > 1
	})
	it, _ := scriptItem(v, "Count")
	a := it.Asks[0]
	if len(a.Choices) != 30 || !a.Search || !strings.HasPrefix(a.Labels[0], "P0 #100 (sector 1, here)") {
		t.Fatalf("ask: %d choices, search %v, %q", len(a.Choices), a.Search, a.Labels[:2])
	}
	if v := c.runID(t, it.ID, "#399", "0"); v.Note != "P299 300" {
		t.Fatalf("note %q", v.Note)
	}
	// The pick is remembered even beyond the nearest 30.
	it, _ = scriptItem(c.ready(t), "Count")
	if a := it.Asks[0]; a.Default != "4:399" || !slices.Contains(a.Choices, "4:399") {
		t.Fatalf("default %q", a.Default)
	}
}

// A planet pick refuses what the helper fills itself.
func TestPlanetAskParse(t *testing.T) {
	for src, want := range map[string]string{
		`{"id": "p", "kind": "planet", "default": 1}`:      "a planet pick has no default",
		`{"id": "p", "kind": "planet", "choices": ["a"]}`:  "a planet pick has no choices",
		`{"id": "p", "kind": "planet", "citadel": 9}`:      "citadel is a level",
		`{"id": "p", "prompt": "Sector", "citadel": 1}`:    `citadel is for "kind": "planet"`,
		`{"id": "p", "kind": "planet", "optional": "yes"}`: "optional is True or False",
		`{"id": "p", "kind": "moon"}`:                      "kind is sector or planet",
	} {
		_, err := assist.ParseScript(`meta = {"name": "x", "asks": [` + src + `]}
def main(a):
    pass
`)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", src, err, want)
		}
	}
}

// twoPlanets puts Home (#1, 30 organics and 5 fuel ore colonists) and
// Barn (#5, room for cap) in sector 4, and lands, takes and leaves
// colonists on them.
func twoPlanets(cap int) func(*fakeGame) {
	return func(g *fakeGame) {
		names := map[int]string{1: "Home", 5: "Barn"}
		col := map[int]map[string]int{1: {"organics": 30, "fuel_ore": 5}, 5: {}}
		on := 0
		show := func(n int) map[string]any {
			var prods []map[string]any
			for _, p := range []string{"fuel_ore", "organics", "equipment"} {
				prods = append(prods, map[string]any{"product": p, "colonists": col[n][p], "amount": 0, "daily": 0, "on_board": 0})
			}
			return map[string]any{"type": events.TypePlanet, "number": n, "sector": 4, "name": names[n], "class": "M",
				"owner": "Ann", "products": prods}
		}
		g.pre = func(g *fakeGame, action string, args, done map[string]any) ([]map[string]any, bool) {
			switch action {
			case "land":
				n := int(args["planet"].(float64))
				on, g.prompt, done["planet"] = n, events.PromptPlanet, n
				return []map[string]any{show(n)}, true
			case "liftoff":
				on, g.prompt = 0, events.PromptCommand
				done["sector"] = g.here
				return nil, true
			case "planet":
				var moved []map[string]any
				take, _ := args["take"].(map[string]any)
				leave, _ := args["leave"].(map[string]any)
				tc, _ := take["colonists"].(map[string]any)
				lc, _ := leave["colonists"].(map[string]any)
				for grp := range tc {
					n := min(col[on][grp], holds-g.aboard)
					col[on][grp] -= n
					g.aboard += n
					moved = append(moved, map[string]any{"product": "colonists", "side": "take", "count": n, "group": grp})
				}
				for grp, amt := range lc {
					total := 0
					for _, x := range col[on] {
						total += x
					}
					n := min(int(amt.(float64)), g.aboard, cap-total)
					col[on][grp] += n
					g.aboard -= n
					moved = append(moved, map[string]any{"product": "colonists", "side": "leave", "count": n, "group": grp})
				}
				done["moved"] = moved
				return nil, true
			}
			return nil, false
		}
	}
}

// Move colonists between two planets in one sector: no warps, a load a
// trip, landing on each by its number, until the source is empty.
func TestMoveColonists(t *testing.T) {
	c := play(t, &memStore{}, twoPlanets(100))
	v := knowTwo(t, c)
	it, _ := item(v, assist.SectionPlanets, "movecol")
	if it.Key != "" || len(it.Asks) != 4 || it.Asks[0].Labels[0] != "Barn #5 (sector 4, here)" {
		t.Fatalf("item %+v", it)
	}
	if v := c.runID(t, "movecol", "4:1", "4:1", "", "0"); v.NoteKind != assist.NoteFailed || !strings.Contains(v.Note, "other than") {
		t.Fatalf("same planet: %q", v.Note)
	}
	c.g.forget()
	v = c.runID(t, "movecol", "Home", "#5", "", "0")
	if v.Note != "Moved 35 colonists from Home to Barn in 2 trips; Home is empty." {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	for _, cmd := range c.g.commands() {
		if strings.HasPrefix(cmd, "move") || strings.HasPrefix(cmd, "plot") {
			t.Fatalf("warped between planets in one sector: %q", c.g.commands())
		}
	}
	want := []string{`land {"planet":1}`, `planet {"take":{"colonists":{"organics":"max"}}}`, `liftoff {}`,
		`land {"planet":5}`, `planet {"leave":{"colonists":{"organics":20}}}`, `liftoff {}`}
	if got := c.g.commands(); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Fatalf("sent %q", got)
	}
}

// A full target ends it, saying what is still aboard.
func TestMoveColonistsFull(t *testing.T) {
	c := play(t, &memStore{}, twoPlanets(12))
	knowTwo(t, c)
	v := c.runID(t, "movecol", "4:1", "4:5", "", "0")
	if v.NoteKind != assist.NoteFailed || v.Note != "Barn is full: 8 colonists still aboard. Moved 12 in 1 trips." {
		t.Fatalf("note %q", v.Note)
	}
}

// knowTwo flies to 4 and shows both planets' displays, as landing on
// each would, back at the command prompt.
func knowTwo(t *testing.T, c *call) assist.View {
	t.Helper()
	c.run(t, "G", "4")
	var evs []map[string]any
	for _, n := range []float64{1, 5} {
		ev, _ := c.g.pre(c.g, "land", map[string]any{"planet": n}, map[string]any{})
		evs = append(evs, ev...)
	}
	c.g.mu.Lock()
	c.g.prompt = events.PromptCommand
	c.g.mu.Unlock()
	c.g.wait(evs, nil)
	v := c.v.until(t, "two planets", func(v assist.View) bool { _, ok := item(v, assist.SectionPlanets, "movecol"); return ok })
	c.g.forget()
	return v
}
