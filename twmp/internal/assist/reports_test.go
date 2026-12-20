package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

func rows(t *testing.T, v assist.View) []string {
	t.Helper()
	if v.Report == nil {
		t.Fatalf("no report; note %q", v.Note)
	}
	return v.Report.Rows
}

// F4: a known route is shown at once; otherwise the computer plots it,
// for no turns.
func TestPath(t *testing.T) {
	c := play(t, &memStore{})
	v := c.run(t, "P", "4")
	if r := rows(t, v); !slices.Equal(r, []string{"1 > 2 > 3 > 4 (3 hops)"}) {
		t.Fatalf("rows %q", r)
	}
	wantCommands(t, c.g, `plot {"to":4}`)
	if *v.Ship.Turns != 100 {
		t.Fatalf("turns %d", *v.Ship.Turns)
	}
	// The course taught the warps: no plot the second time.
	c.g.forget()
	if r := rows(t, c.run(t, "P", "3")); r[0] != "1 > 2 > 3 (2 hops)" {
		t.Fatalf("rows %q", r)
	}
	wantCommands(t, c.g)

	// A report shows until the next input.
	c.in <- assist.Input{Stop: true}
	c.v.until(t, "report cleared", func(v assist.View) bool { return v.Report == nil })

	if v := c.run(t, "P", "999"); v.Note != "No route to 999." {
		t.Fatalf("note %q", v.Note)
	}
}

// F11: dead ends, tunnels and one-way warps among the sectors seen.
func TestDeadEnds(t *testing.T) {
	c := play(t, &memStore{})
	c.g.reveal(2, 3, 4)
	r := rows(t, c.run(t, "D"))
	if !slices.Equal(r, []string{"Dead end\t1\t\t1\t0\t100%", "Dead end\t4\t\t1\t3\t100%"}) {
		t.Fatalf("rows %q", r)
	}

	c.g.mu.Lock()
	c.g.warps[2], c.g.warps[5] = []int{1, 3, 5}, []int{6, 7}
	c.g.mu.Unlock()
	c.g.reveal(2, 5)
	r = rows(t, c.run(t, "D"))
	if !slices.Contains(r, "One-way warp\t2 → 5\tno warp back from 2\t1\t66%") &&
		!slices.ContainsFunc(r, func(s string) bool { return strings.HasPrefix(s, "One-way warp\t2 → 5\t") }) {
		t.Fatalf("no one-way warp: %q", r)
	}
	// Deepest first: dead end 4 lies two sectors down the tunnel from 2
	// (its entrance, nearer, before it).
	if len(r) < 3 || !strings.HasPrefix(r[0], "Tunnel\t2\t2 sectors to dead end 4\t2\t") || !strings.HasPrefix(r[1], "Dead end\t4\t\t2\t") ||
		!strings.HasPrefix(r[len(r)-1], "One-way warp\t") {
		t.Fatalf("not by depth: %q", r)
	}
	for _, row := range r {
		if s := strings.Split(row, "\t")[1]; s == "6" || s == "7" {
			t.Fatalf("an unseen sector listed: %q", row)
		}
	}
	wantCommands(t, c.g)
}

// A pocket behind one entrance that isn't a line is a bubble, its depth
// the farthest of its sectors from the entrance.
func TestBubbleInDeadEnds(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.warps[1] = []int{2, 20}
		g.warps[20], g.warps[21], g.warps[22] = []int{1, 21}, []int{20, 22, 23}, []int{21, 23}
		g.warps[23], g.warps[24] = []int{21, 22, 24}, []int{23}
	})
	c.g.reveal(2, 3, 4, 20, 21, 22, 23, 24)
	r := rows(t, c.run(t, "D"))
	if !slices.ContainsFunc(r, func(s string) bool {
		return strings.HasPrefix(s, "Bubble\t20\t4 sectors behind it: 21 22 23 24\t3\t1\t")
	}) {
		t.Fatalf("no bubble: %q", r)
	}
}

func TestNoDeadEnds(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.warps[1] = []int{2, 3} })
	if v := c.run(t, "D"); v.Note != "No dead ends known." {
		t.Fatalf("note %q", v.Note)
	}
}

