package helpers

import (
	"testing"

	"github.com/mrdon/twvault/internal/game"
)

// Every helper on offer is one twvault ships, and works with the game
// universes run.
func TestOfferedHelpersExist(t *testing.T) {
	v, err := game.Lookup(Version)
	if err != nil {
		t.Fatal(err)
	}
	if len(List()) == 0 {
		t.Fatal("no helpers on offer")
	}
	seen := map[string]bool{}
	for _, h := range List() {
		if h.Key == "" || seen[h.Key] {
			t.Errorf("helper key %q is empty or used twice", h.Key)
		}
		seen[h.Key] = true
		g, err := h.Game()
		if err != nil {
			t.Fatalf("%s: %v", h.Key, err)
		}
		if !g.WorksWith(v) {
			t.Errorf("%s (%s) doesn't work with %s", h.Key, g.ID, Version)
		}
		if got, ok := Lookup(h.Key); !ok || got.Name != g.Name {
			t.Errorf("Lookup(%s) = %v, %v", h.Key, got, ok)
		}
	}
}

// Trade Wars Helper is offered as its latest release only.
func TestTradeWarsHelperIsLatest(t *testing.T) {
	h, ok := Lookup("twhelp")
	if !ok {
		t.Fatal("no twhelp")
	}
	if h.Release != "twhelp88" {
		t.Errorf("twhelp is %s, want the latest, twhelp88", h.Release)
	}
	if _, ok := Lookup("twhelp88"); ok {
		t.Error("a release ID is not a key")
	}
	if _, ok := Lookup(""); ok {
		t.Error(`"" is no helper`)
	}
}

// A helper's data file is named after the game, as a DOS name.
func TestDataFile(t *testing.T) {
	for name, want := range map[string]string{
		"Turns test":        "TURNSTES",
		"Kelvin":            "KELVIN",
		"The Crimson Void!": "THECRIMS",
		"Ærø 9":             "R9",
		"!!!":               "KELVIN",
		"Con":               "KELVIN",
		"com1":              "KELVIN",
	} {
		got := DataFile(name)
		if got != want || !game.ValidDataFile(got) {
			t.Errorf("DataFile(%q) = %q, want %q", name, got, want)
		}
	}
}
