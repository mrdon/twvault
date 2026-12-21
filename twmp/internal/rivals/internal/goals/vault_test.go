package goals

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

func richWorld(credits int64, align int) *world.World {
	w := world.New()
	w.Status.Credits, w.Status.Alignment = &credits, &align
	return w
}

// Every persona vaults once rich; a careful one far sooner, a reckless
// one later, and an untaxed rival that fears no hunter later still.
func TestVaultAt(t *testing.T) {
	w := richWorld(0, 100)
	at := func(name string) int64 { return vaultAt(w, agent.Presets[name]) }
	k := int64(knobs.K.VaultAt)
	if at("merchant") != k {
		t.Errorf("merchant: %d, want the knob", at("merchant"))
	}
	if c, r := at("careful"), at("reckless"); c >= k/3 || r <= k {
		t.Errorf("careful %d, reckless %d", c, r)
	}
	pirate := at("pirate")
	*w.Status.Alignment = -50
	if at("pirate") != 2*pirate {
		t.Errorf("an untaxed, unhunted pirate: %d, want %d", at("pirate"), 2*pirate)
	}
	if at("thief") > k {
		t.Errorf("an evil thief is always hunted: %d", at("thief"))
	}
	for _, name := range []string{"merchant", "pirate", "thief", "reckless"} {
		p := agent.Presets[name]
		if Vaults(richWorld(100_000, 100), p) || !Vaults(richWorld(3*k, 100), p) {
			t.Errorf("%s: vaults poor or not rich", name)
		}
	}
	if !Vaults(richWorld(0, 0), agent.Presets["baron"]) {
		t.Error("a baron builds from the start")
	}
}

// A non-builder builds its citadel to level 2 and no further; a baron
// goes on.
func TestTopLevel(t *testing.T) {
	w := world.New()
	w.Estate.Planets = []*world.Planet{{Number: 3, Citadel: 2, Colonists: [3]int{1000, 500, 600}, Amount: [3]int{900, 900, 900}}}
	if WantCitadel(w, agent.Presets["merchant"]) != nil {
		t.Error("a merchant stops at level 2")
	}
	if WantCitadel(w, agent.Presets["baron"]) == nil {
		t.Error("a baron builds level 3")
	}
	if g := colonistGoal(w, agent.Presets["pirate"], world.Planet{}); g != 550 {
		t.Errorf("pirate colonist goal for level 1: %d", g)
	}
	if g := colonistGoal(w, agent.Presets["pirate"], world.Planet{Citadel: 2}); g != 1100 {
		t.Errorf("pirate colonist goal at level 2: %d", g)
	}
	if VaultTurns(agent.Presets["baron"]) != 0 || VaultTurns(agent.Presets["merchant"]) >= knobs.K.VaultTurns {
		t.Error("turn caps: none for a baron, under the knob for a Build-2 merchant")
	}
}

// A hunter keeps a float aboard for same-day arming; a merchant only
// working capital.
func TestKeepAboard(t *testing.T) {
	defer func(k knobs.Knobs) { knobs.K = k }(knobs.K)
	knobs.K.TreasuryCap = 0
	w := richWorld(2_000_000, 0)
	m, p := toStash(w, agent.Presets["merchant"]), toStash(w, agent.Presets["pirate"])
	if m-p != int64(knobs.K.HuntFloat) {
		t.Errorf("merchant stashes %d, pirate %d: want the pirate to keep HuntFloat more", m, p)
	}
}

// A hunter jettisons to stay below 0 alignment; a merchant, a thief
// (its own path) and a baron (it wants the commission) don't.
func TestOutlaw(t *testing.T) {
	w := richWorld(60_000, 5)
	turns := 200
	w.Status.Turns = &turns
	if !WantOutlaw(w, agent.Presets["pirate"]) || !WantOutlaw(w, agent.Presets["raider"]) {
		t.Error("a good hunter should go below 0")
	}
	for _, name := range []string{"merchant", "thief", "baron"} {
		if WantOutlaw(w, agent.Presets[name]) {
			t.Errorf("%s turned outlaw", name)
		}
	}
	*w.Status.Alignment = -20
	if WantOutlaw(w, agent.Presets["pirate"]) {
		t.Error("already below the line")
	}
}