// F12: the ports seen, with what they trade and the last report, by
// hops; kept for the next call.
func TestPortsReport(t *testing.T) {
	store := &memStore{}
	c := play(t, store)
	if v := c.run(t, "R"); v.Note != "No ports seen." {
		t.Fatalf("note %q", v.Note)
	}
	c.g.reveal(2, 3)
	// A port report as 1.03d's decoder writes it (103d_trades.want).
	c.g.wait([]map[string]any{{"type": events.TypePort, "sector": 3, "name": "Port", "products": []map[string]any{
		{"product": "fuel_ore", "status": "buying", "amount": 2710, "percent": 100, "on_board": 0},
		{"product": "organics", "status": "selling", "amount": 2610, "percent": 90, "on_board": 0},
		{"product": "equipment", "status": "selling", "amount": 1860, "percent": 80, "on_board": 0}}}}, nil)
	v := c.run(t, "R")
	if !slices.Equal(v.Report.Columns, []string{"Sector", "Port", "Class", "Trades", "Fuel Ore", "Organics", "Equipment", "Seen", "Hops", "Note"}) {
		t.Fatalf("columns %q", v.Report.Columns)
	}
	r := rows(t, v)
	if len(r) != 2 || r[0] != "2\tPort\t1\tSBB\tS\tB\tB\t\t1\t" ||
		!strings.HasPrefix(r[1], "3\tPort\t1\tBSS\tB 2710 100%\tS 2610 90%\tS 1860 80%\t") || !strings.HasSuffix(r[1], "\t2\t") {
		t.Fatalf("rows %q", r)
	}
	wantCommands(t, c.g)
	c.hangUp(t)

	if r := rows(t, play(t, store).run(t, "R")); len(r) != 2 {
		t.Fatalf("forgotten: %q", r)
	}
}

// Ports a warp apart both ways that both buy equipment are SSM pairs.
func TestSSMPairs(t *testing.T) {
	c := play(t, &memStore{})
	if v := c.run(t, "T"); v.Note != "No SSM pairs known." {
		t.Fatalf("note %q", v.Note)
	}
	c.g.mu.Lock()
	c.g.trade[3] = "BSB" // 2 is SBB: both buy equipment (both in FedSpace, 1-10)
	c.g.mu.Unlock()
	c.g.reveal(2, 3)
	v := c.run(t, "T")
	if !slices.Equal(v.Report.Columns, []string{"Pair", "Ports", "Equipment", "Note", "Hops"}) {
		t.Fatalf("columns %q", v.Report.Columns)
	}
	if r := rows(t, v); !slices.Equal(r, []string{"2 ⇄ 3\tPort / Port\t? / ?\t2 in FedSpace, 3 in FedSpace\t1"}) {
		t.Fatalf("rows %q", r)
	}
	wantCommands(t, c.g)
}

// A pair SSM may work lists before a nearer busted one: busted pairs
// close by once filled the report and hid the clean ones.
func TestSSMPairsWorkableFirst(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.warps[1] = []int{2, 20}
		g.warps[20], g.warps[21], g.warps[22] = []int{1, 21}, []int{20, 22}, []int{21, 23}
		g.warps[23], g.warps[24] = []int{22, 24}, []int{23}
		g.trade[20], g.trade[21], g.trade[22], g.trade[23], g.trade[24] = "SSB", "SSB", "SSS", "SSB", "SSB"
	})
	c.g.reveal(20, 21, 22, 23, 24)
	c.run(t, "G", "20")
	c.g.wait([]map[string]any{{"type": events.TypeNotice, "kind": "busted",
		"text": "You start your droids loading the cargo and Suddenly you're Busted!"}}, nil)
	c.run(t, "G", "1")
	c.g.forget()
	r := rows(t, c.run(t, "T"))
	if len(r) != 2 || !strings.HasPrefix(r[0], "23 ⇄ 24\t") || !strings.HasSuffix(r[0], "\t\t4") ||
		!strings.HasPrefix(r[1], "20 ⇄ 21\t") || !strings.Contains(r[1], "\tbusted at 20") || !strings.HasSuffix(r[1], "\t1") {
		t.Fatalf("rows %q", r)
	}
	wantCommands(t, c.g)
}

