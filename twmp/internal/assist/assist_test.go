package assist_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

func TestExploreThenPairTrade(t *testing.T) {
	store := &memStore{}
	c := play(t, store)
	if it, ok := textui.Pick(c.ready(t), "1"); !ok || it.ID != "explore" {
		t.Fatalf("with nothing known, 1 should explore:\n%s", textui.Menu(c.ready(t)))
	}
	done := c.run(t, "1", "3", "Yes")
	if done.Note != "Explored 3 sectors." || done.Sector != 4 {
		t.Fatalf("explore ended %q in %d", done.Note, done.Sector)
	}

	// Back in 4, the pair 2-3 is known but not here: listed, not offered.
	menu := textui.Menu(done)
	if !strings.Contains(menu, "A  3 ⇄ 2  (Equipment / Fuel Ore · 1 hop)") {
		t.Fatalf("pair not listed:\n%s", menu)
	}
	if strings.Contains(menu, "Pair ⇄") {
		t.Fatalf("pair offered away from its ports:\n%s", menu)
	}
	traded := c.run(t, "A", "2")
	if traded.Note != "Done. 2 of 2 rounds, +2,000 cr." {
		t.Fatalf("pair trade ended %q", traded.Note)
	}
	// From 4 the nearer port is 3: it starts there, and a round is a
	// sale at 2.
	want := []string{
		`move {"sector":2}`, `move {"sector":3}`, `move {"sector":4}`,
		`move {"sector":3}`,
		`trade {"buy":{"equipment":"max"},"haggle":"exact"}`, `move {"sector":2}`,
		`trade {"buy":{"fuel_ore":"max"},"haggle":"exact","sell":{"equipment":"all"}}`, `move {"sector":3}`,
		`trade {"buy":{"equipment":"max"},"haggle":"exact","sell":{"fuel_ore":"all"}}`, `move {"sector":2}`,
		`trade {"haggle":"exact","sell":{"equipment":"all"}}`, // the last sale buys nothing
	}
	if got := c.g.commands(); !slices.Equal(got, want) {
		t.Fatalf("commands:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// At port 2 now: the pair is offered from here.
	here := textui.Menu(traded)
	// Again would repeat the pair offered from here: not shown twice.
	if !strings.Contains(here, "1  Pair ⇄ 3") || strings.Contains(here, "Again") {
		t.Fatalf("not offered from here:\n%s", here)
	}
	c.hangUp(t)
	if !strings.Contains(store.saved(), `"trade":"SBB"`) {
		t.Fatalf("notebook not saved with the ports: %s", store.saved())
	}
}

// The game's status at login fills the sidebar's ship: the helper types
// nothing at the first prompt (it once typed I there), so the player's
// screen shows only what they asked for.
func TestNothingTypedAtTheFirstPrompt(t *testing.T) {
	c := play(t, &memStore{})
	v := c.ready(t)
	if got := c.g.commands(); len(got) != 0 {
		t.Fatalf("sent at the first prompt: %q", got)
	}
	s := v.Ship
	if s == nil || s.ShipType != "Merchant Cruiser" || s.Credits == nil || s.Fighters == nil || s.Holds == nil {
		t.Fatalf("ship = %+v", s)
	}
}

// C2: nothing runs away from the command prompt.
func TestNotReadyAwayFromTheCommandPrompt(t *testing.T) {
	c := play(t, &memStore{})
	g := c.g
	g.mu.Lock()
	g.seq++
	seq := g.seq
	g.mu.Unlock()
	g.emit(map[string]any{"type": events.TypeTurn, "seq": seq, "prompt": map[string]any{"kind": events.PromptPortHaggle}})
	g.emit(map[string]any{"type": events.TypeTurnEnd, "seq": seq})
	c.v.until(t, "not ready", func(v assist.View) bool { return !v.Ready })
	c.in <- assist.Input{Run: "explore", Answers: []string{"", "Yes"}}
	time.Sleep(50 * time.Millisecond)
	if n := len(g.commands()); n != 0 {
		t.Fatalf("ran %d actions at a haggle prompt", n)
	}
}

// F7: Stop during a move lets its done arrive, sends nothing more and
// leaves the helper ready at the command prompt.
func TestStopEndsAfterTheStepUnderWay(t *testing.T) {
	c := play(t, &memStore{})
	gate := c.gate()
	c.in <- assist.Input{Run: "explore", Answers: []string{"50", "Yes"}}
	c.v.until(t, "running", func(v assist.View) bool { return v.Running != nil })
	c.in <- assist.Input{Stop: true}
	stopping := c.v.until(t, "stopping", func(v assist.View) bool { return v.Running != nil && v.Running.Stopping })
	if s := textui.Status(stopping); !strings.HasSuffix(s, "Stopping after this step.") {
		t.Fatalf("status %q", s)
	}
	close(gate)
	end := c.v.until(t, "stopped", func(v assist.View) bool { return v.Ready && v.Note != "" })
	if end.Note != "Stopped after 1 sector." {
		t.Fatalf("note %q", end.Note)
	}
	if got := c.g.commands(); len(got) != 1 {
		t.Fatalf("sent after stopping: %q", got)
	}
}

// C1: keys are unique in a View, case ignored, with 8 pairs and 3
// planets listed beside the fixed keys.
func TestKeysAreUnique(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) {
		for a := 10; a < 26; a += 2 {
			g.warps[a], g.warps[a+1] = []int{a + 1}, []int{a}
			g.trade[a], g.trade[a+1] = "SBB", "BSS"
		}
	})
	var shown []int
	for s := 10; s < 26; s++ {
		shown = append(shown, s)
	}
	c.g.reveal(shown...)
	var planets []map[string]any
	for i, s := range []int{30, 31, 32} {
		planets = append(planets, map[string]any{"type": events.TypePlanet, "number": i + 2, "sector": s,
			"name": "Colony", "owner": "Ann", "products": []any{}})
	}
	c.g.wait(planets, nil)
	// One planet's Colonize takes the last letter; keyless Move colonists follows.
	v := c.v.until(t, "8 pairs and 1 planet (the letters left)", func(v assist.View) bool {
		return len(section(t, v, assist.SectionPairs)) == 8 && len(section(t, v, assist.SectionPlanets)) == 2
	})
	keys := map[string]string{}
	for _, s := range v.Sections {
		for _, it := range s.Items {
			k := strings.ToUpper(it.Key)
			if k == "" {
				continue // keyless: picked by click only
			}
			if keys[k] != "" {
				t.Fatalf("key %q for %q and %q:\n%s", k, keys[k], it.Label, textui.Menu(v))
			}
			keys[k] = it.Label
		}
	}
	if keys["G"] != "Go to" || keys["H"] != "Haggle: EP's Perfect Haggle" {
		t.Fatalf("a list took a fixed key:\n%s", textui.Menu(v))
	}
	// Keyless items are allowed: Trading pairs has none.
	if it, ok := textui.PickID(v, "tradepairs"); !ok || it.Key != "" {
		t.Fatalf("Trading pairs %+v, %v:\n%s", it, ok, textui.Menu(v))
	}
}

