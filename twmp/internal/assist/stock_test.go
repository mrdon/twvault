package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// stocked gives ports 2 (SBB) and 3 (BSS) stock, of 1,000 at most,
// and starts the ship at 3. The pair is 3 ⇄ 2: Equipment from 3 to 2,
// Fuel Ore back.
func stocked(two, three map[string]int) func(*fakeGame) {
	return func(g *fakeGame) {
		g.here = 3
		g.stock = map[int]map[string]int{2: two, 3: three}
	}
}

func full() map[string]int {
	return map[string]int{"fuel_ore": 1000, "organics": 1000, "equipment": 1000}
}

func pairUp(t *testing.T, c *call) {
	t.Helper()
	c.g.reveal(2)
	c.v.until(t, "pair known", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) == 1 })
	c.quiet()
	c.g.forget()
}

// F17: pair trading stops once the port selling the product is under
// the percent asked, said in the note, after selling what is aboard.
func TestPairStopsAtPercent(t *testing.T) {
	three := full()
	three["equipment"] = 400 // 40%: each load of 20 takes 2%
	c := play(t, &memStore{}, stocked(full(), three))
	pairUp(t, c)
	v := c.run(t, "1", "10", "38")
	if !strings.HasPrefix(v.Note, "Stopped: 3 Equipment at 36% (< 38%). 2 of 10 rounds") || v.NoteKind != assist.NoteDone {
		t.Fatalf("note %q", v.Note)
	}
	if c.g.cargo["fuel_ore"]+c.g.cargo["equipment"]+c.g.cargo["organics"] != 0 {
		t.Fatalf("cargo left aboard: %v", c.g.cargo)
	}
}

// F17: it stops when a port has less than a full load left, whatever
// the percent.
func TestPairStopsWhenEmpty(t *testing.T) {
	three := full()
	three["equipment"] = 50
	c := play(t, &memStore{}, stocked(full(), three))
	pairUp(t, c)
	v := c.run(t, "1", "10", "0")
	if !strings.HasPrefix(v.Note, "Stopped: 3 Equipment: 10, under a load (20). 2 of 10 rounds") {
		t.Fatalf("note %q", v.Note)
	}
}

// F17: found low at the port it came back to, with a load from the
// other port aboard: it sells that load first, buys nothing, and stops.
func TestPairStopDoesNotStrand(t *testing.T) {
	two := full()
	two["equipment"] = 45 // 2 buys 45 more Equipment: 4%
	c := play(t, &memStore{}, stocked(two, full()))
	pairUp(t, c)
	v := c.run(t, "1", "10", "30")
	if !strings.HasPrefix(v.Note, "Stopped: 2 Equipment at 2% (< 30%). 1 of 10 rounds") {
		t.Fatalf("note %q", v.Note)
	}
	cmds := c.g.commands()
	if last := cmds[len(cmds)-1]; last != `trade {"haggle":"exact","sell":{"fuel_ore":"all"}}` {
		t.Fatalf("last %s of %q", last, cmds)
	}
	if c.g.cargo["fuel_ore"] != 0 {
		t.Fatalf("Fuel Ore stranded: %v", c.g.cargo)
	}
}

// F17: a pair already under the setting doesn't start: the note says
// why and when it regrows; the pairs list says it is low.
func TestPairLowAtStart(t *testing.T) {
	three := full()
	three["equipment"] = 200
	c := play(t, &memStore{}, stocked(full(), three))
	pairUp(t, c)
	c.run(t, "1", "1", "0") // one round: the reports are known now
	c.g.forget()
	v := c.ready(t)
	it, _ := item(v, assist.SectionHere, "pair:3:2")
	if it.Detail != "Equipment / Fuel Ore · 3 low (18%)" {
		t.Fatalf("pair detail %q", it.Detail)
	}
	// Its hover says what each port had, and how long ago.
	if !strings.Contains(it.More, "Equipment: 3 sells 180 (18%), 2 buys") || !strings.Contains(it.More, "Seen ") {
		t.Fatalf("pair hover %q", it.More)
	}
	v = c.run(t, "1", "10")
	want := "Not started: 3 Equipment at 18% (< 30%); regrows 5%/day, retry in ~3 days."
	if v.Note != want || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
}