// An outlaw too good for one jettison busts planets down to its line,
// or with the StarDock's bounties only down to the Underground's door
// (bounty.go); a merchant never does.
func TestOutlawBust(t *testing.T) {
	w := richWorld(1_000_000, 200)
	holds := 70
	w.Status.Holds = &holds
	if n := bustLoops(w, agent.Presets["pirate"]); n != 0 { // the jettison takes it below 200
		t.Errorf("pirate at 200: %d busts, want the jettison, then the Underground", n)
	}
	*w.Status.Alignment = 400
	if n := bustLoops(w, agent.Presets["pirate"]); n != 4 { // 400-199-70 = 131: 4 at 40
		t.Errorf("pirate at 400: %d busts", n)
	}
	defer func(k knobs.Knobs) { knobs.K = k }(knobs.K)
	knobs.K.Bounties = 0
	*w.Status.Alignment = 200
	if n := bustLoops(w, agent.Presets["pirate"]); n != 4 { // 200+10-70 = 140: 4 at 40
		t.Errorf("pirate at 200, no bounties: %d busts", n)
	}
	*w.Status.Alignment = 50
	if n := bustLoops(w, agent.Presets["pirate"]); n != 0 {
		t.Errorf("pirate at 50: %d busts, want the jettison alone", n)
	}
	if WantPlanetBust(w, agent.Presets["merchant"]) {
		t.Error("a merchant busted planets")
	}
}

// A planet gathers for the level after the one under construction, so
// the next build starts the day this one is done: colonists, and the
// products its own making won't cover by then.
func TestNextLevel(t *testing.T) {
	w := world.New()
	building := world.Planet{Number: 3, Citadel: 0, BuildDays: 3, Colonists: [3]int{160, 200, 440}, Daily: [3]int{40, 21, 25}}
	if g := colonistGoal(w, agent.Presets["merchant"], building); g != 1100 {
		t.Errorf("colonists while level 1 builds: %d, want level 2's", g)
	}
	w.Estate.Planets = []*world.Planet{&building}
	p, prod, n := Shortage(w, agent.Presets["merchant"])
	if p == nil || prod != "equipment" || n != 250-3*25 {
		t.Errorf("shortage while level 1 builds: %v %s %d, want equipment 175", p, prod, n)
	}
}

// The treasury from level 1 while no hunter is known; level 2 once one
// is, for any but the reckless.
func TestSafeLevel(t *testing.T) {
	w := richWorld(0, 100)
	pl := &world.Planet{Number: 3, Sector: 20}
	if safeLevel(w, agent.Presets["baron"], pl) != 1 || safeLevel(w, agent.Presets["merchant"], pl) != 1 {
		t.Error("no hunter known: level 1")
	}
	if safeLevel(w, agent.Presets["thief"], pl) != 2 {
		t.Error("an evil persona always counts itself hunted: level 2")
	}
	// A claim on its planet is a grudge: hunted.
	w.Offended("Varn Hauler", claimGrudge)
	if safeLevel(w, agent.Presets["merchant"], pl) != 2 {
		t.Error("a planet claimed: level 2")
	}
}

// A baron after planet bases makes its planets, each to level 2, before
// it deepens any; the next as soon as the last is building.
func TestBasesRace(t *testing.T) {
	baron := agent.Presets["baron"]
	w := world.New()
	w.Ambition = string(agent.PlanetBases)
	w.Wins.Bases, w.Wins.BaseLevel = 3, 3
	w.Estate.Planets = []*world.Planet{{Number: 3, Citadel: 0, BuildDays: 2}}
	if maxPlanets(w, baron) != 3 {
		t.Errorf("racing for 3 bases: want all 3 at once, got %d", maxPlanets(w, baron))
	}
	// Two building, its money in the first's treasury: the third all
	// the same.
	w.Estate.Planets = []*world.Planet{{Number: 3, Citadel: 1, BuildDays: 2, Treasury: 2_000_000}, {Number: 4, BuildDays: 3}}
	if !genesisFunds(w, baron) {
		t.Error("money in the treasury: no third planet")
	}
	// A planet at level 2 goes on to the win's level 3 at once.
	w.Estate.Planets = []*world.Planet{{Number: 3, Citadel: 2, Colonists: [3]int{1000, 500, 600}, Amount: [3]int{900, 900, 900}}}
	if WantCitadel(w, baron) == nil {
		t.Error("one planet at level 2: racing builds level 3")
	}
	// Colonists go first to a planet that can start a level, not to one
	// still building.
	w.Estate.Planets = []*world.Planet{{Number: 3, Citadel: 1, BuildDays: 3, Colonists: [3]int{200, 200, 200}}, {Number: 4}}
	if p := ShortColonists(w, baron); p == nil || p.Number != 4 {
		t.Errorf("colonists: want the idle planet 4, got %+v", p)
	}
	// Three planets building level 3: the race is run.
	w.Estate.Planets = []*world.Planet{{Number: 3, Citadel: 2, BuildDays: 3}, {Number: 4, Citadel: 2, BuildDays: 1}, {Number: 5, Citadel: 3}}
	if Racing(w, baron) {
		t.Error("racing with all three bases at level 3 or building it")
	}
	w.Ambition = string(agent.MostMoney)
	if Racing(w, baron) {
		t.Error("a baron after money races for bases")
	}
}

