package goals

import (
	"context"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// evilWorld is a rival in a 60-hold ship with this experience,
// alignment and money, the StarDock known.
func evilWorld(exp, align int, credits int64) *world.World {
	w := world.New()
	w.Status = events.Status{Experience: &exp, Alignment: &align, Credits: &credits,
		Holds: events.Ptr(60), HoldsEmpty: events.Ptr(60), Turns: events.Ptr(200)}
	w.Dock = 500
	return w
}

// The evil path's stages come in the veterans' order, and only for an
// Evil persona: merchants, pirates and barons never take it.
func TestEvilStages(t *testing.T) {
	thief := agent.Presets["thief"]
	for _, name := range []string{"merchant", "careful", "reckless", "raider", "pirate", "baron"} {
		p := agent.Presets[name]
		p.Villainy = min(10, p.Villainy+1) // the most jitter gives
		if p.Evil() {
			t.Errorf("%s is evil", name)
		}
		w := evilWorld(2000, -300, 1000000)
		if WantPlanetBust(w, p) || WantJettison(evilWorld(2000, 0, 0), p) || CanSteal(w, p) {
			t.Errorf("%s takes the evil path", name)
		}
	}
	if !thief.Evil() {
		t.Fatal("the thief preset is not evil")
	}
	// Short of experience, with money: bust planets.
	if w := evilWorld(200, 50, 400000); !WantPlanetBust(w, thief) || WantJettison(w, thief) || CanSteal(w, thief) {
		t.Errorf("low experience, rich: want a planet bust only")
	}
	// Poor: no busts; it trades for experience.
	if w := evilWorld(200, 50, 50000); WantPlanetBust(w, thief) {
		t.Errorf("poor: busts planets")
	}
	// The experience but not the alignment: jettison.
	if w := evilWorld(1200, 20, 50000); !WantJettison(w, thief) || CanSteal(w, thief) {
		t.Errorf("experienced, good: want jettison only")
	}
	// Evil and experienced: steal.
	if w := evilWorld(1200, -150, 50000); !CanSteal(w, thief) || WantJettison(w, thief) {
		t.Errorf("experienced, evil: want to steal only")
	}
}

// A bolder thief wants less experience and steals more holds at a time.
func TestBoldThievesRiskMore(t *testing.T) {
	timid, bold := agent.Presets["thief"], agent.Presets["thief"]
	timid.Boldness, bold.Boldness = 3, 9
	if StealExp(bold) >= StealExp(timid) {
		t.Errorf("experience wanted: bold %d, timid %d", StealExp(bold), StealExp(timid))
	}
	w := evilWorld(1000, -200, 0)
	if stealHolds(w, bold) <= stealHolds(w, timid) {
		t.Errorf("holds stolen: bold %d, timid %d", stealHolds(w, bold), stealHolds(w, timid))
	}
	if maxBusts(bold) <= maxBusts(timid) {
		t.Errorf("busts taken: bold %d, timid %d", maxBusts(bold), maxBusts(timid))
	}
}

// stealGame is a thief at port 20 in a row of ports 20-21-22 that all
// buy equipment, and a game that lets every sale and steal work. It
// returns the sectors the thief stole at, in order, after steps steps.
func stealGame(t *testing.T, lastSteal bool, steps int, ports ...int) []int {
	w := evilWorld(1200, -150, 50000)
	w.LastSteal = lastSteal
	w.Here = 20
	w.Status.Sector = events.Ptr(20)
	for _, s := range ports {
		w.Ports[s] = &world.PortInfo{Sector: s, Trade: "SSB"}
	}
	w.Sectors[20] = &events.Sector{Warps: []int{21}}
	w.Sectors[21] = &events.Sector{Warps: []int{20, 22}}
	w.Sectors[22] = &events.Sector{Warps: []int{21}}
	var stoleAt []int
	_, r := newShopGame(t, w, func(action string, args map[string]any) ([]map[string]any, map[string]any) {
		switch action {
		case "move":
			return []map[string]any{status(map[string]any{"sector": args["sector"]})}, nil
		case "trade":
			return []map[string]any{status(map[string]any{"holds_empty": 60, "cargo": map[string]any{"equipment": 0}})}, nil
		case "steal":
			stoleAt = append(stoleAt, w.Here)
			n := int(args["count"].(float64))
			return []map[string]any{status(map[string]any{"holds_empty": 60 - n, "cargo": map[string]any{"equipment": n}})}, nil
		}
		return nil, nil
	})
	r.P = agent.Presets["thief"]
	g := &SellSteal{Turns: 100}
	for range steps {
		st, err := g.Step(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		if st == agent.Done {
			break
		}
	}
	return stoleAt
}

// With the last-steal backport the thief works two adjacent ports,
// never stealing twice running at one; without it, it stays at one.
func TestSellStealLastSteal(t *testing.T) {
	got := stealGame(t, true, 15, 20, 21)
	if len(got) < 4 {
		t.Fatalf("last-steal: stole at %v, want several steals", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i] == got[i-1] {
			t.Fatalf("last-steal: stole at %v: twice running at %d", got, got[i])
		}
	}
	got = stealGame(t, false, 15, 20, 21)
	if len(got) < 4 {
		t.Fatalf("stock: stole at %v, want several steals", got)
	}
	for _, s := range got {
		if s != 20 {
			t.Fatalf("stock: stole at %v, want port 20 only", got)
		}
	}
	// Last-steal with no two adjacent ports: it stops rather than steal
	// where the next steal is a sure bust.
	if got := stealGame(t, true, 15, 20, 22); len(got) != 0 {
		t.Errorf("last-steal, no pair: stole at %v", got)
	}
}
