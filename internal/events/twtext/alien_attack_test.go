package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A good alien attacked and destroyed (captured December 2026): the
// spoils ("For eliminating this do-gooder") don't name it, so the
// destroyed_ship notice names the ship attacked.
func TestAlienDestroyed(t *testing.T) {
	d := &Decoder{}
	var gone *events.Notice
	for _, tr := range turns(t, "103d_attack_alien.jsonl") {
		tr.Prompt.Kind = events.ClassifyPrompt(tr.Prompt.Line)
		for _, e := range d.Turn(tr) {
			if n, ok := e.(*events.Notice); ok && n.Kind == "destroyed_ship" {
				gone = n
			}
		}
	}
	if gone == nil || gone.Who != "Hutho Vuethosh" {
		t.Errorf("destroyed_ship = %+v", gone)
	}
}
