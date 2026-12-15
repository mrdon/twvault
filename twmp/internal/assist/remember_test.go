package assist_test

import (
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

func askOf(t *testing.T, v assist.View, key, prompt string) assist.Ask {
	t.Helper()
	it, ok := textui.Pick(v, key)
	if !ok {
		t.Fatalf("no item %s:\n%s", key, textui.Menu(v))
	}
	for _, a := range it.Asks {
		if a.Prompt == prompt {
			return a
		}
	}
	t.Fatalf("%s asks no %q: %+v", key, prompt, it.Asks)
	return assist.Ask{}
}

// A count's last answer is its next default, in this call and the
// next (the notebook keeps it); a sector to go to is never remembered.
func TestLastAnswerIsTheDefault(t *testing.T) {
	store := &memStore{}
	c := play(t, store)
	if a := askOf(t, c.ready(t), "X", "Sectors"); a.Default != "5" {
		t.Fatalf("first default %q", a.Default)
	}
	c.run(t, "X", "Yes", "2", "0")
	c.run(t, "G", "1", "0")
	v := c.ready(t)
	if a := askOf(t, v, "X", "Sectors"); a.Default != "2" {
		t.Fatalf("after 2: default %q", a.Default)
	}
	if a := askOf(t, v, "G", "Sector"); a.Default != "" {
		t.Fatalf("go to remembered %q", a.Default)
	}
	// Blank takes the remembered default.
	if v := c.run(t, "X", "Yes", "", "0"); v.Note == "" {
		t.Fatal("no note")
	}
	c.hangUp(t)

	c = play(t, store)
	if a := askOf(t, c.ready(t), "X", "Sectors"); a.Default != "2" {
		t.Fatalf("next call: default %q", a.Default)
	}
}

// A saved script's asks remember, unless they are sectors or say not.
func TestScriptAsksRemember(t *testing.T) {
	src := `
meta = {"name": "Count", "asks": [
    {"id": "n", "prompt": "How many", "default": 1},
    {"id": "to", "prompt": "To", "kind": "sector"},
    {"id": "mode", "prompt": "Mode", "default": "a", "remember": False},
]}
def main(a):
    return "n=%d to=%d mode=%s" % (a["n"], a["to"], a["mode"])
`
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	if v := c.runID(t, "script:1", "4", "3", "b", "0"); v.Note != "n=4 to=3 mode=b" {
		t.Fatalf("note %q", v.Note)
	}
	it, _ := scriptItem(c.ready(t), "Count")
	if it.Asks[0].Default != "4" || it.Asks[1].Default != "" || it.Asks[2].Default != "a" {
		t.Fatalf("defaults %+v", it.Asks)
	}
}

// A sector ask that says "remember": True (a home or source sector,
// not a destination) remembers too, in the next call as well: the
// notebook keeps it. One that doesn't say so still starts blank.
func TestScriptSectorAskRemembersWhenAsked(t *testing.T) {
	src := `
meta = {"name": "Run", "asks": [
    {"id": "from", "prompt": "From", "kind": "sector", "remember": True},
    {"id": "to", "prompt": "To", "kind": "sector"},
    {"id": "mode", "prompt": "Mode", "default": "a", "choices": ["a", "b"]},
]}
def main(a):
    return "from=%d to=%d mode=%s" % (a["from"], a["to"], a["mode"])
`
	store := &memStore{}
	c := playStore(t, store, assist.Options{Scripts: scripts(src)})
	if v := c.runID(t, "script:1", "3", "2", "b", "0"); v.Note != "from=3 to=2 mode=b" {
		t.Fatalf("note %q", v.Note)
	}
	it, _ := scriptItem(c.ready(t), "Run")
	if it.Asks[0].Default != "3" || it.Asks[1].Default != "" || it.Asks[2].Default != "b" {
		t.Fatalf("defaults %+v", it.Asks)
	}
	c.hangUp(t)

	c = playStore(t, store, assist.Options{Scripts: scripts(src)})
	it, _ = scriptItem(c.ready(t), "Run")
	if it.Asks[0].Default != "3" || it.Asks[1].Default != "" || it.Asks[2].Default != "b" {
		t.Fatalf("next call: defaults %+v", it.Asks)
	}
	// Blank answers take the remembered defaults.
	if v := c.runID(t, "script:1", "", "4", "", "0"); v.Note != "from=3 to=4 mode=b" {
		t.Fatalf("note %q", v.Note)
	}
	c.hangUp(t)

	// The script changed its choices: a remembered answer no longer
	// among them gives way to the script's own default.
	edited := `
meta = {"name": "Run", "asks": [
    {"id": "from", "prompt": "From", "kind": "sector", "remember": True},
    {"id": "to", "prompt": "To", "kind": "sector"},
    {"id": "mode", "prompt": "Mode", "default": "c", "choices": ["c", "d"]},
]}
def main(a):
    return "from=%d to=%d mode=%s" % (a["from"], a["to"], a["mode"])
`
	c = playStore(t, store, assist.Options{Scripts: scripts(edited)})
	if it, _ = scriptItem(c.ready(t), "Run"); it.Asks[2].Default != "c" {
		t.Fatalf("stale choice default %q", it.Asks[2].Default)
	}
}
