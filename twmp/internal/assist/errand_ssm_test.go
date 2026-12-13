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
func thief(bust, refuse map[int]bool) func(*fakeGame) {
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
			n, _ := args["count"].(float64)
			g.cargo[prod] += int(n)
			g.turns--
			return []map[string]any{{"type": events.TypeNotice, "kind": "stole"}}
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

// A steal takes at most 99 holds: 1.03d reads two digits at its swipe
// prompt, so SSM's "100" after selling 250 stole 10 (a player's call).
// With experience for 200 a steal and 250 empty holds, each steal is 99.
func TestSSMStealsAtMost99(t *testing.T) {
	c := play(t, &memStore{}, thief(nil, nil), func(g *fakeGame) {
		g.status["experience"], g.status["holds"] = 4000, 250
		g.cargo["equipment"] = 250
	})
	it, ok := item(c.ready(t), assist.SectionHere, "ssm")
	if !ok || it.Detail != "Equipment · 99 holds a steal" {
		t.Fatalf("item %+v", it)
	}
	v := c.runID(t, "ssm", "2", "20", "0")
	cmds := strings.Join(c.g.commands(), "\n")
	if v.Note != "Stole 198 holds in 2 rounds." || strings.Count(cmds, `steal {"count":99,"product":"equipment"}`) != 2 {
		t.Fatalf("note %q\n%s", v.Note, cmds)
	}
}
