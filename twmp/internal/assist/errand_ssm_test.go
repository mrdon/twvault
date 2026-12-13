package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// kelvin16 is the map around sector 16 from a TW Kelvin player's
// session (December 2026), where SSM went wrong: 16 (BSB) and 379 (SSB)
// are a warp apart both ways and both buy equipment, the one SSM pair
// there; 121 (BBS) next to 379 sells equipment. The player is at 16
// with 250 holds of equipment and nothing empty, alignment -1740 and
// experience 2378 (118 safe holds a steal), as when they started it.
// steals records where each steal was; ports in bust catch every steal,
// ports in refuse won't be stolen from.
func kelvin16(bust, refuse map[int]bool, steals *[]int) func(*fakeGame) {
	return func(g *fakeGame) {
		g.here = 16
		g.warps = map[int][]int{673: {452}, 452: {673, 16}, 16: {847, 452, 379}, 847: {16, 207}, 207: {847},
			379: {121, 16}, 121: {391, 379, 200, 739}, 391: {121}, 200: {121}, 739: {121}}
		g.trade = map[int]string{16: "BSB", 379: "SSB", 121: "BBS", 391: "BSS", 739: "SBS"}
		g.status = map[string]any{"alignment": -1740, "experience": 2378, "holds": 250}
		g.cargo["equipment"] = 250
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
			*steals = append(*steals, g.here)
			prod, _ := args["product"].(string)
			f, _ := args["count"].(float64)
			n := int(f)
			if args["count"] == "max" {
				n = g.status["holds"].(int) - g.cargo["fuel_ore"] - g.cargo["organics"] - g.cargo["equipment"]
			}
			g.cargo[prod] += n
			g.turns--
			return []map[string]any{{"type": events.TypeNotice, "kind": "stole", "count": n, "product": prod}}
		}
	}
}

// kelvin16Play starts the call at 16 with the map around it shown.
func kelvin16Play(t *testing.T, setup ...func(*fakeGame)) *call {
	c := play(t, &memStore{}, setup...)
	c.g.reveal(673, 452, 16, 847, 207, 379, 121, 391, 200, 739)
	c.quiet()
	return c
}

func moves(c *call) []string {
	var out []string
	for _, cmd := range c.g.commands() {
		if strings.HasPrefix(cmd, "move ") {
			out = append(out, cmd)
		}
	}
	return out
}

// SSM from 16 works the SSM pair, 16 ⇄ 379: a sale and a steal at one,
// a warp to the other, and back; the item names that pair.
func TestSSMWorksThePair(t *testing.T) {
	var steals []int
	c := kelvin16Play(t, kelvin16(nil, nil, &steals))
	it, ok := item(c.ready(t), assist.SectionHere, "ssm")
	if !ok || it.Detail != "16 ⇄ 379 · 118 holds a steal" || len(it.Asks) != 3 {
		t.Fatalf("item %+v", it)
	}
	v := c.runID(t, "ssm", "4", "20", "0")
	if v.Note != "Stole 472 holds in 4 rounds." || !slices.Equal(steals, []int{16, 379, 16, 379}) {
		t.Fatalf("note %q, steals at %v\n%s", v.Note, steals, strings.Join(c.g.commands(), "\n"))
	}
	if c.g.cargo["equipment"] != 0 {
		t.Fatalf("the last haul wasn't sold: %v", c.g.cargo)
	}
	for _, m := range moves(c) {
		if !strings.Contains(m, `"sector":379`) && !strings.Contains(m, `"sector":16`) {
			t.Fatalf("left the pair: %s", m)
		}
	}
}

// The player's report: at 16 the sale failed (1.03d broke off the
// haggle), so SSM left for "the nearest port that buys": 379, then 121,
// which sells equipment, and stopped there. Now a broken-off sale is
// tried again at the port's price, and a port that won't buy at all
// drops its pair; with no other pair SSM says so where it is.
func TestSSMStaysOnPairs(t *testing.T) {
	var steals []int
	c := kelvin16Play(t, kelvin16(nil, nil, &steals), func(g *fakeGame) { g.breakOff = map[int]bool{16: true, 379: true} })
	v := c.runID(t, "ssm", "2", "20", "0")
	cmds := strings.Join(c.g.commands(), "\n")
	if v.Note != "Stole 236 holds in 2 rounds." || !strings.Contains(cmds, `"haggle":"none"`) {
		t.Fatalf("broken off: %q\n%s", v.Note, cmds)
	}

	c = kelvin16Play(t, kelvin16(nil, nil, &steals), func(g *fakeGame) { g.dead = map[int]bool{16: true, 379: true} })
	v = c.runID(t, "ssm", "2", "20", "0")
	want := "Stole 0 holds in 0 rounds. 16 wouldn't buy equipment, and there's no other SSM pair to work."
	if v.Note != want || v.NoteKind != assist.NoteStopped || c.g.here != 16 || len(moves(c)) != 0 {
		t.Fatalf("won't buy: %q in %d\n%s", v.Note, c.g.here, strings.Join(c.g.commands(), "\n"))
	}
}

