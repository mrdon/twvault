package assist_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

const (
	// fuelRun's main prompt is the command prompt; it can start landed
	// too, and gets back to the command prompt first.
	fuelRun = `
meta = {"name": "Fuel run", "runs_from": ["planet"]}
def main(a):
    was = prompt()
    r = to_command()
    return "%s %s %s" % (was, r.ok, prompt())
`
	stayPut = `
meta = {"name": "Stay put"}
def main(a):
    return "here"
`
	landHome = `
meta = {"name": "Land at Home"}
def main(a):
    goto(4)
    land()
    return "landed"
`
)

// landVia runs a script that lands, and returns the View on the planet.
func landVia(t *testing.T, c *call, id string) assist.View {
	t.Helper()
	n := c.quiet()
	c.in <- assist.Input{Run: id, Answers: []string{"0"}}
	return c.v.after(t, n, "landed", func(v assist.View) bool { return v.Note != "" && v.Running == nil })
}

// pickMore picks a script from More scripts…, as the item's Pick does:
// the View that opens it comes back.
func pickMore(t *testing.T, c *call, id string) assist.View {
	t.Helper()
	n := c.quiet()
	c.in <- assist.Input{Run: "morescripts", Answers: []string{id}}
	return c.v.after(t, n, "opened", func(v assist.View) bool { return v.Open == id })
}

// A script with runs_from is listed only at its main prompt. At another
// it names, More scripts… picks it, the next View opens its item, and
// it runs; where it isn't allowed it is refused.
func TestRunsFromElsewhere(t *testing.T) {
	c := playWith(t, assist.Options{Scripts: scripts(fuelRun, stayPut, landHome)})
	v := c.ready(t)
	if _, ok := scriptItem(v, "Fuel run"); !ok {
		t.Fatalf("not listed at its main prompt:\n%s", textui.Menu(v))
	}
	if _, ok := scriptItem(v, "More scripts…"); ok {
		t.Fatal("More scripts… at the command prompt, with nothing elsewhere")
	}
	v = landVia(t, c, "script:3")
	if v.Note != "landed" || !v.Ready {
		t.Fatalf("note %q ready %v", v.Note, v.Ready)
	}
	if s := section(t, v, assist.SectionScripts); slices.Contains(s, "Fuel run") || slices.Contains(s, "Stay put") {
		t.Fatalf("listed away from the main prompt: %q", s)
	}
	more, ok := scriptItem(v, "More scripts…")
	if !ok || len(more.Asks) != 1 || !slices.Equal(more.Asks[0].Choices, []string{"script:1"}) ||
		!slices.Equal(more.Asks[0].Labels, []string{"Fuel run"}) {
		t.Fatalf("more %+v", more)
	}
	if v := c.runID(t, "script:2"); v.NoteKind != assist.NoteFailed || !strings.Contains(v.Note, "from the command prompt") {
		t.Fatalf("stay put on the planet: %q", v.Note)
	}
	n := c.quiet()
	c.in <- assist.Input{Run: more.ID, Answers: []string{"Fuel run"}}
	v = c.v.after(t, n, "opened", func(v assist.View) bool { return v.Open != "" })
	if v.Open != "script:1" {
		t.Fatalf("open %q", v.Open)
	}
	if _, ok := scriptItem(v, "Fuel run"); !ok {
		t.Fatalf("picked, not listed:\n%s", textui.Menu(v))
	}
	c.g.forget()
	if v := c.runID(t, "script:1", "0"); v.Note != "planet True command" || v.Open != "" {
		t.Fatalf("note %q open %q", v.Note, v.Open)
	}
	if got := c.g.commands(); !slices.Equal(got, []string{"escape {}"}) {
		t.Fatalf("sent %q", got)
	}
	// Back at the command prompt: listed again, sending nothing to get there.
	c.g.forget()
	if v := c.runID(t, "script:1", "0"); v.Note != "command True command" || len(c.g.commands()) != 0 {
		t.Fatalf("note %q, sent %q", v.Note, c.g.commands())
	}
}

