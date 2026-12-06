package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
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
	if r := rows(t, v); !slices.Equal(r, []string{"Path to 4: 1 > 2 > 3 > 4 (3 hops)"}) {
		t.Fatalf("rows %q", r)
	}
	wantCommands(t, c.g, `plot {"to":4}`)
	if *v.Ship.Turns != 100 {
		t.Fatalf("turns %d", *v.Ship.Turns)
	}
	// The course taught the warps: no plot the second time.
	c.g.forget()
	if r := rows(t, c.run(t, "P", "3")); r[0] != "Path to 3: 1 > 2 > 3 (2 hops)" {
		t.Fatalf("rows %q", r)
	}
	wantCommands(t, c.g)

	// A report shows until the next input.
	c.in <- assist.Input{Stop: true}
	c.v.until(t, "report cleared", func(v assist.View) bool { return v.Report == nil })

	if v := c.run(t, "P", "999"); v.Note != "No route to 999 known, and the computer found none." {
		t.Fatalf("note %q", v.Note)
	}
}

// F11: dead ends, tunnels and one-way warps among the sectors seen.
func TestDeadEnds(t *testing.T) {
	c := play(t, &memStore{})
	c.g.reveal(2, 3, 4)
	r := rows(t, c.run(t, "D"))
	if !slices.Equal(r, []string{"Dead end\t1\t\t0\t100%", "Dead end\t4\t\t3\t100%"}) {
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
	if !slices.ContainsFunc(r, func(s string) bool { return strings.HasPrefix(s, "Tunnel\t2\t2 sectors to dead end 4\t") }) {
		t.Fatalf("no tunnel: %q", r)
	}
	for _, row := range r {
		if s := strings.Split(row, "\t")[1]; s == "6" || s == "7" {
			t.Fatalf("an unseen sector listed: %q", row)
		}
	}
	wantCommands(t, c.g)
}

func TestNoDeadEnds(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.warps[1] = []int{2, 3} })
	if v := c.run(t, "D"); v.Note != "No dead ends among the sectors you've seen." {
		t.Fatalf("note %q", v.Note)
	}
}

// F12: the ports seen, with what they trade and the last report, by
// hops; kept for the next call.
func TestPortsReport(t *testing.T) {
	store := &memStore{}
	c := play(t, store)
	if v := c.run(t, "R"); v.Note != "No ports seen yet." {
		t.Fatalf("note %q", v.Note)
	}
	c.g.reveal(2, 3)
	// A port report as 1.03d's decoder writes it (103d_trades.want).
	c.g.wait([]map[string]any{{"type": events.TypePort, "sector": 3, "name": "Port", "products": []map[string]any{
		{"product": "fuel_ore", "status": "buying", "amount": 2710, "percent": 100, "on_board": 0},
		{"product": "organics", "status": "selling", "amount": 2610, "percent": 90, "on_board": 0},
		{"product": "equipment", "status": "selling", "amount": 1860, "percent": 80, "on_board": 0}}}}, nil)
	v := c.run(t, "R")
	if !slices.Equal(v.Report.Columns, []string{"Sector", "Port", "Class", "Trades", "Fuel Ore", "Organics", "Equipment", "Seen", "Hops"}) {
		t.Fatalf("columns %q", v.Report.Columns)
	}
	r := rows(t, v)
	if len(r) != 2 || r[0] != "2\tPort\t1\tSBB\tS\tB\tB\t\t1" ||
		!strings.HasPrefix(r[1], "3\tPort\t1\tBSS\tB 2710 100%\tS 2610 90%\tS 1860 80%\t") || !strings.HasSuffix(r[1], "\t2") {
		t.Fatalf("rows %q", r)
	}
	wantCommands(t, c.g)
	c.hangUp(t)

	if r := rows(t, play(t, store).run(t, "R")); len(r) != 2 {
		t.Fatalf("forgotten: %q", r)
	}
}