// A racing baron stacks its next planets beside its first, buys the
// torpedoes it can pay for in one trip, and keeps its gear money for
// them; never more than maxStack in a sector.
func TestBasesStack(t *testing.T) {
	baron := agent.Presets["baron"]
	w := richWorld(250_000, 50)
	w.Ambition = string(agent.PlanetBases)
	w.Wins.Bases, w.Wins.BaseLevel = 3, 3
	w.Estate.Planets = []*world.Planet{{Number: 3, Sector: 40}}
	if s := stackSite(w, baron); s != 40 {
		t.Errorf("stack site %d, want 40", s)
	}
	if n := torpedoes(w, baron); n != 2 {
		t.Errorf("torpedoes %d, want 2 for the two planets still to make", n)
	}
	if raceReserve(w, baron) != 2*int64(knobs.K.BaseTorpedoAt) {
		t.Errorf("reserve %d, want the two torpedoes still to buy", raceReserve(w, baron))
	}
	// The money still needed adds two planets' first-level products
	// (fuel ore 300, organics 200, equipment 250) to the first's, and
	// the torpedoes; short of it, the baron trades part of the day.
	first := int64(300*world.UnitCost("fuel_ore", 0) + 200*world.UnitCost("organics", 0) + 250*world.UnitCost("equipment", 0))
	if n := raceNeed(w, baron); n != raceReserve(w, baron)+3*first {
		t.Errorf("race need %d, want %d", n, raceReserve(w, baron)+3*first)
	}
	if RaceShort(w, baron) != (w.Wealth()+w.Treasuries() < raceNeed(w, baron)) {
		t.Error("race short disagrees with race need")
	}
	w.Estate.Planets = append(w.Estate.Planets, &world.Planet{Number: 4, Sector: 40}, &world.Planet{Number: 5, Sector: 40})
	if s := stackSite(w, baron); s != 0 {
		t.Errorf("stack site %d with three there and none to make", s)
	}
	if raceReserve(w, baron) != 0 {
		t.Error("a reserve with every planet made")
	}
	// Four to make: the fourth joins the three.
	w.Wins.Bases = 4
	if s := stackSite(w, baron); s != 40 {
		t.Errorf("stack site %d, want 40 for the fourth", s)
	}
	// Five there: the game's limit, so the next goes apart.
	w.Wins.Bases = 6
	w.Estate.Planets = append(w.Estate.Planets, &world.Planet{Number: 6, Sector: 40}, &world.Planet{Number: 7, Sector: 40})
	if s := stackSite(w, baron); s != 0 {
		t.Errorf("stack site %d with five there", s)
	}
}

// A base site beside another trader's fighters is not chosen.
func TestClaimedSite(t *testing.T) {
	w := world.New()
	w.Sectors = map[int]*events.Sector{
		20: {SectorView: events.SectorView{Sector: 20}, Warps: []int{21}},
		21: {SectorView: events.SectorView{Sector: 21, Fighters: &events.Deployed{Count: 50, Owner: "Varn Hauler"}}, Warps: []int{20}},
		30: {SectorView: events.SectorView{Sector: 30, Fighters: &events.Deployed{Count: 50, Owner: "yours"}}, Warps: []int{31}},
		31: {SectorView: events.SectorView{Sector: 31}, Warps: []int{30}},
	}
	if !claimed(w, 20) || claimed(w, 31) {
		t.Errorf("claimed: 20 %v (next to a warlord's), 31 %v (next to its own)", claimed(w, 20), claimed(w, 31))
	}
	// Two hops from its fighters is still in their reach; three is not.
	// Another trader's planet next door is.
	w.Sectors = map[int]*events.Sector{
		1: {SectorView: events.SectorView{Sector: 1, Fighters: &events.Deployed{Count: 50, Owner: "Varn Hauler"}}, Warps: []int{2}},
		2: {SectorView: events.SectorView{Sector: 2}, Warps: []int{1, 3}},
		3: {SectorView: events.SectorView{Sector: 3}, Warps: []int{2, 4}},
		4: {SectorView: events.SectorView{Sector: 4}, Warps: []int{3, 5}},
		5: {SectorView: events.SectorView{Sector: 5, Planets: []events.Planet{{Name: "Oro Prime"}}}, Warps: []int{4}},
	}
	w.Forget()
	if !claimed(w, 3) || !claimed(w, 4) || claimed(w, 2) && !claimed(w, 3) {
		t.Errorf("claimed: 3 %v (two hops from fighters), 4 %v (beside a planet)", claimed(w, 3), claimed(w, 4))
	}
	w.Sectors[5].Planets = nil
	if claimed(w, 4) {
		t.Error("claimed: 4, three hops from fighters, no planet near")
	}
	// A treasury someone emptied lately is a raider near.
	w.Date = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	pl := &world.Planet{Sector: 5, Robbed: "2026-12-03"}
	if !raiderNear(w, pl) {
		t.Error("raider near: a treasury robbed two days ago")
	}
}

