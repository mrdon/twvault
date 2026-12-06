package agent

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// A merchant counts tolls at its persona's weight until others' toll
// fighters hold knobs.K.TollRealm percent of what it has seen, then at
// knobs.K.TollRealmPct times that.
func TestTollWeightInARealm(t *testing.T) {
	w := world.New()
	for s := 1; s <= 10; s++ {
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}}
	}
	r := &Rival{W: w, P: Presets["merchant"]}
	base := r.P.TollWeight()
	w.Guards = map[int]world.Guard{1: {Owner: "Zed", Count: 50, Mode: "toll"}, 2: {Owner: "Zed", Count: 50, Mode: "toll"},
		3: {Owner: "Zed", Count: 50, Mode: "defensive"}}
	if got := r.TollWeight(); got != base {
		t.Errorf("20%% tolled: weight %d, want %d", got, base)
	}
	w.Guards[3] = world.Guard{Owner: "Zed", Count: 50, Mode: "toll"}
	if got, want := r.TollWeight(), base*knobs.K.TollRealmPct/100; got != want {
		t.Errorf("30%% tolled: weight %d, want %d", got, want)
	}
}
