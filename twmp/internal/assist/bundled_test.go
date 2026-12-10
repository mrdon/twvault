package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Every menu errand has its bundled script, and each can be read.
func TestBundledScripts(t *testing.T) {
	var names []string
	for _, sc := range assist.Bundled() {
		if !sc.Builtin || !strings.HasPrefix(sc.ID, "builtin:") {
			t.Errorf("%s: %+v", sc.Name, sc)
		}
		names = append(names, sc.ID)
		// The menu hands some their answers without asks declared.
		problems := slices.DeleteFunc(assist.Lint(sc.Source), func(p string) bool { return strings.Contains(p, "meta's asks have no id") })
		if len(problems) > 0 {
			t.Errorf("%s: %q", sc.ID, problems)
		}
	}
	for _, want := range []string{"pair", "explore", "goto", "smart_move", "colonize", "trade", "trade_to", "probe", "bust", "ssm", "attack"} {
		if !slices.Contains(names, "builtin:"+want) || assist.BundledScript(want) == nil {
			t.Errorf("no bundled %s in %q", want, names)
		}
	}
	c := play(t, &memStore{})
	v := c.runID(t, "scriptsrc", "Smart move (built in)")
	if v.Report == nil || !slices.Contains(v.Report.Rows, `            look = scan("density")`) {
		t.Fatalf("report %+v", v.Report)
	}
}

// Smart move runs as its script, under the item's name, and Esc ends
// it after the step under way.
func TestSmartMoveIsAScript(t *testing.T) {
	gate := make(chan struct{})
	c := play(t, &memStore{}, withScanner("density"), outside, func(g *fakeGame) { g.gate = gate })
	c.in <- assist.Input{Run: "smartmove", Answers: []string{"14", "0"}}
	v := c.v.until(t, "running", func(v assist.View) bool { return v.Running != nil })
	if v.Running.Label != "Smart move to 14" {
		t.Fatalf("label %q", v.Running.Label)
	}
	c.in <- assist.Input{Stop: true}
	c.v.until(t, "stopping", func(v assist.View) bool { return v.Running != nil && v.Running.Stopping })
	close(gate)
	end := c.v.until(t, "stopped", func(v assist.View) bool { return v.Ready && v.Note != "" })
	if end.Note != "Stopped Smart move." || end.NoteKind != assist.NoteStopped {
		t.Fatalf("note %q (%s)", end.Note, end.NoteKind)
	}
	if got := c.g.commands(); len(got) != 1 {
		t.Fatalf("sent after stopping: %q", got)
	}
}

// A script's library call builds the errand as the menu does, and
// leaves the menu's remembered answers alone.
func TestLibraryCallLikeTheMenu(t *testing.T) {
	src := "meta = {\"name\": \"P\"}\ndef main(a):\n    return send_probes(2, to = 14)\n"
	c := playWith(t, assist.Options{Scripts: scripts(src)}, outside, func(g *fakeGame) { g.probes = 3 })
	if v := c.runID(t, "script:1", "0"); !strings.HasSuffix(v.Note, "1 probe sent, 3 sectors seen.") {
		t.Fatalf("note %q", v.Note)
	}
	if a := askOf(t, c.ready(t), "E", "Probes"); a.Default != "1" {
		t.Fatalf("the script's count was remembered: %q", a.Default)
	}
}
