package tw103d

import "testing"

// The navigation records, replayed on a session that asked for each:
// the sector and ship displays, deployed fighters, port reports and
// warps (and of a sector never visited: refused with the game's
// words), explored sectors, and avoiding a sector, listing the avoided
// ones, clearing them.
func TestReplayNav(t *testing.T) {
	for _, c := range []struct {
		start  int64
		action string
		args   string
		ok     bool
	}{
		{5, "look", `{}`, true},
		{6, "info", `{}`, true},
		{7, "deployed", `{}`, true},
		{8, "port_report", `{"sector":276}`, true},
		{12, "port_report", `{"sector":999}`, false},
		{16, "warps", `{"sector":276}`, true},
		{20, "warps", `{"sector":999}`, false},
		{24, "explored", `{}`, true},
		{29, "avoid", `{"sector":955}`, true},
		{34, "avoid", `{}`, true},
		{37, "avoid", `{"clear":true}`, true},
	} {
		d := replay(t, "103d_nav_actions.jsonl", c.start, c.action, c.args)
		if d.OK != c.ok {
			t.Errorf("%s %s: %+v", c.action, c.args, d)
		}
		if !c.ok && d.Reason != "refused" {
			t.Errorf("%s %s: reason %q", c.action, c.args, d.Reason)
		}
	}
}

// escape from the known universe's menu: only E or U will do, then
// Enter.
func TestReplayEscapeKnown(t *testing.T) {
	if d := replay(t, "103d_escape_known.jsonl", 7, "escape", `{}`); !d.OK {
		t.Errorf("escape: %+v", d)
	}
}

// No route around the avoided sectors (a new trader in Sol avoiding all
// six of its warps): the course plotter offers to clear the avoids,
// which move and plot decline, failing no_route.
func TestReplayNoRoute(t *testing.T) {
	d := replay(t, "103d_no_route.jsonl", 36, "move", `{"sector":500}`)
	if d.OK || d.Reason != "no_route" {
		t.Errorf("move: %+v", d)
	}
	d = replay(t, "103d_no_route.jsonl", 42, "plot", `{"to":500}`)
	if d.OK || d.Reason != "no_route" {
		t.Errorf("plot: %+v", d)
	}
}
