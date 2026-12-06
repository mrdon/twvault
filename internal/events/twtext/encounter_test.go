package twtext

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A Ferrengi hailing the ship is an encounter of kind ship, naming it.
func TestHailEncounter(t *testing.T) {
	got := lastEncounter(t, "103d_ferrengi_flee.jsonl")
	if got.Kind != "ship" || got.Who != "Nichniw Xaeptuoz" || got.Ship != "Opuat Lathimom" ||
		*got.Sector != 648 || *got.Fighters != 300 || *got.Own != 30 {
		t.Errorf("encounter = %+v", got)
	}
	// This one warped in after the sector was shown: named by its hail.
	got = lastEncounter(t, "103d_ferrengi_surrender.jsonl")
	if got.Kind != "ship" || got.Who != "Puffiv Deamshiav" || got.Ship != "Athuim Jerichev" || *got.Fighters != 360 {
		t.Errorf("encounter = %+v", got)
	}
}

func lastEncounter(t *testing.T, name string) *events.Encounter {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := &Decoder{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	var got *events.Encounter
	for sc.Scan() {
		var tr events.Turn
		if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		tr.Prompt.Kind = events.ClassifyPrompt(tr.Prompt.Line)
		for _, e := range d.Turn(&tr) {
			if e, ok := e.(*events.Encounter); ok {
				got = e
			}
		}
	}
	if got == nil {
		t.Fatalf("%s: no encounter", name)
	}
	return got
}

// A at a Ferrengi's hail: the fighters question names the hailing ship,
// and the attack is a combat against it, with the bounty paid.
func TestHailAttack(t *testing.T) {
	for _, c := range []struct {
		name string
		lost int
	}{{"103d_ferrengi_attack.jsonl", 360}, {"103d_ferrengi_attack_some.jsonl", 200}} {
		d := &Decoder{}
		var conf *events.Confirm
		var fight *events.Combat
		var bounty *events.Notice
		for _, tr := range turns(t, c.name) {
			tr.Prompt.Kind = events.ClassifyPrompt(tr.Prompt.Line)
			for _, e := range d.Turn(tr) {
				switch e := e.(type) {
				case *events.Confirm:
					conf = e
				case *events.Combat:
					fight = e
				case *events.Notice:
					if e.Kind == "bounty_received" {
						bounty = e
					}
				}
			}
		}
		if conf == nil || conf.Action != "attack_ship" || conf.Who == "" || conf.Ship == "" {
			t.Errorf("%s: confirm = %+v", c.name, conf)
		}
		if fight == nil || fight.Lost != c.lost || fight.Who != conf.Who {
			t.Errorf("%s: combat = %+v", c.name, fight)
		}
		if bounty == nil || bounty.Count == nil || *bounty.Count < 10000 {
			t.Errorf("%s: bounty = %+v", c.name, bounty)
		}
	}
}
