package web

import (
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// The edits line lists what differs from where the game started: a
// Classic game shows nothing but its creator's changes, and the modes
// and turns stay on the rules line.
func TestGameEdits(t *testing.T) {
	u := &universes.Universe{Settings: classicSettings()}
	if got := gameEdits(u, 0); got != "" {
		t.Errorf("stock Classic game: %q, want nothing", got)
	}
	u.Settings["turns_per_day"] = 1000
	u.Settings["initial_credits"] = 5000
	u.Settings["photon_duration"] = 20
	u.Settings["fedspace_ship_limit"] = 151
	u.Settings["port_regen"] = 10
	u.Ships.PricePercent = 50
	u.Fixes = []string{fixes.PortTrade}
	u.DayEnds = universes.DayAllDone
	want := "5,000 starting credits · No FedSpace limit · Photon waves 20s · Ports regrow 10% a day · Ship prices 50% · Port trades shown · Day ends when all are done · 2 rivals"
	if got := gameEdits(u, 2); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
