package twtext

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A raider with a planet scanner presses L in three sectors and aborts
// each landing with Q (rival lab probe, registered 1.03d, December
// 2026), then lands on the first: a level 3 planet with its cannon's atmospheric level at 40%,
// a sector of three (level 2 reacting 50%, no citadel, level 4 whose
// cannon fires only at ships entering), and a shielded level 5.
func TestPlanetScan(t *testing.T) {
	d := &Decoder{}
	var got []string
	for _, tr := range turns(t, "103d_planet_scan.jsonl") {
		for _, e := range d.Turn(tr) {
			if s, ok := e.(*events.PlanetScan); ok {
				b, _ := json.Marshal(s.Planets)
				got = append(got, fmt.Sprint(*s.Sector, " ", string(b)))
			}
		}
	}
	want := []string{
		`300 [{"number":3,"name":"Fort","owner":"Ann One","citadel":3,"fighters":2500,"military_reaction":0,"qcannon_atmos":40,"class":"M"}]`,
		`301 [{"number":4,"name":"Lone","owner":"Ann One","citadel":2,"fighters":1200,"military_reaction":50,"class":"M"},` +
			`{"number":5,"name":"Lone Two","owner":"Ann One","citadel":0,"fighters":0,"military_reaction":0,"class":"M"},` +
			`{"number":6,"name":"Qzx Gun","owner":"Ann One","citadel":4,"fighters":12345,"military_reaction":100,"qcannon_atmos":0,"class":"M"}]`,
		`302 [{"number":7,"name":"Shield Bay","citadel":0,"fighters":0,"military_reaction":0,"shielded":true}]`,
		// Landing after all: the list comes first.
		`300 [{"number":3,"name":"Fort","owner":"Ann One","citadel":3,"fighters":2500,"military_reaction":0,"qcannon_atmos":40,"class":"M"}]`,
	}
	if len(got) != len(want) {
		t.Fatalf("got %d scans:\n%v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("scan %d:\n got %s\nwant %s", i, got[i], want[i])
		}
	}
}
