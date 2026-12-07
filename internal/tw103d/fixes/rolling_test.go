package fixes

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// The rolling-turns mode, played on registered 1.03d (a trade-in needs
// the Shipyards): stock refills a trader's turns on their first call of
// a new day; patched, they keep what they have, while the game still
// writes down the day, starts a new trader with a day's turns and cuts
// turns to the new ship's day on a trade-in. Each call is on a new day,
// the calendar pinned forward as a host would turn it.
func TestRollingTurnsInGame(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 1.03d sessions")
	}
	v, err := game.Lookup("1.03d-reg")
	if err != nil {
		t.Skip("needs TW_1X_KEY: the Shipyards are closed unregistered")
	}
	for _, patched := range []bool{false, true} {
		name := "stock"
		if patched {
			name = "patched"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			playRolling(t, v, patched)
		})
	}
}

func playRolling(t *testing.T, v game.Version, patched bool) {
	dirs := game.Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	dir := dirs.GameDir(v)
	seed, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "static", "seeds", v.SeedID()+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	session := func() *game.Session {
		return &game.Session{Version: v, GameDir: dir, Caller: game.Caller{Name: "Ann", Node: 1}}
	}
	if _, err := session().ApplySeed(seed); err != nil {
		t.Fatal(err)
	}
	if err := session().Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	if patched {
		// With the bug fixes, as twmp makes a rolling game.
		if err := Apply(dir, append(IDs(), RollingTurns)); err != nil {
			t.Fatal(err)
		}
	}
	g, err := twdata.ReadGame(dir)
	if err != nil {
		t.Fatal(err)
	}
	day := g.TurnsPerDay
	today := time.Date(2026, 12, 6, 0, 0, 0, 0, time.Local)
	call := func(play func(*door)) {
		t.Helper()
		if err := game.PinCalendar(dir, today); err != nil {
			t.Fatal(err)
		}
		d := start(t, session())
		if play != nil {
			play(d)
		}
		d.quit()
		today = today.AddDate(0, 0, 1)
	}
	var rec int
	trader := func() twdata.Player {
		t.Helper()
		if rec == 0 {
			rec = playerRecord(t, dir, "Ann")
		}
		p, err := twdata.Players.Read(dir, rec)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	edit := func(f func(*twdata.Player)) {
		t.Helper()
		p := trader()
		f(&p)
		if err := twdata.Players.Write(dir, rec, p); err != nil {
			t.Fatal(err)
		}
	}

	// A new trader gets a day's turns, patched or not.
	call(nil)
	p := trader()
	if p.Turns != day {
		t.Errorf("a new trader has %d turns, want a day's %d", p.Turns, day)
	}
	first := p.LastOn

	// The next day with 7 turns: stock fills them up to a day; patched
	// keeps 7, and the day is written down either way.
	edit(func(p *twdata.Player) { p.Turns = 7 })
	call(nil)
	want := day
	if patched {
		want = 7
	}
	if p = trader(); p.Turns != want || p.LastOn != first+1 {
		t.Errorf("after a new day with 7: %d turns, last on %d; want %d, %d", p.Turns, p.LastOn, want, first+1)
	}

	// The next day holding two and a half days' turns: kept either way,
	// but stock leaves the last-on date behind.
	banked := day * 5 / 2
	edit(func(p *twdata.Player) { p.Turns = banked })
	call(nil)
	wantOn := first + 2
	if !patched {
		wantOn = first + 1
	}
	if p = trader(); p.Turns != banked || p.LastOn != wantOn {
		t.Errorf("after a new day with %d: %d turns, last on %d; want %d, %d", banked, p.Turns, p.LastOn, banked, wantOn)
	}

	// A trade-in for a Colonial Transport cuts the bank to its day, in
	// both: the mode leaves the Shipyards as they were.
	const transport = 6
	ct, err := twdata.ShipClasses.Read(dir, transport)
	if err != nil {
		t.Fatal(err)
	}
	edit(func(p *twdata.Player) { p.Sector, p.Credits = g.StarDock, 900_000 })
	call(func(d *door) { d.buyShip(transport, "Haul") })
	// Rounded: 0.583 of 60 is 35.
	if p, want := trader(), int(math.Round(ct.DayShare()*float64(day))); p.Turns != want {
		t.Errorf("after trading in for a Colonial Transport: %d turns, want its day's %d", p.Turns, want)
	}
}

// buyShip lands at the StarDock (the trader is in its sector) and
// trades the ship in at the Shipyards for class n, named name.
func (d *door) buyShip(n int, name string) {
	d.t.Helper()
	d.send("p")
	d.send("s")
	if out := d.send("\r"); !strings.Contains(out, "<StarDock>") {
		d.t.Fatalf("didn't land at the StarDock:\n%s", out)
	}
	d.send("s")
	d.send("b")
	if out := d.send("y"); !strings.Contains(out, "Which ship") {
		d.t.Fatalf("no trade-in:\n%s", out)
	}
	d.send(fmt.Sprint(n, "\r"))
	d.send("y")
	if out := d.send(name + "\r"); !strings.Contains(out, "<Shipyards>") {
		d.t.Fatalf("didn't buy the ship:\n%s", out)
	}
	d.send("l")
	d.send("l")
}
