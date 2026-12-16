package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// raider puts the ship at 12 outside FedSpace (11 - 12 - 13 - 14) with
// 100 fighters, and Bob's Merchant Cruiser there with his fighters. An
// attack kills one of his fighters for each sent, losing one for every
// two killed; a ship left with fighters warps to the next sector in
// flee (each once), as 1.03d's do, the game saying only that it left;
// the sector it went to reads 40 denser.
func raider(his int, flee ...int) func(*fakeGame) {
	return func(g *fakeGame) {
		outside(g)
		g.here, g.fighters = 12, 100
		bob := func(n int) map[string]any {
			return map[string]any{"traders": []map[string]any{{"name": "Bob", "ship_type": "Pescador Merchant Cruiser", "fighters": n}}}
		}
		g.shown = map[int]map[string]any{12: bob(his)}
		at := 12
		g.ext = func(g *fakeGame, action string, args, done map[string]any) []map[string]any {
			if action != "attack" || args["who"] != "Bob" || at != g.here {
				done["ok"], done["reason"] = false, events.ReasonNoTarget
				return nil
			}
			sent := int(args["fighters"].(float64))
			killed := min(sent, his)
			his -= killed
			g.fighters -= killed / 2
			out := []map[string]any{{"type": events.TypeCombat, "who": "Bob", "sent": sent, "lost": killed / 2,
				"left": g.fighters, "killed": killed, "enemy_left": his}}
			delete(g.shown, at)
			switch {
			case his == 0:
				out = append(out, map[string]any{"type": events.TypeNotice, "kind": "destroyed_ship", "who": "Bob", "count": 500})
			case len(flee) > 0:
				at, flee = flee[0], flee[1:]
				g.shown[at] = bob(his)
				if g.mass == nil {
					g.mass = map[int]int{}
				}
				g.mass[at] += 40
				out = append(out, map[string]any{"type": events.TypeNotice, "kind": "left_sector", "who": "Bob"})
			default:
				g.shown[at] = bob(his)
			}
			return out
		}
	}
}

// Attack is offered with a ship here and fighters aboard, and sends
// what the target needs: his fighters × his odds / yours, a tenth more.
func TestAttackItem(t *testing.T) {
	c := play(t, &memStore{}, raider(20))
	v := c.ready(t)
	it, ok := item(v, assist.SectionHere, "attack")
	if !ok || it.Detail != "Bob · 20 fighters" || !slices.Equal(it.Asks[0].Choices, []string{"Bob"}) {
		t.Fatalf("item %+v", it)
	}
	if v := c.runID(t, "attack", "Bob", "0", "0", "3", "0"); v.Note != "Destroyed Bob's ship. 1 round, 10 fighters lost." {
		t.Fatalf("note %q", v.Note)
	}
	if got := c.g.commands(); !slices.Contains(got, `attack {"fighters":23,"who":"Bob"}`) {
		t.Fatalf("sent %q", got)
	}
	if _, ok := item(c.ready(t), assist.SectionHere, "attack"); ok {
		t.Fatal("still offered with Bob's ship destroyed")
	}

	// No fighters, or nobody here: not offered.
	for name, setup := range map[string]func(*fakeGame){
		"no fighters": func(g *fakeGame) { g.fighters = 0 },
		"nobody":      func(g *fakeGame) { g.shown = nil },
		"federal": func(g *fakeGame) {
			g.shown = map[int]map[string]any{12: {"traders": []map[string]any{{"name": "Fed", "kind": "federal"}}}}
		},
	} {
		c := play(t, &memStore{}, raider(20), setup)
		if _, ok := item(c.ready(t), assist.SectionHere, "attack"); ok {
			t.Fatalf("%s: offered", name)
		}
	}
}

// Aliens are targets, good or evil, as the display names them (with a
// title); a Federal ship never is.
func TestAttackAliens(t *testing.T) {
	c := play(t, &memStore{}, raider(20), func(g *fakeGame) {
		g.shown = map[int]map[string]any{12: {"traders": []map[string]any{
			{"name": "Ensign Hutho Vuethosh", "kind": "alien", "fighters": 121},
			{"name": "Annoyance Chusu Zeixash", "kind": "alien", "fighters": 97},
			{"name": "Captain Zyrain", "kind": "federal", "fighters": 75000},
			{"name": "Bob", "fighters": 20},
		}}}
	})
	it, ok := item(c.ready(t), assist.SectionHere, "attack")
	want := []string{"Ensign Hutho Vuethosh", "Annoyance Chusu Zeixash", "Bob"}
	if !ok || !slices.Equal(it.Asks[0].Choices, want) || !strings.Contains(it.More, "alignment") {
		t.Fatalf("item %+v", it)
	}
}

// Too few fighters to spare: no attack at all.
func TestAttackTooStrong(t *testing.T) {
	c := play(t, &memStore{}, raider(500))
	v := c.runID(t, "attack", "Bob", "0", "0", "3", "0")
	if v.Note != "Bob has 500 fighters: about 551 needed, 100 to spare. 0 rounds, 0 fighters lost." || v.NoteKind != assist.NoteStopped {
		t.Fatalf("note %q", v.Note)
	}
	if got := strings.Join(c.g.commands(), "\n"); strings.Contains(got, "attack") {
		t.Fatalf("attacked:\n%s", got)
	}
}

// A ship that flees is followed a warp to the one neighbour whose
// density rose, and attacked again: no holo scan, even with a holo
// scanner aboard.
func TestAttackFollows(t *testing.T) {
	for _, kind := range []string{"density", "holo"} {
		c := play(t, &memStore{}, raider(20, 13), withScanner(kind), func(g *fakeGame) {
			g.ext = wrapFlee(g.ext)
		})
		v := c.runID(t, "attack", "Bob", "0", "0", "3", "0")
		got := strings.Join(c.g.commands(), "\n")
		if v.Note != "Destroyed Bob's ship. 2 rounds, 9 fighters lost." || c.g.here != 13 {
			t.Fatalf("%s: note %q in %d\n%s", kind, v.Note, c.g.here, got)
		}
		if strings.Contains(got, `"holo"`) {
			t.Fatalf("%s: holo scanned\n%s", kind, got)
		}
	}
}

