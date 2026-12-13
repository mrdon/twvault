package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// thief is a ship at 12 outside FedSpace (11 - 12 - 13 - 14), evil
// enough to steal (alignment -150, experience 200: 10 safe holds), at a
// port that buys equipment; 14 buys it too. Ports in bust catch every
// steal there; ports in refuse won't be stolen from.
func thief(bust, refuse map[int]bool) func(*fakeGame) { return thiefCut(bust, refuse, 0) }

// thiefCut is thief at a game whose swipe prompt takes at most cut
// holds (0: no limit), as twvault's steal-holds fix once cut it to two
// digits. "max" takes every empty hold, as the game's default does.
func thiefCut(bust, refuse map[int]bool, cut int) func(*fakeGame) {
	return func(g *fakeGame) {
		outside(g)
		g.here, g.trade = 12, map[int]string{12: "SBB", 14: "SSB"}
		g.status = map[string]any{"alignment": -150, "experience": 200}
		g.ext = func(g *fakeGame, action string, args, done map[string]any) []map[string]any {
			if action != "steal" {
				done["ok"], done["reason"] = false, events.ReasonRefused
				return nil
			}
			switch {
			case bust[g.here]:
				done["ok"], done["reason"] = false, events.ReasonBusted
				g.cargo = map[string]int{}
				return []map[string]any{{"type": events.TypeNotice, "kind": "busted"}}
			case refuse[g.here]:
				done["ok"], done["reason"] = false, events.ReasonRefused
				return nil
			}
			prod, _ := args["product"].(string)
			f, _ := args["count"].(float64)
			n := int(f)
			if args["count"] == "max" {
				total, ok := g.status["holds"].(int)
				if !ok {
					total = holds
				}
				n = total - g.cargo["fuel_ore"] - g.cargo["organics"] - g.cargo["equipment"]
			}
			if cut > 0 {
				n = min(n, cut)
			}
			g.cargo[prod] += n
			g.turns--
			return []map[string]any{{"type": events.TypeNotice, "kind": "stole", "count": n, "product": prod}}
		}
	}
}

func steals(c *call) int {
	return strings.Count(strings.Join(c.g.commands(), "\n"), "steal ")
}

// SSM is offered at a port it can work while the thievery menu is
// open, and sells and steals back the safe holds, round after round.
func TestSSMItem(t *testing.T) {
	c := play(t, &memStore{}, thief(nil, nil))
	v := c.ready(t)
	it, ok := item(v, assist.SectionHere, "ssm")
	if !ok || it.Detail != "Equipment · 10 holds a steal" || len(it.Asks) != 3 {
		t.Fatalf("item %+v", it)
	}
	v = c.runID(t, "ssm", "3", "20", "0")
	if v.Note != "Stole 30 holds in 3 rounds." || steals(c) != 3 {
		t.Fatalf("note %q\n%s", v.Note, strings.Join(c.g.commands(), "\n"))
	}
	if c.g.cargo["equipment"] != 0 {
		t.Fatalf("the last haul wasn't sold: %v", c.g.cargo)
	}

	// Good, or in FedSpace: not offered.
	for name, setup := range map[string]func(*fakeGame){
		"good":     func(g *fakeGame) { g.status["alignment"] = 0 },
		"fedspace": func(g *fakeGame) { g.here, g.trade = 2, map[int]string{2: "SBB"} },
	} {
		c := play(t, &memStore{}, thief(nil, nil), setup)
		if _, ok := item(c.ready(t), assist.SectionHere, "ssm"); ok {
			t.Fatalf("%s: offered", name)
		}
	}
}

// A port that won't be stolen from is left for the next that buys; a
// bust ends the run.
func TestSSMMovesOnAndStopsBusted(t *testing.T) {
	c := play(t, &memStore{}, thief(nil, map[int]bool{12: true}))
	c.g.reveal(13, 14)
	if v := c.runID(t, "ssm", "2", "20", "0"); v.Note != "Stole 20 holds in 2 rounds." || c.g.here != 14 {
		t.Fatalf("refused: %q in %d\n%s", v.Note, c.g.here, strings.Join(c.g.commands(), "\n"))
	}

	c = play(t, &memStore{}, thief(map[int]bool{12: true}, nil))
	v := c.runID(t, "ssm", "5", "20", "0")
	if v.Note != "Busted at 12 after 0 rounds, 0 holds stolen." || v.NoteKind != assist.NoteStopped {
		t.Fatalf("busted: %q (%s)", v.Note, v.NoteKind)
	}
	if _, ok := item(c.ready(t), assist.SectionHere, "ssm"); ok {
		t.Fatal("offered at the port that busted the player")
	}
}

// A steal is the safe size (experience / the divisor) while that is
// fewer than the empty holds, else every empty hold ("max", the game's
// default). The game may take fewer than asked: with twvault's
// steal-holds fix as first written its swipe prompt read two digits
// ("100" stole 10), so a steal of 200 took 99. The note counts what the
// game took.
func TestSSMStealSizes(t *testing.T) {
	for _, c := range []struct {
		name         string
		exp, holds   int
		cut          int
		detail, call string
		note         string
	}{
		{"safe under 99", 1000, 250, 0, "50 holds", `steal {"count":50,"product":"equipment"}`, "Stole 100 holds in 2 rounds."},
		{"safe covers the holds", 4000, 150, 0, "150 holds", `steal {"count":"max","product":"equipment"}`, "Stole 300 holds in 2 rounds."},
		{"safe cut to 99", 4000, 250, 99, "200 holds", `steal {"count":200,"product":"equipment"}`, "Stole 198 holds in 2 rounds."},
	} {
		c := c
		g := play(t, &memStore{}, thiefCut(nil, nil, c.cut), func(g *fakeGame) {
			g.status["experience"], g.status["holds"] = c.exp, c.holds
			g.cargo["equipment"] = c.holds
		})
		it, ok := item(g.ready(t), assist.SectionHere, "ssm")
		if !ok || it.Detail != "Equipment · "+c.detail+" a steal" {
			t.Fatalf("%s: item %+v", c.name, it)
		}
		v := g.runID(t, "ssm", "2", "20", "0")
		cmds := strings.Join(g.g.commands(), "\n")
		if v.Note != c.note || strings.Count(cmds, c.call) != 2 {
			t.Fatalf("%s: note %q\n%s", c.name, v.Note, cmds)
		}
	}
}
