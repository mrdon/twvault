package brain

import (
	"bufio"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// dayWorld is a World after a captured day of a real rival (world's
// testdata: the Shipyards read, a ship bought), as memory would carry
// it into the next day's login.
func dayWorld(t *testing.T, date time.Time) *world.World {
	t.Helper()
	if dayLines == nil {
		f, err := os.Open("../world/testdata/day_shipyard.jsonl")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(nil, 4<<20)
		for sc.Scan() {
			dayLines = append(dayLines, slices.Clone(sc.Bytes()))
		}
	}
	w := world.New()
	for _, line := range dayLines {
		var h struct {
			Type string `json:"type"`
		}
		if err := json.Unmarshal(line, &h); err != nil {
			t.Fatal(err)
		}
		w.Apply(h.Type, line)
	}
	w.Date = date
	return w
}

var dayLines [][]byte

// rival is a rival of a preset as PlayDay makes one: jittered by seed
// and name, with the day's sources seeded by seed, name and date.
func rival(t *testing.T, preset, name string, seed uint64, w *world.World, log *[]string) *agent.Rival {
	t.Helper()
	h := fnv.New64a()
	fmt.Fprintf(h, "persona|%s", name)
	p := agent.Presets[preset].Jitter(rand.New(rand.NewPCG(seed, h.Sum64())))
	h = fnv.New64a()
	fmt.Fprintf(h, "%s|%s|plan", name, w.Date.Format(time.DateOnly))
	return &agent.Rival{Name: name, P: p, W: w, Rand: rand.New(rand.NewPCG(seed, 1)),
		Plan: rand.New(rand.NewPCG(seed, h.Sum64())),
		Logf: func(f string, a ...any) { *log = append(*log, fmt.Sprintf(f, a...)) }}
}

var day1 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

// The same seed, events and memory give the same ambition, focus and
// log, every time.
func TestStrategistDeterministic(t *testing.T) {
	run := func() (agent.Focus, string, []string) {
		var log []string
		w := dayWorld(t, day1)
		w.Others = map[string]*world.Sighting{"Bob": {Sector: 12, Date: "2026-12-01", Fighters: 0}}
		w.Grudges = map[string]*world.Grudge{"Bob": {Weight: 3, Date: "2026-11-30"}, "Al": {Weight: 1, Date: "2026-11-29"}}
		r := rival(t, "pirate", "Krell Ashfang", 7, w, &log)
		Reconsider(r)
		return ChooseFocus(r), w.Ambition, log
	}
	f1, a1, l1 := run()
	for range 5 {
		f2, a2, l2 := run()
		if f1 != f2 || a1 != a2 || strings.Join(l1, "\n") != strings.Join(l2, "\n") {
			t.Fatalf("runs differ:\n%s %s %v\n%s %s %v", f1, a1, l1, f2, a2, l2)
		}
	}
	t.Logf("%s, %s:\n%s", f1, a1, strings.Join(l1, "\n"))
	last := l1[len(l1)-1]
	if !strings.Contains(last, "focus "+string(f1)+": ") || !strings.Contains(last, "revenge") {
		t.Errorf("focus line doesn't give its reasons: %s", last)
	}
}

// focusDays counts the foci a preset's rivals choose over many days in
// the same World, and the share of days on a raid planner if one is
// plugged in.
func focusDays(t *testing.T, preset string, w func(time.Time) *world.World) map[agent.Focus]int {
	out := map[agent.Focus]int{}
	for i := range 5 {
		for d := range 20 {
			var log []string
			r := rival(t, preset, fmt.Sprintf("Rival %d", i), 11, w(day1.AddDate(0, 0, d)), &log)
			Reconsider(r)
			out[ChooseFocus(r)]++
		}
	}
	return out
}

// Merchants and pirates choose differently in the same spot: a merchant
// trades nearly every day, a pirate explores more (it trades to fund
// other things), and once armed, raids when it has prey.
func TestMerchantAndPirateDaysDiffer(t *testing.T) {
	fighters := 0
	world := func(d time.Time) *world.World {
		w := dayWorld(t, d)
		w.Others = map[string]*world.Sighting{"Bob": {Sector: 12, Date: d.Format(time.DateOnly)}}
		w.Status.Fighters = &fighters
		return w
	}
	m, p := focusDays(t, "merchant", world), focusDays(t, "pirate", world)
	t.Logf("unarmed: merchant %v; pirate %v", m, p)
	if m[agent.Trade] < 75 {
		t.Errorf("merchants traded %d days of 100, want most", m[agent.Trade])
	}
	if p[agent.Trade] > m[agent.Trade]*3/4 {
		t.Errorf("pirates traded %d days, merchants %d: want pirates clearly fewer", p[agent.Trade], m[agent.Trade])
	}
	if p[agent.Raid] != 0 || m[agent.Raid] != 0 {
		t.Errorf("raid chosen unarmed: %v %v", m, p)
	}

	fighters = 1000
	m, p = focusDays(t, "merchant", world), focusDays(t, "pirate", world)
	t.Logf("armed: merchant %v; pirate %v", m, p)
	if m[agent.Raid] != 0 {
		t.Errorf("merchants raided %d days", m[agent.Raid])
	}
	if p[agent.Raid] < 25 {
		t.Errorf("pirates raided %d days of 100 with prey about, want many", p[agent.Raid])
	}
}

// The day-one ambition is the persona's; it is reconsidered only every
// few days, changes only when another clearly wins, and a stubborn
// rival never changes.
func TestAmbition(t *testing.T) {
	var log []string
	w := dayWorld(t, day1)
	r := rival(t, "merchant", "Madame Oro", 7, w, &log)
	r.P.Ambition, r.P.Trait = agent.NoAmbition, agent.Opportunist
	Reconsider(r)
	if w.Ambition != "none" {
		t.Fatalf("day one: %q, want the persona's", w.Ambition)
	}
	w.Date = day1.AddDate(0, 0, 3)
	Reconsider(r)
	if w.AmbitionDate != "2026-12-01" {
		t.Errorf("reconsidered after 3 days")
	}
	// Day 5, still poor: money (Trade + Hoard) doesn't clearly beat
	// "just a trader" held with the commitment.
	w.Date = day1.AddDate(0, 0, 5)
	Reconsider(r)
	if w.Ambition != "none" {
		t.Errorf("poor merchant changed to %s", w.Ambition)
	}
	// Rich now: money scores higher, but "just a trader" holds harder.
	w.Bank = 1_000_000
	w.Date = day1.AddDate(0, 0, 10)
	Reconsider(r)
	if w.Ambition != "none" {
		t.Errorf("rich merchant left none for %s", w.Ambition)
	}
	// A merchant set on capitals (out of character) turns to money.
	w.Ambition = "capitals"
	w.Date = day1.AddDate(0, 0, 15)
	Reconsider(r)
	if w.Ambition != "money" {
		t.Errorf("rich merchant kept %s, want money", w.Ambition)
	}
	t.Log(strings.Join(log, "\n"))

	w.Ambition, w.AmbitionDate = "none", "2026-12-01"
	r.P.Trait = agent.Stubborn
	Reconsider(r)
	if w.Ambition != "none" {
		t.Errorf("stubborn rival changed to %s", w.Ambition)
	}
}

// An ambition tilts the scores of the foci it leans toward, and never
// more than the tilt.
func TestAmbitionTilts(t *testing.T) {
	w := dayWorld(t, day1)
	p := agent.Presets["pirate"]
	plain := FocusScores(p, w)
	w.Ambition = string(agent.Capitals)
	tilted := FocusScores(p, w)
	for i, o := range plain {
		lean := agent.Capitals.Leans(agent.Focus(o.Name))
		if want := o.Score * 125 / 100; lean && tilted[i].Score != want || !lean && tilted[i].Score != o.Score {
			t.Errorf("%s: %d -> %d (leans %v)", o.Name, o.Score, tilted[i].Score, lean)
		}
	}
}
