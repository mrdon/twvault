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