// When none or several neighbours rose, a density scanner can't tell
// where it went; nor can a ship with no long range scanner.
func TestAttackCantTell(t *testing.T) {
	for _, c := range []struct {
		name, scanner, why string
		also               func(g *fakeGame)
	}{
		{"two", "density", "can't tell where it went (2 sectors changed)", func(g *fakeGame) { g.mass[11] += 5 }},
		{"none", "density", "can't tell where it went (no sector changed)", func(g *fakeGame) { g.mass[13] -= 40 }},
		{"no scanner", "", "you have no long range scanner to see where", func(*fakeGame) {}},
	} {
		call := play(t, &memStore{}, raider(20, 13), withScanner(c.scanner), func(g *fakeGame) {
			g.ext = alsoOnFlee(wrapFlee(g.ext), c.also)
		})
		v := call.runID(t, "attack", "Bob", "0", "0", "3", "0")
		if want := "Bob fled; not following: " + c.why + ". 1 round, 5 fighters lost."; v.Note != want || call.g.here != 12 {
			t.Fatalf("%s: %q in %d", c.name, v.Note, call.g.here)
		}
	}
}

// Several neighbours rose: a holo scan (1 turn) shows which one it is in.
func TestAttackHoloSettles(t *testing.T) {
	c := play(t, &memStore{}, raider(20, 13), withScanner("holo"), func(g *fakeGame) {
		g.ext = alsoOnFlee(wrapFlee(g.ext), func(g *fakeGame) { g.mass[11] += 5 })
	})
	v := c.runID(t, "attack", "Bob", "0", "0", "3", "0")
	got := strings.Join(c.g.commands(), "\n")
	if !strings.HasPrefix(v.Note, "Destroyed Bob's ship. 2 rounds, 9 fighters lost. Holo 11 (1 turn)") || c.g.here != 13 || !strings.Contains(got, `scan {"kind":"holo"}`) {
		t.Fatalf("note %q in %d\n%s", v.Note, c.g.here, got)
	}
}

// Never into a sector guarded by someone's fighters: one whose density
// was unexplained before it fled, or a hazard a holo scan shows.
func TestAttackWontFollowIntoFighters(t *testing.T) {
	c := play(t, &memStore{}, raider(20, 13), withScanner("density"), func(g *fakeGame) {
		g.ext = wrapFlee(g.ext)
		g.mass = map[int]int{13: 1500}
	})
	v := c.runID(t, "attack", "Bob", "0", "0", "3", "0")
	if v.Note != "Bob fled to 13; not following: its density was unexplained before. 1 round, 5 fighters lost." || c.g.here != 12 {
		t.Fatalf("density: %q in %d", v.Note, c.g.here)
	}

	c = play(t, &memStore{}, raider(20, 13), withScanner("holo"), func(g *fakeGame) {
		g.ext = alsoOnFlee(wrapFlee(g.ext), func(g *fakeGame) { g.mass[11] += 5 })
		g.holo = map[int]map[string]any{13: {"fighters": map[string]any{"count": 300, "owner": "Bob", "mode": "offensive"}}}
	})
	v = c.runID(t, "attack", "Bob", "0", "0", "3", "0")
	if v.Note != "Bob fled to 13; not following: it is a hazard. 1 round, 5 fighters lost. Holo 11 (1 turn): clear (density 5, 0 expected). Holo 13 (1 turn): 300 fighters." || c.g.here != 12 {
		t.Fatalf("holo: %q in %d", v.Note, c.g.here)
	}
}

// alsoOnFlee runs also after an attack Bob flees: other changes next
// door.
func alsoOnFlee(next func(*fakeGame, string, map[string]any, map[string]any) []map[string]any, also func(*fakeGame)) func(*fakeGame, string, map[string]any, map[string]any) []map[string]any {
	return func(g *fakeGame, action string, args, done map[string]any) []map[string]any {
		out := next(g, action, args, done)
		for _, ev := range out {
			if ev["kind"] == "left_sector" {
				also(g)
			}
		}
		return out
	}
}

// wrapFlee makes the first attack kill only half of what it would, so
// Bob lives to flee.
func wrapFlee(next func(*fakeGame, string, map[string]any, map[string]any) []map[string]any) func(*fakeGame, string, map[string]any, map[string]any) []map[string]any {
	first := true
	return func(g *fakeGame, action string, args, done map[string]any) []map[string]any {
		if action == "attack" && first {
			first = false
			args["fighters"] = args["fighters"].(float64) / 2
		}
		return next(g, action, args, done)
	}
}

// A script naming a Federal ship is refused before anything is sent.
func TestScriptAttackFederal(t *testing.T) {
	src := `meta = {"name": "Fed"}

def main(a):
    attack(who = "Captain Zyrain", fighters = 10)
    return "attacked"
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) {
		g.fighters = 100
		g.shown = map[int]map[string]any{g.here: {"traders": []map[string]any{
			{"name": "Captain Zyrain", "kind": "federal", "fighters": 75000}}}}
	})
	v := c.runID(t, "script:1", "0")
	if !strings.Contains(v.Note, "Captain Zyrain is a Federal ship") {
		t.Fatalf("note %q", v.Note)
	}
	if got := strings.Join(c.g.commands(), "\n"); strings.Contains(got, "attack") {
		t.Fatalf("attacked:\n%s", got)
	}
}
