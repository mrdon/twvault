package world

import (
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// A raider's view of another trader's planet, from the events of an
// invasion (twtext's testdata/103d_invade.jsonl): the sector display
// names it, its fighters stop the landing, a round thins them, the last
// lands the raider, which empties the treasury and claims it.
func TestPrizes(t *testing.T) {
	w := New()
	w.Status.Trader = "Krell Raider"
	w.Date = time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	w.Here = 400
	w.Sectors[400] = &events.Sector{SectorView: events.SectorView{Sector: 400, Planets: []events.Planet{{Name: "Bob Home", Class: "M"}}}}
	w.Sectors[1] = &events.Sector{SectorView: events.SectorView{Sector: 1, Planets: []events.Planet{{Name: "Terra", Class: "M"}}}}
	w.Sectors[986] = &events.Sector{SectorView: events.SectorView{Sector: 986, Planets: []events.Planet{{Name: "Ferrengal", Class: "M"}}}}
	ps := w.Prizes()
	if len(ps) != 1 || ps[0].Name != "Bob Home" || ps[0].Known {
		t.Fatalf("prizes from the displays: %+v", ps)
	}
	w.Apply(events.TypeEncounter, []byte(`{"type":"encounter","kind":"planet","planet":"Bob Home","sector":400,"own":29000,"fighters":1000}`))
	w.Apply(events.TypeCombat, []byte(`{"type":"combat","planet":"Bob Home","sector":400,"sent":300,"lost":300,"killed":110,"enemy_left":890}`))
	if p := w.Prizes()[0]; !p.Known || p.Fighters != 890 {
		t.Errorf("after a round: %+v", p)
	}
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"invaded_planet","planet":"Bob Home","sector":400,"number":5}`))
	w.Apply(events.TypePlanet, []byte(`{"type":"planet","number":5,"sector":400,"name":"Bob Home","owner":"Bob Two","citadel":2,"treasury":1020000,"fighters":{"amount":0}}`))
	if p := w.OnPrize(); p == nil || p.Treasury != 1020000 || p.Citadel != 2 || p.Owner != "Bob Two" || w.Landed() != nil {
		t.Fatalf("landed on it: %+v", p)
	}
	w.Apply(events.TypeTreasury, []byte(`{"type":"treasury","action":"withdraw","amount":1020000,"balance":0}`))
	w.Apply(events.TypeNotice, []byte(`{"type":"notice","kind":"planet_claimed","planet":"Bob Home","sector":400,"number":5}`))
	pl := w.Estate.Plunder
	if pl.Invaded != 1 || pl.Stolen != 1020000 || pl.Claimed != 1 {
		t.Errorf("plunder: %+v", pl)
	}
	if len(w.Prizes()) != 0 || len(w.Estate.Planets) != 1 || w.Landed() == nil || w.Landed().Citadel != 2 || !w.Landed().Taken {
		t.Errorf("claimed: prizes %+v, estate %+v", w.Prizes(), w.Estate.Planets)
	}
}

// A planet its sector's latest display no longer lists (busted) is no
// prize any more.
func TestPrizeGone(t *testing.T) {
	w := New()
	w.Status.Trader = "Me"
	w.Estate.Prizes = []*Prize{{Sector: 287, Name: "Dust 4"}, {Sector: 300, Name: "Rock"}}
	w.Apply(events.TypeSector, []byte(`{"type":"sector","sector":287}`))
	ps := w.Prizes()
	if len(ps) != 1 || ps[0].Name != "Rock" {
		t.Fatalf("prizes: %+v", ps)
	}
}
