package world

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

func threatWorld() *World {
	w := New()
	w.Date = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	w.Ships = map[int]events.ShipSpec{
		8:  {Number: 8, Class: "Merchant Freighter", MaxFighters: 300, FightersPerAttack: 100},
		11: {Number: 11, Class: "StarMaster", MaxFighters: 5000, FightersPerAttack: 2000},
	}
	return w
}

func day(w *World, ago int) string { return w.Date.AddDate(0, 0, -ago).Format(time.DateOnly) }

// Only armed traders threaten: a merchant's Freighter with its 300
// fighters doesn't; a trader with more, a warship with any, or anyone
// who attacked the rival lately does.
func TestMenace(t *testing.T) {
	w := threatWorld()
	w.Others = map[string]*Sighting{
		"Merch": {Sector: 40, Date: day(w, 0), Fighters: 300, ShipType: "Murene Merchant Freighter"},
		"Old":   {Sector: 41, Date: day(w, 9), Fighters: 3000, ShipType: "Merchant Cruiser"},
	}
	if m, why := w.Menace(true); m != 0 {
		t.Fatalf("merchants and old sightings: menace %d (%s), want 0", m, why)
	}
	w.Others["Raid"] = &Sighting{Sector: 50, Date: day(w, 1), Fighters: 60, ShipType: "Atomo Ind StarMaster"}
	if m, _ := w.Menace(true); m != 400 {
		t.Errorf("a StarMaster with 60 fighters: menace %d, want ArmedFrom 400", m)
	}
	w.Others["Armed"] = &Sighting{Sector: 51, Date: day(w, 2), Fighters: 1200, ShipType: "Merchant Cruiser"}
	if m, why := w.Menace(true); m != 1200 || why == "" {
		t.Errorf("1200 fighters seen: menace %d (%s)", m, why)
	}
	// Without strangers, an armed trader counts only once it is known
	// to attack.
	if m, why := w.Menace(false); m != 0 {
		t.Errorf("armed strangers, not wary: menace %d (%s), want 0", m, why)
	}
	w.Killers = map[string]string{"Armed": day(w, 1)}
	if m, _ := w.Menace(false); m != 1200 {
		t.Errorf("an armed trader in the news for a kill: menace %d, want its 1200", m)
	}
	w = threatWorld()
	w.Grudges = map[string]*Grudge{"Ghost": {Weight: 3, Date: day(w, 4)}}
	if m, _ := w.Menace(true); m != 1000 {
		t.Errorf("attacked by someone never seen: menace %d, want WrongedThreat 1000", m)
	}
	if !w.Warship("Atomo Ind StarMaster") || w.Warship("Murene Merchant Freighter") {
		t.Error("warship by catalogue")
	}
}

// ParkSpot leaves the pair and its ports for a quiet dead end near by,
// away from where others were seen, never FedSpace or past the hops.
func TestParkSpot(t *testing.T) {
	w := threatWorld()
	// 20 <-> 21 is the pair (ports); 22 is an empty corridor to 23 (a
	// dead end with a port), 24 (an empty dead end) and 25; 26 is an empty
	// dead end where a trader was seen; 5 is FedSpace.
	link := func(s int, port bool, warps ...int) {
		sec := &events.Sector{SectorView: events.SectorView{Sector: s}, Warps: warps}
		if port {
			sec.Port = &events.PortSummary{Name: "P", Class: 1, Trade: "BBS"}
		}
		w.Sectors[s] = sec
	}
	link(20, true, 21, 22, 5)
	link(21, true, 20, 26)
	link(22, false, 20, 23, 24, 25)
	link(23, true, 22)
	link(24, false, 22)
	link(25, false, 22, 27, 28)
	link(26, false, 21)
	link(5, false, 20)
	w.Here = 20
	w.LastPair = &Pair{Buy: 20, Sell: 21, Product: "equipment"}
	w.Others = map[string]*Sighting{"Seen": {Sector: 26, Date: day(w, 0)}}
	if s, p := w.ParkSpot(4); s != 24 || len(p) != 2 {
		t.Errorf("park in %d via %v, want 24 in 2 moves", s, p)
	}
	if s, p := w.ParkSpot(1); s != 22 || len(p) != 1 {
		t.Errorf("one hop: park in %d via %v, want the empty 22", s, p)
	}
	if s, _ := w.ParkSpot(0); s != 20 {
		t.Errorf("no hops: park in %d, want here", s)
	}
	// A ship in the best spot rules it out: guards don't stop a ship
	// already inside.
	w.Others["Hunter"] = &Sighting{Sector: 24, Date: day(w, 0)}
	if s, _ := w.ParkSpot(4); s == 24 || s == 0 {
		t.Errorf("24 taken: park in %d, want another spot", s)
	}
}

// Danger from guards alone is forgiven after GuardDays; from mines,
// never.
func TestForgiveGuards(t *testing.T) {
	w := threatWorld()
	one := 50 // guards enough to be danger, not a flag
	w.Date = w.Date.AddDate(0, 0, -2)
	w.dangerFrom(&events.SectorView{Sector: 30, Fighters: &events.Deployed{Count: one, Owner: "Krell"}})
	w.dangerFrom(&events.SectorView{Sector: 31, Mines: &events.Deployed{Count: one, Owner: "Krell"}})
	w.Date = w.Date.AddDate(0, 0, 1)
	w.dangerFrom(&events.SectorView{Sector: 32, Fighters: &events.Deployed{Count: one, Owner: "Krell"}})
	if got := w.Forgive(); len(got) != 0 {
		t.Errorf("a day later: forgave %v", got)
	}
	w.Date = w.Date.AddDate(0, 0, 1)
	if got := w.Forgive(); len(got) != 1 || got[0] != 30 || w.Unsafe(30) || !w.Unsafe(31) || !w.Unsafe(32) {
		t.Errorf("two days on: forgave %v; danger %v", got, w.Danger)
	}
}

// The Daily Journal warns everyone: a trader the news says destroyed a
// ship menaces the rival though it never met it, for GrudgeDays. The
// news lines are the decoder's output for a real session
// (internal/events/twtext/testdata/103d_destroyed_news.want).
func TestMenaceFromNews(t *testing.T) {
	f, err := os.Open("../../../../../internal/events/twtext/testdata/103d_destroyed_news.want")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := threatWorld()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var h struct{ Type string }
		if json.Unmarshal(sc.Bytes(), &h) == nil {
			w.Apply(h.Type, sc.Bytes())
		}
	}
	if m, why := w.Menace(false); m != 1000 || !strings.Contains(why, "Tester2") {
		t.Errorf("after the news of Tester2's kill: menace %d (%s), want WrongedThreat 1000", m, why)
	}
	if _, ok := w.Killers["Tester"]; ok {
		t.Error("the victim taken for a killer")
	}
	w.Date = w.Date.AddDate(0, 0, 11)
	if m, _ := w.Menace(true); m != 0 {
		t.Errorf("old news: menace %d, want 0", m)
	}
}

// A handful of guards is a flag, not danger: one fighter must not wall
// a sector off.
func TestTrickleGuards(t *testing.T) {
	w := threatWorld()
	w.dangerFrom(&events.SectorView{Sector: 30, Fighters: &events.Deployed{Count: 1, Owner: "Krell"}})
	if w.Danger[30] {
		t.Error("one guard walled 30 off")
	}
	w.MarkDanger(30)
	if !w.Danger[30] {
		t.Error("MarkDanger didn't")
	}
}
