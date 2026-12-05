package twtext

import (
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Planets changing hands, from sessions rivals played on registered
// 1.03d (December 2026 probes): another trader's planets claimed (no
// citadel, and a level 1 citadel) and one blown up; the same by a
// corporation's member, who claims one for the corp, one for himself
// and makes one for the corp; citadel levels 4 and 5; and the owner's
// next login, which says nothing of it.
func TestPlanetHands(t *testing.T) {
	var got string
	for _, f := range []string{"103d_planet_claim.jsonl", "103d_planet_corp.jsonl",
		"103d_citadel_l4.jsonl", "103d_citadel_l5.jsonl", "103d_planet_lost.jsonl"} {
		got += decodeSession(t, f, events.TypePlanet, events.TypeNotice)
	}
	golden(t, "103d_planet_hands.want", got)
}

// semantics returns the events of kind T decoded from a capture.
func semantics[T events.Semantic](t *testing.T, name string) []T {
	t.Helper()
	d := &Decoder{}
	var out []T
	for _, tr := range turns(t, name) {
		for _, e := range d.Turn(tr) {
			if v, ok := e.(T); ok {
				out = append(out, v)
			}
		}
	}
	return out
}

// planetNotices returns name's notices about planets, by kind.
func planetNotes(t *testing.T, name string) map[string][]*events.Notice {
	out := map[string][]*events.Notice{}
	for _, n := range semantics[*events.Notice](t, name) {
		switch n.Kind {
		case "planet_created", "planet_claimed", "planet_destroyed":
			out[n.Kind] = append(out[n.Kind], n)
		}
	}
	return out
}

func num(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

// The notices carry the planet's number from its display on landing; a
// planet just made has none yet.
func TestPlanetNoticeNumbers(t *testing.T) {
	ns := planetNotes(t, "103d_planet_claim.jsonl")
	c, x := ns["planet_claimed"], ns["planet_destroyed"]
	if len(c) != 2 || c[0].Planet != "Zed Field" || num(c[0].Number) != 5 ||
		c[1].Planet != "Zed Fort" || num(c[1].Number) != 4 {
		t.Errorf("claimed: %+v", c)
	}
	if len(x) != 1 || x[0].Planet != "Zed Ruin" || num(x[0].Number) != 6 || num(x[0].Sector) != 21 {
		t.Errorf("destroyed: %+v", x)
	}
	// A corporation's member answers whose the planet is first.
	ns = planetNotes(t, "103d_planet_corp.jsonl")
	c, m := ns["planet_claimed"], ns["planet_created"]
	if len(c) != 2 || num(c[0].Number) != 5 || num(c[1].Number) != 4 {
		t.Errorf("corp claimed: %+v", c)
	}
	if len(m) != 1 || m[0].Planet != "Krell World" || m[0].Number != nil || num(m[0].Sector) != 21 {
		t.Errorf("corp created: %+v", m)
	}
	// The owner's next login: nothing about the planets lost.
	if ns := planetNotes(t, "103d_planet_lost.jsonl"); len(ns) != 0 {
		t.Errorf("owner told: %+v", ns)
	}
}

// "Claimed by: Corp #1, Krell Corp": owner_corp; a personal planet has
// none.
func TestPlanetOwnerCorp(t *testing.T) {
	owners := map[string]*events.PlanetInfo{}
	for _, p := range semantics[*events.PlanetInfo](t, "103d_planet_corp.jsonl") {
		owners[p.Name] = p // the last display of each
	}
	if p := owners["Zed Field"]; p == nil || p.Owner != "Corp #1, Krell Corp" || num(p.OwnerCorp) != 1 {
		t.Errorf("corp's: %+v", p)
	}
	if p := owners["Zed Fort"]; p == nil || p.Owner != "Krell Raider" || p.OwnerCorp != nil {
		t.Errorf("personal: %+v", p)
	}
}

// Citadel levels 4 (a planetary TransWarp drive, 10 days) and 5 (a
// planetary shield), the last.
func TestCitadelTop(t *testing.T) {
	var four, five *events.PlanetInfo
	for _, p := range semantics[*events.PlanetInfo](t, "103d_citadel_l4.jsonl") {
		if p.Name == "Zed Home" {
			four = p
		}
	}
	if four == nil || num(four.Citadel) != 3 || four.Building != "Planetary TransWarp Drive System" || num(four.BuildDays) != 10 {
		t.Errorf("level 4 building: %+v", four)
	}
	for _, p := range semantics[*events.PlanetInfo](t, "103d_citadel_l5.jsonl") {
		if p.Name == "Zed Home" {
			five = p
		}
	}
	if five == nil || num(five.Citadel) != 5 || five.Building != "" {
		t.Errorf("level 5: %+v", five)
	}
}
