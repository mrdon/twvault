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
// flee (each once), as 1.03d's do, the game saying only that it left.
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

// A ship that flees is followed a warp when a holo scan shows where,
// and attacked again; without a holo scanner it isn't.
func TestAttackFollows(t *testing.T) {
	c := play(t, &memStore{}, raider(20, 13), withScanner("holo"), func(g *fakeGame) {
		g.ext = wrapFlee(g.ext)
	})
	v := c.runID(t, "attack", "Bob", "0", "0", "3", "0")
	if v.Note != "Destroyed Bob's ship. 2 rounds, 9 fighters lost." || c.g.here != 13 {
		t.Fatalf("note %q in %d\n%s", v.Note, c.g.here, strings.Join(c.g.commands(), "\n"))
	}

	c = play(t, &memStore{}, raider(20, 13), func(g *fakeGame) { g.ext = wrapFlee(g.ext) })
	v = c.runID(t, "attack", "Bob", "0", "0", "3", "0")
	if v.Note != "Bob fled; not following: you have no holo scanner to see where. 1 round, 5 fighters lost." || c.g.here != 12 {
		t.Fatalf("no holo: %q in %d", v.Note, c.g.here)
	}
}

// Never into a sector guarded by someone's fighters (a hazard).
func TestAttackWontFollowIntoFighters(t *testing.T) {
	c := play(t, &memStore{}, raider(20, 13), withScanner("holo"), func(g *fakeGame) {
		g.ext = wrapFlee(g.ext)
		g.holo = map[int]map[string]any{13: {"fighters": map[string]any{"count": 300, "owner": "Bob", "mode": "offensive"}}}
	})
	v := c.runID(t, "attack", "Bob", "0", "0", "3", "0")
	if v.Note != "Bob fled to 13; not following: it is a hazard. 1 round, 5 fighters lost." || c.g.here != 12 {
		t.Fatalf("note %q in %d", v.Note, c.g.here)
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
