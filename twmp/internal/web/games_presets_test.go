package web

import (
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/mods"
	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// Every house preset fills the form with what it accepts: valid
// settings, rivals, add-ons that go together, and winnable rules.
func TestHousePresetsValid(t *testing.T) {
	for _, p := range presets.HouseList() {
		if err := p.Settings.Validate(); err != nil {
			t.Errorf("%s: %v", p.Key, err)
		}
		if len(p.RivalKinds) > universes.MaxRivals {
			t.Errorf("%s: %d rivals", p.Key, len(p.RivalKinds))
		}
		for _, k := range p.RivalKinds {
			if !slices.Contains(universes.RivalPresets(), k) {
				t.Errorf("%s: unknown rival persona %q", p.Key, k)
			}
		}
		for _, k := range p.Mods {
			if _, ok := mods.Registry.Lookup(k); !ok {
				t.Errorf("%s: unknown add-on %q", p.Key, k)
			}
		}
		if err := mods.Registry.Check(p.Mods); err != nil {
			t.Errorf("%s: add-ons: %v", p.Key, err)
		}
		r := presetVictory(p, turnsPerDay(p.Settings))
		if err := r.Check(); err != nil {
			t.Errorf("%s: wins: %v", p.Key, err)
		}
		if p.Wins != nil && len(r.Targets) != len(p.Wins.On) {
			t.Errorf("%s: %d wins on, want %v", p.Key, len(r.Targets), p.Wins.On)
		}
	}
}

// The form starts on the default preset; picking another brings its
// add-ons, rivals and length.
func TestNewGameFormPresets(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	_, _, body := owner.get("/games/new")
	if !strings.Contains(body, `href="/games/new?preset=`+presets.Default+`" aria-current="true"`) {
		t.Error("the form doesn't start on the default preset")
	}
	if n := strings.Count(body, `name="rival_name"`); n < 5 {
		t.Errorf("default form has %d rival rows, want 5", n)
	}
	_, _, body = owner.get("/games/new?preset=sprint&mod=twbank")
	if !strings.Contains(body, `<option value="7" selected>`) {
		t.Error("Score Sprint doesn't start at 7 days")
	}
	if strings.Contains(body, `value="twbank" checked`) {
		t.Error("an add-on from the last preset survived a house preset's own")
	}
	_, _, body = owner.get("/games/new?preset=ww2&mod=twbank")
	if !strings.Contains(body, `value="twbank" checked`) {
		t.Error("an add-on chosen before an edit was lost")
	}
}