// The View's sections carry their IDs in order, and the ship's own
// state as the status showed it.
func TestViewShape(t *testing.T) {
	c := play(t, &memStore{})
	v := c.ready(t)
	var ids []string
	for _, s := range v.Sections {
		ids = append(ids, s.ID)
	}
	if want := []string{"here", "commands", "reports", "settings"}; !slices.Equal(ids, want) {
		t.Fatalf("sections %q, want %q", ids, want)
	}
	if got := textui.Ship(v); got != "sector 1, turns 100, credits 10000, holds 20, cargo 0/0/0, colonists 0, fighters 30, Merchant Cruiser" {
		t.Fatalf("ship %q", got)
	}
	b, _ := json.Marshal(v)
	for _, want := range []string{`"settings":{"keep":0,"haggle":"best","stop_at":30}`, `"ship":{"sector":1,"turns":100,`,
		`"asks":[{"prompt":"No scanner. Go blind?","default":"No","choices":["Yes","No"],"more":"Warp into unseen sectors with no density scan first.","ends":["No"]},{"prompt":"Sectors","default":"5"},{"prompt":"Keep turns","default":"0","more":"Stop before the turns left drop below this."}]`,
		`"choices":["best","quick"]`, `"id":"here"`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("view JSON lacks %s:\n%s", want, b)
		}
	}
}

