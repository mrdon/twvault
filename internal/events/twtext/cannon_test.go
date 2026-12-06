package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A ship carrying a photon missile moves next door (M) into a sector
// whose planet's quasar cannon fires at it (registered 1.03d, December
// 2026 scenario): the blast is in the sector moved to, and it set off
// the missile.
func TestQuasarBlastOnMove(t *testing.T) {
	d := &Decoder{}
	var got []*events.Notice
	for _, tr := range turns(t, "103d_cannon_photon.jsonl") {
		for _, e := range d.Turn(tr) {
			if n, ok := e.(*events.Notice); ok && n.Kind == "quasar_blast" {
				got = append(got, n)
			}
		}
	}
	if len(got) != 1 || got[0].Sector == nil || *got[0].Sector != 300 || got[0].Count == nil || *got[0].Count != 900 {
		t.Fatalf("blasts: %+v", got)
	}
}