// In a game whose ports regrow faster, the helper says so and counts
// the days with the game's rate.
func TestPairLowGameRegrowth(t *testing.T) {
	three := full()
	three["equipment"] = 200
	c := playWith(t, assist.Options{Regrowth: fixes.PortRegen{Percent: 10, Days: 10}}, stocked(full(), three))
	pairUp(t, c)
	c.run(t, "1", "1", "0")
	c.g.forget()
	v := c.ready(t)
	if it, _ := item(v, assist.SectionHere, "pair:3:2"); !strings.Contains(it.More, "ports regrow 10% a day.") {
		t.Fatalf("pair hover %q", it.More)
	}
	v = c.run(t, "1", "10")
	if want := "Not started: 3 Equipment at 18% (< 30%); regrows 10%/day, retry in ~2 days."; v.Note != want {
		t.Fatalf("note %q", v.Note)
	}
}

// F17: "Stop at port %" is a setting, kept in the notebook, and the
// default of Pair trade's question.
func TestStopAtSetting(t *testing.T) {
	store := &memStore{}
	c := play(t, store)
	if v := c.run(t, "C", "25%"); v.Note != "Stop at 25%." {
		t.Fatalf("note %q", v.Note)
	}
	if v := c.run(t, "C", "120"); !strings.HasPrefix(v.Note, "Stop at what percent?") {
		t.Fatalf("note %q", v.Note)
	}
	c.hangUp(t)
	next := play(t, store, func(g *fakeGame) { g.here = 2 })
	next.g.reveal(3)
	v := next.v.until(t, "pair", func(v assist.View) bool { _, ok := item(v, assist.SectionHere, "pair:3:2"); return ok })
	it, _ := item(v, assist.SectionHere, "pair:3:2")
	if v.Settings.StopAt != 25 || it.Asks[1].Prompt != "Stop at %" || it.Asks[1].Default != "25" {
		t.Fatalf("settings %+v, item %+v", v.Settings, it)
	}
}

// F17: "Trade here, then at N" doesn't start when either port is low
// on the load it would carry.
func TestTradeToLow(t *testing.T) {
	three := full()
	three["equipment"] = 250
	c := play(t, &memStore{}, stocked(full(), three), func(g *fakeGame) { g.cargo["fuel_ore"] = 20 })
	pairUp(t, c)
	c.runID(t, "trade", "Nothing") // sells the Fuel Ore: 3's report is known now
	c.g.forget()
	v := c.runID(t, "tradeto:2")
	want := "Not started: 3 Equipment at 25% (< 30%); regrows 5%/day, retry in ~1 day."
	if v.Note != want {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
}

// A script sees a pair run low: pairs()' .low and the port's .stock
// say so, pair() refused for it has reason "low", and one that runs
// low part way ends ok with reason "low".
func TestScriptSeesLowPairs(t *testing.T) {
	src := `meta = {"name": "Low"}

def main(a):
    first = pair(3, 2, rounds=1)
    p = pairs()[0]
    eq = sector(3).port.stock.equipment
    r = pair(3, 2, rounds=10)
    return "%s|%s|%d|%s|%s|%s|%s" % (first.reason, p.low, eq.percent, r.ok, r.kind, r.reason, sector(3).port.stock.organics.percent)
`
	three := full()
	three["equipment"] = 200
	c := playWith(t, assist.Options{Scripts: scripts(src)}, stocked(full(), three))
	pairUp(t, c)
	v := c.runID(t, "script:1", "0")
	if want := "|3 Equipment at 18% (< 30%)|18|False|failed|low|100"; v.Note != want {
		t.Fatalf("note %q, want %q", v.Note, want)
	}

	part := `meta = {"name": "Part"}

def main(a):
    r = pair(3, 2, rounds=10, stop_at=38)
    return "%s|%s|%s" % (r.ok, r.kind, r.reason)
`
	three = full()
	three["equipment"] = 400
	c = playWith(t, assist.Options{Scripts: scripts(part)}, stocked(full(), three))
	pairUp(t, c)
	if v := c.runID(t, "script:1", "0"); v.Note != "True|done|low" {
		t.Fatalf("part way: %q", v.Note)
	}
}