// SSM sells with exact whatever the haggle setting (here quick): the
// one mode that gains and never breaks off on 250-hold equipment lots,
// past 1.03d's 16-bit break-off edge. A sale broken off anyway is tried
// again at the port's price, the last resort; so is the last haul.
func TestSSMSellsExact(t *testing.T) {
	var steals []int
	c := kelvin16Play(t, kelvin16(nil, nil, &steals), func(g *fakeGame) { g.breakOff = map[int]bool{379: true} })
	if v := c.run(t, "H", "quick"); v.Settings.Haggle != "quick" {
		t.Fatalf("settings %+v", v.Settings)
	}
	c.runID(t, "ssm", "2", "20", "0")
	var sells []string
	for _, cmd := range c.g.commands() {
		if strings.HasPrefix(cmd, "trade ") && strings.Contains(cmd, `"sell":{"equipment":"all"}`) {
			sells = append(sells, cmd)
		}
	}
	// 16, then 379 (broken off, again at its price), then the last haul
	// at 379 the same way.
	want := []string{`"haggle":"exact"`, `"haggle":"exact"`, `"haggle":"none"`, `"haggle":"exact"`, `"haggle":"none"`}
	if len(sells) != len(want) {
		t.Fatalf("sales %q\n%s", sells, strings.Join(c.g.commands(), "\n"))
	}
	for i, w := range want {
		if !strings.Contains(sells[i], w) {
			t.Errorf("sale %d: %s, want %s", i, sells[i], w)
		}
	}
}

// Away from the pair SSM goes to its nearer port first; with no pair
// known the item says so and running it sends nothing.
func TestSSMGoesToThePair(t *testing.T) {
	var steals []int
	c := kelvin16Play(t, kelvin16(nil, nil, &steals), func(g *fakeGame) { g.here = 121 })
	c.g.reveal(121)
	if it, ok := item(c.ready(t), assist.SectionHere, "ssm"); !ok || it.Detail != "379 ⇄ 16 · 118 holds a steal" {
		t.Fatalf("item %+v", it)
	}
	if v := c.runID(t, "ssm", "2", "20", "0"); v.Note != "Stole 236 holds in 2 rounds." || !slices.Equal(steals, []int{379, 16}) {
		t.Fatalf("note %q, steals at %v", v.Note, steals)
	}

	c = kelvin16Play(t, kelvin16(nil, nil, &steals), func(g *fakeGame) { g.trade[379] = "SSS" })
	it, ok := item(c.ready(t), assist.SectionHere, "ssm")
	if !ok || it.Detail != "no SSM pair known" {
		t.Fatalf("item %+v", it)
	}
	v := c.runID(t, "ssm", "2", "20", "0")
	if !strings.HasPrefix(v.Note, "No SSM pair to work") || len(c.g.commands()) != 0 {
		t.Fatalf("note %q\n%s", v.Note, strings.Join(c.g.commands(), "\n"))
	}

	// Good: not offered.
	c = kelvin16Play(t, kelvin16(nil, nil, &steals), func(g *fakeGame) { g.status["alignment"] = 0 })
	if _, ok := item(c.ready(t), assist.SectionHere, "ssm"); ok {
		t.Fatal("offered to a good trader")
	}
}

// A bust ends the run; the report then notes the bust, and SSM, which
// works the report's pairs, has none left.
func TestSSMBustAgreesWithReport(t *testing.T) {
	var steals []int
	c := kelvin16Play(t, kelvin16(map[int]bool{16: true}, nil, &steals))
	v := c.runID(t, "ssm", "5", "20", "0")
	if v.Note != "Busted at 16 after 0 rounds, 0 holds stolen." || v.NoteKind != assist.NoteStopped {
		t.Fatalf("busted: %q (%s)", v.Note, v.NoteKind)
	}
	if it, ok := item(c.ready(t), assist.SectionHere, "ssm"); !ok || it.Detail != "no SSM pair known" {
		t.Fatalf("after the bust: %+v", it)
	}
	if r := rows(t, c.run(t, "T")); len(r) != 1 || !strings.HasPrefix(r[0], "16 ⇄ 379\tPort / Port\t") ||
		!strings.Contains(r[0], "busted at 16") {
		t.Fatalf("report %q", r)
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
		var steals []int
		g := kelvin16Play(t, kelvin16(nil, nil, &steals), func(g *fakeGame) {
			g.status["experience"], g.status["holds"] = c.exp, c.holds
			g.cargo["equipment"] = c.holds
			if c.cut > 0 {
				steal := g.ext
				g.ext = func(g *fakeGame, action string, args, done map[string]any) []map[string]any {
					if f, ok := args["count"].(float64); ok && int(f) > c.cut {
						args["count"] = float64(c.cut)
					}
					return steal(g, action, args, done)
				}
			}
		})
		it, ok := item(g.ready(t), assist.SectionHere, "ssm")
		if !ok || it.Detail != "16 ⇄ 379 · "+c.detail+" a steal" {
			t.Fatalf("%s: item %+v", c.name, it)
		}
		v := g.runID(t, "ssm", "2", "20", "0")
		cmds := strings.Join(g.g.commands(), "\n")
		if v.Note != c.note || strings.Count(cmds, c.call) != 2 {
			t.Fatalf("%s: note %q\n%s", c.name, v.Note, cmds)
		}
	}
}
