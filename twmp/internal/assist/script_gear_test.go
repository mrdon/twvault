package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Planet busting by script: genesis, land on it by name, destroy it,
// while gear() (looked at again after each) says there are torpedoes
// and detonators; then restock with buy.
func TestScriptBustsPlanets(t *testing.T) {
	src := `meta = {"name": "Bust"}

def main(a):
    n = 0
    for i in range(10):
        g = gear()
        if g.genesis_torpedoes == 0 or g.atomic_detonators == 0:
            break
        name = "Bust %d" % n
        if not genesis(name).ok:
            stop("genesis failed", "failed")
        land(name=name)
        if not destroy_planet().ok:
            stop("detonate failed", "failed")
        n += 1
    b = buy({"genesis_torpedoes": "max", "atomic_detonators": "max"})
    return "busted %d, bought %d, now %d" % (n, len(b.bought), gear().genesis_torpedoes)
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) { g.gear, g.torps, g.dets = true, 2, 3 })
	v := c.runID(t, "script:1", "0")
	if v.Note != "busted 2, bought 2, now 5" {
		t.Fatalf("note %q", v.Note)
	}
	if got := strings.Count(strings.Join(c.g.commands(), "\n"), "info"); got != 5 {
		t.Fatalf("%d info looks, want one after each genesis, destroy and buy:\n%q", got, c.g.commands())
	}
}

// The menu's Planet bust busts until the gear runs out, then restocks
// at the StarDock and comes back, while credits last.
func TestPlanetBustItem(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.here, g.gear, g.torps, g.dets, g.dock = 3, true, 2, 3, 2 })
	c.g.reveal(2)
	v := c.ready(t)
	it, ok := item(v, assist.SectionCommands, "bust")
	if !ok || it.Key != "B" || it.Detail != "2 torpedoes · 3 detonators" {
		t.Fatalf("item %+v", it)
	}
	if v := c.runID(t, "bust", "0", "no", "0", "0"); v.Note != "Busted 2 planets; out of Genesis torpedoes or Atomic Detonators." {
		t.Fatalf("no restock: %q", v.Note)
	}
	// Out of torpedoes: it restocks first. 10,000 credits: two restocks
	// of 4,000 (5 of each), then too few.
	v = c.runID(t, "bust", "0", "yes", "2000", "0")
	if v.Note != "Busted 10 planets. Restock: keeping 2000 credits." || c.g.here != 3 {
		t.Fatalf("restock: %q, in %d\n%s", v.Note, c.g.here, strings.Join(c.g.commands(), "\n"))
	}
}

// A script stops when the ship is hurt unless its meta's stop_on
// leaves damage out: then it fights on, and the sector isn't marked.
func TestScriptStopOnDamage(t *testing.T) {
	for _, c := range []struct {
		stopOn, want string
		hazard       bool
	}{
		{"", "Stopped: hit 6 mines in 2.", true},
		{`, "stop_on": {"damage": False}`, "back in 1", false},
	} {
		src := `meta = {"name": "Run"` + c.stopOn + `}

def main(a):
    move(2)
    move(1)
    return "back in %d" % here()
`
		call := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) {
			g.arrive = map[int][]map[string]any{2: {{"type": events.TypeNotice, "kind": "mine_hit", "count": 6, "sector": 2}}}
		})
		v := call.runID(t, "script:1", "0")
		if !strings.HasPrefix(v.Note, c.want) {
			t.Fatalf("stop_on %q: note %q", c.stopOn, v.Note)
		}
		r := call.runID(t, "hazards")
		if got := r.Report != nil && strings.Contains(strings.Join(r.Report.Rows, "\n"), "2"); got != c.hazard {
			t.Fatalf("stop_on %q: hazard marked %v:\n%+v", c.stopOn, got, r.Report)
		}
	}
}

// meta's stop_on takes only known conditions, over the defaults.
func TestStopOnParse(t *testing.T) {
	for _, bad := range []string{`["damage"]`, `{"boredom": True}`, `{"damage": 1}`, `{"turns": -1}`, `{"turns": True}`} {
		if _, err := assist.ParseScript("meta = {\"name\": \"X\", \"stop_on\": " + bad + "}\ndef main(a):\n    pass\n"); err == nil {
			t.Fatalf("stop_on %s accepted", bad)
		}
	}
	sc, err := assist.ParseScript("meta = {\"name\": \"X\"}\ndef main(a):\n    pass\n")
	if err != nil || sc.StopOn != assist.DefaultStopOn {
		t.Fatalf("default %+v %v", sc, err)
	}
	sc, err = assist.ParseScript("meta = {\"name\": \"X\", \"stop_on\": {\"damage\": False, \"turns\": 0}}\ndef main(a):\n    pass\n")
	want := assist.StopOn{Turns: 0, Anomaly: true}
	if err != nil || sc.StopOn != want {
		t.Fatalf("damage off %+v %v", sc, err)
	}
}

// stop_on's turns stops a run once it has spent that many; 0 lets it go.
func TestScriptStopOnTurns(t *testing.T) {
	for _, c := range []struct{ stopOn, want string }{
		{`{"turns": 3}`, "Stopped: 3 turns spent."},
		{`{"turns": 0}`, "laps done"},
	} {
		src := `meta = {"name": "Laps", "stop_on": ` + c.stopOn + `}

def main(a):
    for i in range(5):
        move(2)
        move(1)
    return "laps done"
`
		call := playWith(t, assist.Options{Scripts: scripts(src)})
		if v := call.runID(t, "script:1", "0"); !strings.HasPrefix(v.Note, c.want) {
			t.Fatalf("stop_on %s: note %q", c.stopOn, v.Note)
		}
	}
}

// stop_on's density (when a script turns it on) and anomaly (unless
// turned off) stop a run whose scan newly suspects a sector. Sector 1's neighbours are
// FedSpace, which no density makes a suspect, so it runs outside.
func TestScriptStopOnScan(t *testing.T) {
	for _, c := range []struct {
		name, stopOn, want string
		setup              func(g *fakeGame)
	}{
		{"density on", `{"density": True}`, "Stopped: unexplained density 105 in 12.", func(g *fakeGame) { g.mass = map[int]int{12: 5} }},
		{"density by default", `{}`, "scanned", func(g *fakeGame) { g.mass = map[int]int{12: 5} }},
		{"anomaly", `{}`, "Stopped: anomaly in 12.", func(g *fakeGame) { g.anomaly = map[int]bool{12: true} }},
		{"anomaly off", `{"anomaly": False}`, "scanned", func(g *fakeGame) { g.anomaly = map[int]bool{12: true} }},
		{"nothing odd", `{}`, "scanned", func(g *fakeGame) {}},
	} {
		src := `meta = {"name": "Look", "stop_on": ` + c.stopOn + `}

def main(a):
    scan()
    return "scanned"
`
		call := playWith(t, assist.Options{Scripts: scripts(src)}, withScanner("density"), outside, c.setup)
		if v := call.runID(t, "script:1"); !strings.HasPrefix(v.Note, c.want) {
			t.Fatalf("%s: note %q", c.name, v.Note)
		}
	}
}

// By default a scan that suspects a neighbour (likely someone's ship)
// doesn't stop the run: it goes on the other way, as an explore should.
func TestScriptGoesOnPastSuspect(t *testing.T) {
	src := `meta = {"name": "Explore on"}

def main(a):
    scan("density")
    if sector(12).suspect == None:
        return "12 not suspect"
    r = move(15)
    return "in %d" % here()
`
	call := playWith(t, assist.Options{Scripts: scripts(src)}, withScanner("density"), outside, func(g *fakeGame) {
		g.warps[11], g.warps[15] = []int{12, 15}, []int{11}
		g.mass = map[int]int{12: 5}
	})
	if v := call.runID(t, "script:1"); !strings.HasPrefix(v.Note, "in 15") {
		t.Fatalf("note %q", v.Note)
	}
}

// A sector already suspected before the run doesn't stop it again.
func TestScriptStopOnKnownSuspect(t *testing.T) {
	src := `meta = {"name": "Look", "stop_on": {"density": True}}

def main(a):
    scan()
    scan()
    return "scanned"
`
	call := playWith(t, assist.Options{Scripts: scripts(src, src)}, withScanner("density"), outside, func(g *fakeGame) { g.mass = map[int]int{12: 5} })
	if v := call.runID(t, "script:1"); !strings.HasPrefix(v.Note, "Stopped: unexplained density") {
		t.Fatalf("first run: %q", v.Note)
	}
	if v := call.runID(t, "script:2"); v.Note != "scanned" {
		t.Fatalf("second run: %q", v.Note)
	}
}

// through_suspects takes a list of sectors: a suspect in it is flown
// through, one not in it still stops the move (a colonist run passing
// its own ends, whose density the player knows the reason for).
func TestMoveThroughListedSuspects(t *testing.T) {
	src := `meta = {"name": "Run", "stop_on": {"density": False}}

def main(a):
    scan("density")
    r = move(13, through_suspects = [14])
    if r.ok:
        return "went"
    while here() != 13:
        r = move(13, through_suspects = [12])
        if not r.ok:
            return r.error
    return "%s; in %d" % (r.reason, here())
`
	c := playWith(t, assist.Options{Scripts: scripts(src)}, withScanner("density"), outside, func(g *fakeGame) {
		g.mass = map[int]int{12: 5}
	})
	if v := c.runID(t, "script:1", "0"); v.Note != "; in 13" {
		t.Fatalf("note %q\n%s", v.Note, strings.Join(c.g.commands(), "\n"))
	}
}

// stardock() not yet known asks the game's info (V) once, which names
// it when the sysop allows.
func TestStardockAsksGameInfo(t *testing.T) {
	for _, c := range []struct {
		shown bool
		want  string
	}{{true, "dock 4 4"}, {false, "dock None None"}} {
		src := `meta = {"name": "Dock"}

def main(a):
    return "dock %s %s" % (stardock(), stardock())
`
		call := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) {
			g.ext = func(g *fakeGame, action string, _ map[string]any, _ map[string]any) []map[string]any {
				ev := map[string]any{"type": events.TypeGame, "sectors": 1000}
				if action == "game_status" && c.shown {
					ev["stardock"] = 4
				}
				return []map[string]any{ev}
			}
		})
		if v := call.runID(t, "script:1", "0"); v.Note != c.want {
			t.Fatalf("shown %v: note %q\n%q", c.shown, v.Note, call.g.commands())
		}
		if got := strings.Count(strings.Join(call.g.commands(), "\n"), "game_status"); got != 1 {
			t.Fatalf("shown %v: %d game_status, want 1:\n%q", c.shown, got, call.g.commands())
		}
	}
}

// buy leaves out gear the ship already has, looking at its info first
// when the gear isn't known; with nothing left it sends no buy.
func TestBuySkipsGearAboard(t *testing.T) {
	src := `meta = {"name": "Scanner"}

def main(a):
    b = buy({"density_scanner": 1})
    return "ok %s, bought %d" % (b.ok, len(b.bought))
`
	call := playWith(t, assist.Options{Scripts: scripts(src)}, func(g *fakeGame) {
		g.gear, g.scanner = false, "density"
		g.pre = func(g *fakeGame, action string, _ map[string]any, _ map[string]any) ([]map[string]any, bool) {
			if action == "info" {
				g.gear = true
			}
			return nil, false
		}
	})
	if v := call.runID(t, "script:1", "0"); v.Note != "ok True, bought 0" {
		t.Fatalf("note %q", v.Note)
	}
	cmds := strings.Join(call.g.commands(), "\n")
	if !strings.Contains(cmds, "info") || strings.Contains(cmds, "buy") {
		t.Fatalf("want info and no buy:\n%s", cmds)
	}
	// Without a scanner it buys one.
	call = playWith(t, assist.Options{Scripts: scripts(src)})
	if v := call.runID(t, "script:1", "0"); v.Note != "ok True, bought 1" {
		t.Fatalf("no scanner: note %q", v.Note)
	}
}