// A bust shows in Hazards (SSM keeps out of the port), and Forget
// hazard clears it, for a bust that no longer counts.
func TestBustInHazards(t *testing.T) {
	c := play(t, &memStore{})
	c.g.wait([]map[string]any{{"type": events.TypeNotice, "kind": "busted",
		"text": "You start your droids loading the cargo and Suddenly you're Busted!"}}, nil)
	r := rows(t, c.run(t, "Z"))
	if !slices.ContainsFunc(r, func(s string) bool { return strings.HasPrefix(s, "1\tbusted (SSM skips it)\t") }) {
		t.Fatalf("no bust: %q", r)
	}
	if v := c.run(t, "U", "1"); v.Note != "Forgot 1." {
		t.Fatalf("note %q", v.Note)
	}
	if v := c.run(t, "Z"); v.Note != "No hazards." {
		t.Fatalf("still listed: %q %+v", v.Note, v.Report)
	}
	wantCommands(t, c.g)
}

// A note shows in the reports; an "avoid" note is a hazard until
// forgotten, which drops the note too.
func TestSectorNotes(t *testing.T) {
	c := play(t, &memStore{})
	c.g.reveal(2, 3)
	if v := c.run(t, "N", "2", "  Ferrengal   home "); v.Note != "Noted 2: Ferrengal home" {
		t.Fatalf("note %q", v.Note)
	}
	if r := rows(t, c.run(t, "R")); !slices.ContainsFunc(r, func(s string) bool { return strings.HasPrefix(s, "2\t") && strings.HasSuffix(s, "\tFerrengal home") }) {
		t.Fatalf("no note in Ports: %q", r)
	}
	if v := c.run(t, "N", "4", "Avoid: Pete's mines"); v.Note != "Noted 4: Avoid: Pete's mines" {
		t.Fatalf("note %q", v.Note)
	}
	if r := rows(t, c.run(t, "Z")); !slices.Contains(r, "4\tyour note: Avoid: Pete's mines\t") {
		t.Fatalf("avoid note not a hazard: %q", r)
	}
	if v := c.run(t, "U", "4"); v.Note != "Forgot 4." {
		t.Fatalf("note %q", v.Note)
	}
	if v := c.run(t, "Z"); v.Note != "No hazards." {
		t.Fatalf("still listed: %q %+v", v.Note, v.Report)
	}
	if v := c.run(t, "N", "2", ""); v.Note != "Removed the note on 2." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
}

// A note shows on arrival: at the end of the errand that flew there.
func TestSectorNoteOnArrival(t *testing.T) {
	c := play(t, &memStore{})
	c.run(t, "N", "4", "Ferrengal")
	if v := c.run(t, "G", "4"); !strings.HasSuffix(v.Note, "Sector 4: Ferrengal") {
		t.Fatalf("note %q", v.Note)
	}
}

// tradingPairs runs the Trading pairs report, which has no key.
func tradingPairs(t *testing.T, c *call) assist.View {
	t.Helper()
	v := c.ready(t)
	if !slices.Contains(section(t, v, assist.SectionReports), "Trading pairs") {
		t.Fatal("no Trading pairs in Reports")
	}
	it, ok := textui.PickID(v, "tradepairs")
	if !ok {
		t.Fatalf("no tradepairs:\n%s", textui.Menu(v))
	}
	return c.runID(t, it.ID)
}