// Started at a prompt its actions don't start from, a script that
// doesn't adapt gets not ok, reason wrong_prompt, at once: nothing hangs.
func TestWrongPromptFailsClearly(t *testing.T) {
	src := `
meta = {"name": "Careless", "runs_from": "any"}
def main(a):
    m = move(3)
    t = trade(buy = "fuel_ore")
    g = goto(3)
    return "%s %s / %s %s / %s %s" % (m.ok, m.reason, t.ok, t.reason, g.kind, g.reason)
`
	c := playWith(t, assist.Options{Scripts: scripts(src, landHome)})
	landVia(t, c, "script:2")
	pickMore(t, c, "script:1")
	c.g.forget()
	v := c.runID(t, "script:1", "0")
	if v.Note != "False wrong_prompt / False wrong_prompt / failed wrong_prompt" {
		t.Fatalf("note %q", v.Note)
	}
	if got := c.g.commands(); !slices.Equal(got, []string{`trade {"buy":{"fuel_ore":"max"},"haggle":"exact","sell":{}}`}) {
		t.Fatalf("sent %q", got) // the move and goto aren't sent; the trade comes back refused
	}
}

// Move colonists started landed on the source takes the first load
// there; started on the target it lifts off first.
func TestMoveColonistsFromPlanet(t *testing.T) {
	lander := `
meta = {"name": "Land", "asks": [{"id": "n", "prompt": "Planet", "default": 1}]}
def main(a):
    land(planet = a["n"])
    return "landed"
`
	c := playWith(t, assist.Options{Scripts: scripts(lander)}, twoPlanets(100))
	knowTwo(t, c)
	if v := c.runID(t, "script:1", "1", "0"); v.Note != "landed" {
		t.Fatalf("note %q", v.Note)
	}
	v := c.ready(t)
	more, ok := scriptItem(v, "More scripts…")
	if !ok || !slices.Contains(more.Asks[0].Choices, "movecol") {
		t.Fatalf("on Home:\n%s", textui.Menu(v))
	}
	pickMore(t, c, "movecol")
	if _, ok := item(c.ready(t), assist.SectionScripts, "movecol"); !ok {
		t.Fatalf("not listed once picked:\n%s", textui.Menu(c.ready(t)))
	}
	c.g.forget()
	v = c.runID(t, "movecol", "4:1", "4:5", "", "0")
	if v.Note != "Moved 35 colonists from Home to Barn in 2 trips; Home is empty." {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	want := []string{`planet {"take":{"colonists":{"organics":"max"}}}`, `liftoff {}`, `land {"planet":5}`}
	if got := c.g.commands(); len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Fatalf("sent %q", got)
	}

	// Landed on Home, now the target, moving from Barn: lift off, then
	// as from space.
	if v := c.runID(t, "script:1", "1", "0"); v.Note != "landed" {
		t.Fatalf("note %q", v.Note)
	}
	pickMore(t, c, "movecol")
	c.g.forget()
	v = c.runID(t, "movecol", "4:5", "4:1", "1", "0")
	if v.NoteKind != assist.NoteDone {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	if got := c.g.commands(); len(got) < 2 || got[0] != "escape {}" || got[1] != `land {"planet":5}` {
		t.Fatalf("sent %q", got)
	}
}

func TestParseRunsFrom(t *testing.T) {
	sc, err := assist.ParseScript("meta = {\"name\": \"x\", \"runs_from\": \"any\"}\ndef main(a): pass\n")
	if err != nil || !slices.Equal(sc.RunsFrom, assist.RunsFroms) {
		t.Fatalf("%+v %v", sc, err)
	}
	sc, err = assist.ParseScript("meta = {\"name\": \"x\", \"runs_from\": [\"planet\", \"citadel\", \"planet\"]}\ndef main(a): pass\n")
	if err != nil || !slices.Equal(sc.RunsFrom, []string{"planet", "citadel"}) {
		t.Fatalf("%+v %v", sc, err)
	}
	for _, rf := range []string{`"space"`, `["planet", 3]`, `3`} {
		if _, err := assist.ParseScript("meta = {\"name\": \"x\", \"runs_from\": " + rf + "}\ndef main(a): pass\n"); err == nil ||
			!strings.Contains(err.Error(), "runs_from") {
			t.Errorf("%s: %v", rf, err)
		}
	}
	p := assist.Lint("meta = {\"name\": \"x\", \"runs_from\": [\"planet\"]}\ndef main(a):\n    move(3)\n")
	if !slices.ContainsFunc(p, func(s string) bool { return strings.Contains(s, "to_command") }) {
		t.Fatalf("lint %q", p)
	}
	if p := assist.Lint(fuelRun); len(p) != 0 {
		t.Fatalf("lint %q", p)
	}
}