// F1: what one call saw is there on the next, before any event; the
// settings too.
func TestNotebookCarriesOver(t *testing.T) {
	store := &memStore{}
	c := play(t, store)
	c.run(t, "X", "3", "Yes", "4")
	c.run(t, "H", "quick")
	c.hangUp(t)

	next := open(t, store)
	v := next.v.until(t, "the first view", func(assist.View) bool { return true })
	if p := section(t, v, assist.SectionPairs); len(p) != 1 || p[0] != "3 ⇄ 2" {
		t.Fatalf("the next call forgot the pair: %q", p)
	}
	if v.Settings != (assist.Settings{Keep: 4, Haggle: "quick", StopAt: 30}) {
		t.Fatalf("settings %+v", v.Settings)
	}
}

// F1: a notebook it can't read gives a helper that starts afresh.
func TestCorruptNotebook(t *testing.T) {
	c := play(t, &memStore{b: []byte(`{"sectors":`)})
	if v := c.run(t, "X", "2", "Yes"); v.Note != "Explored 2 sectors." {
		t.Fatalf("note %q", v.Note)
	}
}

// F1: a call cut off mid-errand still saves.
func TestSavedWhenCutOff(t *testing.T) {
	store := &memStore{}
	c := play(t, store)
	gate := c.gate()
	c.in <- assist.Input{Run: "explore", Answers: []string{"50", "Yes"}}
	c.v.until(t, "running", func(v assist.View) bool { return v.Running != nil })
	c.cancel()
	<-c.ended
	close(gate)
	if !strings.Contains(store.saved(), `"sectors"`) {
		t.Fatalf("not saved: %s", store.saved())
	}
}

// Scripts holding every key they may take, beside 8 pairs: the lists
// run out of keys and stop, rather than the helper (and the server it
// ran in) crashing, as it did on 2026-12-09.
func TestKeysRunOut(t *testing.T) {
	var src []string
	for i := range 6 {
		src = append(src, fmt.Sprintf("meta = {\"name\": \"Script %d\"}\n\ndef main(answers):\n    return \"done\"\n", i))
	}
	c := playWith(t, assist.Options{Scripts: scripts(src...)}, func(g *fakeGame) {
		for a := 10; a < 26; a += 2 {
			g.warps[a], g.warps[a+1] = []int{a + 1}, []int{a}
			g.trade[a], g.trade[a+1] = "SBB", "BSS"
		}
	})
	var shown []int
	for s := 10; s < 26; s++ {
		shown = append(shown, s)
	}
	c.g.reveal(shown...)
	v := c.v.until(t, "pairs listed", func(v assist.View) bool { return len(section(t, v, assist.SectionPairs)) > 0 })
	keys := map[string]bool{}
	for _, s := range v.Sections {
		for _, it := range s.Items {
			if k := strings.ToUpper(it.Key); k == "" {
				continue // keyless: picked by click only
			} else if keys[k] {
				t.Fatalf("key %q for %q:\n%s", k, it.Label, textui.Menu(v))
			} else {
				keys[k] = true
			}
		}
	}
	if n := len(section(t, v, assist.SectionScripts)); n != 6 {
		t.Errorf("%d scripts listed, want 6:\n%s", n, textui.Menu(v))
	}
}
