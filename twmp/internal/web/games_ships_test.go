package web

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// addShipStats adds the ship table as the browser posts it: every number,
// and the fitments only when on.
func addShipStats(f url.Values, all [ships.Classes]ships.ClassStats) {
	for c := range all {
		f.Set(priceField(c), strconv.Itoa(all[c].Price()))
		for _, fd := range ships.StatFields {
			switch {
			case fd.IsCost():
			case fd.Bool && *fd.Flag(&all[c]):
				f.Set(statField(c, fd), "1")
			case fd.Tenths:
				f.Set(statField(c, fd), tenths(*fd.Int(&all[c])))
			case !fd.Bool:
				f.Set(statField(c, fd), strconv.Itoa(*fd.Int(&all[c])))
			}
		}
	}
}

// A preset's ship stats fill the table; posting the table back gives the
// game those stats, with the creator's own changes on top.
func TestCreateGameWithPresetShipStats(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	p, _ := presets.Lookup("ww2")
	_, _, body := owner.get("/games/new?preset=ww2")
	for _, want := range []string{
		// The P-51's 40,000 fighters, cut to 1.03d's most; the Texan's 30 holds.
		`name="ship_5_max_fighters" value="32767"`, `name="ship_1_init_holds" value="30"`,
		`name="ship_1_offense_odds" value="1.0"`, `name="ship_5_transwarp" value="1" checked`,
		"P-51 Mustang maximum fighters: 40,000 became 32,767",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("preset form lacks %q", want)
		}
	}
	if strings.Contains(body, "Its ship stats") {
		t.Error("the preset still says its ship stats are left behind")
	}

	stats := *p.ShipStats
	stats[2].MaxHolds, stats[2].OffenseOdds = 99, 25 // changed after picking the preset
	f := formFor("Stats "+uniqueHandle(), p.Settings)
	addShipStats(f, stats)
	f.Set("ship_2_offense_odds", "2.5")
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	id := strings.TrimPrefix(loc, "/games/")
	u, err := universes.Get(context.Background(), st.svc.Pool, id, "")
	if err != nil {
		t.Fatal(err)
	}
	if u.Ships.Stats == nil || *u.Ships.Stats != stats {
		t.Fatalf("stats = %+v", u.Ships.Stats)
	}
	st.waitReady(t, id)
	_, _, body = owner.get(loc)
	for _, want := range []string{"Ship stats", "maximum holds 99 (stock 25)", "offensive odds 2.5 (stock 2.0)"} {
		if !strings.Contains(body, want) {
			t.Errorf("game page lacks %q", want)
		}
	}
}

// Stock stats store nothing; out-of-range ones come back on the form.
func TestShipStatsForm(t *testing.T) {
	st := newSite(t)
	owner := st.browser(t)
	st.signInByEmail(t, owner, uniqueEmail(), uniqueHandle())

	f := newGameForm("Stock " + uniqueHandle())
	addShipStats(f, ships.StockClasses())
	code, loc, _ := owner.post("/games", f)
	if code != http.StatusSeeOther {
		t.Fatalf("create: %d", code)
	}
	u, err := universes.Get(context.Background(), st.svc.Pool, strings.TrimPrefix(loc, "/games/"), "")
	if err != nil || u.Ships.Stats != nil {
		t.Fatalf("stock table stored %+v (%v)", u.Ships.Stats, err)
	}

	for field, bad := range map[string]string{"ship_4_max_fighters": "40000", "ship_1_init_holds": "80",
		"ship_3_price": "lots", "ship_9_price": "131069", "ship_0_offense_odds": "0"} {
		g := newGameForm("Bad " + uniqueHandle())
		addShipStats(g, ships.StockClasses())
		g.Set(field, bad)
		code, _, body := owner.post("/games", g)
		if code != 400 || !strings.Contains(body, "<details class=\"advanced mt\" open>") {
			t.Errorf("%s=%s: %d", field, bad, code)
		}
	}
	_, _, body := owner.post("/games", func() url.Values {
		g := newGameForm("Bad " + uniqueHandle())
		addShipStats(g, ships.StockClasses())
		g.Set("ship_4_max_fighters", "40000")
		return g
	}())
	if !strings.Contains(body, "BattleShip: maximum fighters must be 0 to 32767.") {
		t.Error("no message for the bad stat")
	}
	if !strings.Contains(body, `name="ship_4_max_fighters" value="40000"`) {
		t.Error("the bad stat wasn't kept on the form")
	}
}