// A raider claims a planet only where the claim holds: from level 2, or
// with level 2 finishing tomorrow; one it took and found claimed back
// below that it lets go.
func TestHoldable(t *testing.T) {
	for _, c := range []struct {
		pr   world.Prize
		want bool
	}{
		{world.Prize{Citadel: 0}, false},
		{world.Prize{Citadel: 0, BuildDays: 1}, false},
		{world.Prize{Citadel: 1}, false},
		{world.Prize{Citadel: 1, BuildDays: 3}, false},
		{world.Prize{Citadel: 1, BuildDays: 1}, true},
		{world.Prize{Citadel: 2}, true},
	} {
		if holdable(&c.pr) != c.want {
			t.Errorf("holdable %+v: %v", c.pr, !c.want)
		}
	}
}

// Below level 2 an evil trader in the rankings, or a trader seen at
// the planet, keeps the money off the treasury.
func TestRaiderSign(t *testing.T) {
	w := world.New()
	m := agent.Presets["merchant"]
	pl := &world.Planet{Number: 3, Sector: 349, Citadel: 1}
	w.Estate.Planets = []*world.Planet{pl}
	if safeLevel(w, m, pl) != 1 {
		t.Fatal("quiet: level 1")
	}
	good, evil := 300, -40
	w.Ranks = map[string]events.Ranked{"Mia Merchant": {Name: "Mia Merchant", Alignment: &good}}
	if safeLevel(w, m, pl) != 1 {
		t.Error("a good trader in the rankings")
	}
	w.Ranks["Tess Quillon"] = events.Ranked{Name: "Tess Quillon", Alignment: &evil}
	if safeLevel(w, m, pl) != 2 {
		t.Error("an evil one")
	}
	w.Ranks = nil
	w.Date = time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	w.Others = map[string]*world.Sighting{"Tess Quillon": {Sector: 349, Date: "2026-12-03"}}
	if safeLevel(w, m, pl) != 2 {
		t.Error("seen at the planet yesterday")
	}
	w.Date = w.Date.AddDate(0, 0, 10)
	if safeLevel(w, m, pl) != 1 {
		t.Error("long ago")
	}
}

// In a scored game a level done after the last day scores nothing: in
// 7 days a baron builds level 1 and no further (level 2 is 8 days in),
// and none at all in its last 3.
func TestCitadelInTime(t *testing.T) {
	baron := agent.Presets["baron"]
	began := time.Date(1992, 12, 17, 0, 0, 0, 0, time.UTC)
	w := world.New()
	w.Ambition = string(agent.PlanetBases)
	w.Wins = world.Wins{Days: 7, Began: began, Score: true}
	w.Date = began // day 1: 6 days left
	if _, level := baseTarget(w); level != 1 {
		t.Errorf("7-day game, day 1: base level %d, want 1", level)
	}
	ready := world.Planet{Number: 3, Colonists: [3]int{400, 400, 400}, Amount: [3]int{900, 900, 900}}
	at1 := ready
	at1.Citadel = 1
	w.Estate.Planets = []*world.Planet{&at1}
	if WantCitadel(w, baron) != nil {
		t.Error("7-day game: started level 2, done after the end")
	}
	w.Estate.Planets = []*world.Planet{&ready}
	if WantCitadel(w, baron) == nil {
		t.Error("7-day game, day 1: no level 1")
	}
	w.Date = began.AddDate(0, 0, 4) // day 5: 2 days left
	if WantCitadel(w, baron) != nil || Racing(w, baron) {
		t.Error("day 5 of 7: a level 1 that can't finish, or still racing")
	}
	// A game without a real end builds on as before.
	w.Wins.Score = false
	if WantCitadel(w, baron) == nil {
		t.Error("no end: no level 1")
	}
	if _, level := baseTarget(w); level != knobs.K.VaultLevel {
		t.Errorf("no end: base level %d, want the knob", level)
	}
}