// F21: every known two-way pair, by what it trades (equipment ⇄
// organics, equipment ⇄ fuel ore, the rest), then hops, then the units
// it can trade (unknown last); one-way pairs left out, a busted port
// noted, not hidden; nothing sent.
func TestTradingPairs(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.warps[1] = []int{2, 20}
		g.warps[20], g.warps[21], g.warps[25] = []int{1, 21, 22, 25}, []int{20}, []int{20}
		g.warps[22], g.warps[23], g.warps[24] = []int{20, 23}, []int{22, 24}, []int{23}
		g.trade[4] = "BBB" // buys 3's goods, sells nothing back: one-way, left out
		g.trade[20], g.trade[21], g.trade[25] = "BSB", "SBS", "SBS"
		g.trade[22], g.trade[23], g.trade[24] = "BSB", "SBS", "BSS"
	})
	if v := tradingPairs(t, c); v.Note != "No trading pairs known." {
		t.Fatalf("note %q", v.Note)
	}
	c.g.reveal(2, 3, 4, 20, 21, 22, 23, 24, 25)
	report := func(s int, status []string, amount, percent []int) map[string]any {
		var ps []map[string]any
		for i, prod := range []string{"fuel_ore", "organics", "equipment"} {
			ps = append(ps, map[string]any{"product": prod, "status": status[i], "amount": amount[i], "percent": percent[i], "on_board": 0})
		}
		return map[string]any{"type": events.TypePort, "sector": s, "name": "Port", "products": ps}
	}
	// 25 ⇄ 20 can trade 300 units now (organics, 20 to 25); 21 ⇄ 20,
	// as near and trading the same, has no report: after it.
	c.g.wait([]map[string]any{
		report(20, []string{"buying", "selling", "buying"}, []int{1000, 500, 800}, []int{100, 50, 40}),
		report(25, []string{"selling", "buying", "selling"}, []int{900, 300, 2000}, []int{90, 30, 100})}, nil)
	// Busted at 2, then home again.
	c.run(t, "G", "2")
	c.g.wait([]map[string]any{{"type": events.TypeNotice, "kind": "busted",
		"text": "You start your droids loading the cargo and Suddenly you're Busted!"}}, nil)
	c.run(t, "G", "1")
	if v := c.run(t, "N", "22", "Ferrengal"); v.Note != "Noted 22: Ferrengal" {
		t.Fatalf("note %q", v.Note)
	}
	c.g.forget()

	v := tradingPairs(t, c)
	if !slices.Equal(v.Report.Columns, []string{"Pair", "Trades", "Stock", "Units", "Hops", "Note"}) {
		t.Fatalf("columns %q", v.Report.Columns)
	}
	r := rows(t, v)
	want := []string{
		"25 ⇄ 20\tEquipment ⇄ Organics\t100% → 40%, 50% → 30%\t300\t1\t",
		"21 ⇄ 20\tEquipment ⇄ Organics\t? → 40%, 50% → ?\t?\t1\t",
		"23 ⇄ 22\tEquipment ⇄ Organics\t? → ?, ? → ?\t?\t2\t22: Ferrengal",
		"3 ⇄ 2\tEquipment ⇄ Fuel Ore\t",
		"24 ⇄ 23\tOrganics ⇄ Fuel Ore\t? → ?, ? → ?\t?\t3\t",
	}
	if len(r) != len(want) {
		t.Fatalf("rows\n%q\nwant\n%q", r, want)
	}
	for i, w := range want {
		if !strings.HasPrefix(r[i], w) || i != 3 && r[i] != w {
			t.Fatalf("row %d %q, want %q\nall %q", i, r[i], w, r)
		}
	}
	if !strings.Contains(r[3], "\tbusted at 2") || !strings.HasSuffix(r[3], "3 in FedSpace, 2 in FedSpace") {
		t.Fatalf("busted pair %q", r[3])
	}
	wantCommands(t, c.g)
}

// A pair the helper won't trade (a hazard) lists after a farther one it
// would, in Trading pairs and in the Pairs list: the few in view are
// ones to run.
func TestTradingPairsTradableFirst(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		// 20 ⇄ 21 is as near as 3 ⇄ 2 (by 3, not the hazard), which
		// leads on its sector without the demotion.
		g.warps[1], g.warps[3] = []int{2, 3, 20}, []int{1, 2, 4}
		g.warps[20], g.warps[21] = []int{1, 21}, []int{20}
		g.trade[20], g.trade[21] = "BSS", "SBB" // like 3 ⇄ 2: equipment ⇄ fuel ore
	})
	c.g.reveal(2, 3, 20, 21)
	if v := c.run(t, "N", "2", "Avoid: mines"); v.Note != "Noted 2: Avoid: mines" {
		t.Fatalf("note %q", v.Note)
	}
	r := rows(t, tradingPairs(t, c))
	if len(r) != 2 || !strings.HasPrefix(r[0], "20 ⇄ 21\t") || !strings.HasPrefix(r[1], "3 ⇄ 2\t") ||
		!strings.Contains(r[1], "\t1\tavoided") {
		t.Fatalf("rows %q", r)
	}
	if p := section(t, c.ready(t), assist.SectionPairs); len(p) != 2 || !strings.HasPrefix(p[0], "20 ⇄ 21") ||
		!strings.HasPrefix(p[1], "3 ⇄ 2") {
		t.Fatalf("pairs %q", p)
	}
	wantCommands(t, c.g)
}
