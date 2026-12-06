package goals

import (
	"math/rand/v2"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// realmWorld is a warlord in sector 20 with a pair at 30<->31 and this
// map (both ways): 7 (FedSpace) - 20 - 21 - 22 - 30 - 31, 20 - 23 (a
// lane), 21 - 24 (a class 0 port), 22 - 25 (someone's fighters), 31 -
// 32 - 33.
func realmWorld() *world.World {
	w := world.New()
	w.Date = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	w.Ambition = string(agent.AreaOfControl)
	links := [][2]int{{7, 20}, {20, 21}, {21, 22}, {22, 30}, {30, 31}, {20, 23}, {21, 24}, {22, 25}, {31, 32}, {32, 33}}
	warps := map[int][]int{}
	for _, l := range links {
		warps[l[0]] = append(warps[l[0]], l[1])
		warps[l[1]] = append(warps[l[1]], l[0])
	}
	for _, s := range []int{7, 20, 21, 22, 23, 24, 25, 30, 31, 32, 33} {
		w.Sectors[s] = &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: warps[s]}
	}
	w.Sectors[7].Cluster = "The Federation"
	w.Sectors[24].Port = &events.PortSummary{Name: "Rylos", Class: 0}
	w.Sectors[25].Fighters = &events.Deployed{Count: 400, Owner: "Krell"}
	w.Lanes = map[int]bool{23: true}
	w.Here = 20
	w.LastPair = &world.Pair{Buy: 30, Sell: 31, Product: "equipment"}
	fighters, turns := 800, 200
	w.Status.Fighters, w.Status.Turns = &fighters, &turns
	w.Status.ShipLimits = &events.ShipLimits{Holds: 60, Fighters: 750, Shields: 750}
	return w
}

var warlord = agent.Presets["warlord"]

// Claims go to sectors on the way from the ship to its pair first, then
// around the pair; never FedSpace, a lane, a class 0 port's sector or
// one someone else guards. (Defend 3: on so small a map everything past
// 20 is a bubble, which a defender would take first.)
func TestNextClaim(t *testing.T) {
	w := realmWorld()
	warlord := warlord
	warlord.Defend = 3
	var order []int
	for range 8 {
		s, _ := nextClaim(w, warlord, nil)
		if s == 0 {
			break
		}
		order = append(order, s)
		w.Claim(s, holdFighters(warlord))
	}
	want := []int{20, 21, 22, 30, 31, 32, 33}
	if len(order) != len(want) {
		t.Fatalf("claimed %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("claimed %v, want %v", order, want)
		}
	}
	// A sector that lost fighters is claimed again, nearest first.
	w.Claim(31, 10)
	if s, _ := nextClaim(w, warlord, nil); s != 31 {
		t.Errorf("refill: next claim %d, want 31", s)
	}
	if s, _ := nextClaim(w, warlord, map[int]bool{31: true}); s != 0 {
		t.Errorf("skipping 31: next claim %d, want none", s)
	}
}

// A warlord sets out once it has a trip's worth to spare, and not with
// the turns down to its reserve or no ambition for area.
func TestWantClaim(t *testing.T) {
	r := &agent.Rival{W: realmWorld(), P: warlord, Rand: rand.New(rand.NewPCG(1, 1))}
	if !WantClaim(r) {
		t.Fatal("800 fighters aboard, 200 turns: want to claim")
	}
	few := claimTrip(warlord) - 1
	r.W.Status.Fighters = &few
	if WantClaim(r) {
		t.Error("less than a trip's worth in a ship with room: no trip")
	}
	r.W = realmWorld()
	r.W.Ambition = string(agent.MostMoney)
	if WantClaim(r) {
		t.Error("ambition money: no realm")
	}
	r.W = realmWorld()
	low := claimReserve(r.W)
	r.W.Status.Turns = &low
	if WantClaim(r) {
		t.Error("turns at the reserve: no trip")
	}
}

// The warlord preset holds sectors in toll mode with 50-65 fighters
// each, never hunts, and reaches for area of control, whatever its
// jitter; a bold rival's realm stops ships; a hunter builds none.
func TestWarlordPersona(t *testing.T) {
	for seed := range uint64(200) {
		p := warlord.Jitter(rand.New(rand.NewPCG(seed, 3)))
		if p.Hunts() || claimMode(p) != "toll" || p.Ambition != agent.AreaOfControl {
			t.Fatalf("seed %d: %+v hunts %v mode %s", seed, p, p.Hunts(), claimMode(p))
		}
		if h := holdFighters(p); h < 50 || h > 65 {
			t.Fatalf("seed %d: %d fighters a sector", seed, h)
		}
	}
	if m := claimMode(agent.Presets["reckless"]); m != "defensive" {
		t.Errorf("reckless rival's realm: %s, want defensive", m)
	}
	w := realmWorld()
	if !Warlord(w, warlord) || Warlord(w, agent.Presets["pirate"]) {
		t.Error("area of control: a warlord builds a realm, a pirate doesn't")
	}
}

// A warlord leaves a Freighter (300 fighters, less than a trip's
// worth) for a ship that carries thousands; a merchant doesn't.
func TestWarlordShip(t *testing.T) {
	cat := append(menacing, events.ShipSpec{Number: 8, Class: "Merchant Freighter", Cost: 36200, MinHolds: 30, MaxHolds: 60, MovesPerDay: 375, MaxFighters: 300})
	world := func() *world.World {
		w := shipWorld("Murene Merchant Freighter", 300000)
		for _, s := range cat {
			w.Ships[s.Number] = s
		}
		w.Ambition = string(agent.AreaOfControl)
		return w
	}
	if s, ok := NextShip(world(), warlord); !ok || s.MaxFighters < claimTrip(warlord) {
		t.Errorf("warlord: next ship %q %v", s.Class, ok)
	}
	w := world()
	w.Ambition = string(agent.MostMoney)
	if s, ok := NextShip(w, merchant); ok {
		t.Errorf("merchant: next ship %q, want to keep the Freighter", s.Class)
	}
}

// Shopping buys the realm a trip's worth at least, within the share of
// spare credits and the ship's room.
func TestRealmShopping(t *testing.T) {
	w := realmWorld()
	none, holds := 0, 60
	w.Status.Fighters, w.Status.Holds = &none, &holds
	w.Status.Shields = &holds
	w.Prices = map[string]int{"fighters": 166}
	w.NoShipyards = true // its ship is its best
	price := func(string) int64 { return 200 }
	if got := realmShopping(w, warlord, map[string]int{}, 50000, price)["fighters"]; got != 0 {
		t.Errorf("50,000 spare buys %d fighters, want none (less than a trip)", got)
	}
	if got := realmShopping(w, warlord, map[string]int{}, 400000, price)["fighters"]; got != 750 {
		t.Errorf("400,000 spare buys %d fighters, want the ship's 750", got)
	}
	got := realmShopping(w, warlord, map[string]int{}, 200000, price)["fighters"]
	if want := 200000 * claimShare(warlord) / 100 / 200; got != want {
		t.Errorf("200,000 spare buys %d fighters, want %d", got, want)
	}
}
