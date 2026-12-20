package goals

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// A rival goes at least knobs.K.ParkHops to park, a hop more for each
// knobs.K.ParkHopCredits aboard, up to knobs.K.ParkHopsMax: a raider's
// Caution/2 alone was a single hop off its pair.
func TestParkHops(t *testing.T) {
	raider := agent.Presets["raider"]
	if got := parkHops(richWorld(0, 0), raider); got != knobs.K.ParkHops {
		t.Errorf("a raider with nothing aboard: %d hops, want %d", got, knobs.K.ParkHops)
	}
	if got := parkHops(richWorld(350_000, 0), raider); got != knobs.K.ParkHops+3 {
		t.Errorf("350,000 aboard: %d hops, want %d", got, knobs.K.ParkHops+3)
	}
	if got := parkHops(richWorld(5_000_000, 0), raider); got != knobs.K.ParkHopsMax {
		t.Errorf("5M aboard: %d hops, want the most, %d", got, knobs.K.ParkHopsMax)
	}
}

// Any fighters go out on guard, however few: a probe dies on one. With
// photons half stay aboard, and half of a few is none.
func TestFewGuards(t *testing.T) {
	r := &agent.Rival{W: threatened(true), P: agent.Presets["merchant"]}
	f := 12
	r.W.Status.Fighters = &f
	if got := guardsToLeave(r); got != 12 {
		t.Errorf("12 fighters under a threat of 1,500: %d out, want all 12", got)
	}
	f = 0
	if got := guardsToLeave(r); got != 0 {
		t.Errorf("no fighters: %d out", got)
	}
}

// At a hostile table with no deed seen, a careful rival still wants
// knobs.K.TableFighters to leave on guard; a reckless one none.
func TestTableFighters(t *testing.T) {
	w := threatened(false)
	w.Standings = map[string]*world.Standing{}
	for _, n := range []string{"A", "B", "C"} {
		w.Standings[n] = &world.Standing{Experience: 100, Alignment: 50, Date: "2026-12-10", PrevDate: "2026-12-09"}
	}
	if got := DefenceFighters(w, agent.Presets["merchant"], 5000); got != knobs.K.TableFighters {
		t.Errorf("merchant at a table of 4: %d, want %d", got, knobs.K.TableFighters)
	}
	if got := DefenceFighters(w, cautious(0), 5000); got != 0 {
		t.Errorf("reckless at a table of 4: %d, want 0", got)
	}
}

// Recalling its guards in the morning, the rival leaves
// knobs.K.Pickets behind as a decoy; not in a space lane, nor when
// they were all the guards it had.
func TestDecoyLeft(t *testing.T) {
	run := func(guards int, edit func(*world.World)) []string {
		t.Helper()
		w := lineWorld()
		w.Here, w.ParkedAt, w.ParkedWith = 23, 23, guards
		f := 0
		w.Status.Fighters = &f
		if edit != nil {
			edit(w)
		}
		g, r := newShopGame(t, w, func(string, map[string]any) ([]map[string]any, map[string]any) { return nil, nil })
		if _, err := (&Unpark{}).Step(t.Context(), r); err != nil {
			t.Fatal(err)
		}
		return g.sent
	}
	want := fmt.Sprintf(`"count":%d`, knobs.K.Pickets)
	if sent := run(40, nil); len(sent) == 0 || !strings.Contains(sent[0], want) {
		t.Errorf("40 guards: sent %v, want a recall leaving %d", sent, knobs.K.Pickets)
	}
	for name, edit := range map[string]func(*world.World){"a space lane": func(w *world.World) { w.Lanes = map[int]bool{23: true} }} {
		if sent := run(40, edit); len(sent) == 0 || !strings.Contains(sent[0], `"count":0`) {
			t.Errorf("%s: sent %v, want all recalled", name, sent)
		}
	}
	if sent := run(knobs.K.Pickets, nil); len(sent) == 0 || !strings.Contains(sent[0], `"count":0`) {
		t.Errorf("guards no more than a decoy: sent %v, want all recalled", sent)
	}
}
