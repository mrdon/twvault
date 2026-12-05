package twtext

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The fixtures are turn texts from real TW2002 1.03d sessions.
func fixture(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// jsonEq compares as JSON, the form the events are consumed in.
func jsonEq(t *testing.T, what string, got any, want string) {
	t.Helper()
	g, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var a, b any
	json.Unmarshal(g, &a)
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("bad want: %v", err)
	}
	ga, _ := json.Marshal(a)
	gb, _ := json.Marshal(b)
	if string(ga) != string(gb) {
		t.Errorf("%s:\n got %s\nwant %s", what, ga, gb)
	}
}

const l2 = `"v":0,"t":0,"type":"","seq":0,"source":"text"`

func TestParseSectors(t *testing.T) {
	for _, c := range []struct{ file, want string }{
		{"103d_sector_port_planet.txt", `{` + l2 + `,"sector":1,"cluster":"The Federation",
			"beacon":"FedSpace, FedLaw Enforced","port":{"name":"Sol","class":0},
			"planets":[{"name":"Terra","class":"M"}],"warps":[2,3,4,5,6,7]}`},
		{"103d_sector_unexplored.txt", `{` + l2 + `,"sector":83,"cluster":"Cymbeline","unexplored":true,
			"port":{"name":"Nostromo","class":7,"trade":"SSS"},"warps":[337,9,996,384,622,98]}`},
		{"103d_sector_trader.txt", `{` + l2 + `,"sector":1,"cluster":"The Federation","unexplored":true,
			"beacon":"FedSpace, FedLaw Enforced","port":{"name":"Sol","class":0},
			"planets":[{"name":"Terra","class":"M"}],
			"traders":[{"name":"Tester","rank":"Civilian","fighters":30,"ship":"Probe","ship_type":"Provornyy Merchant Cruiser"}],
			"warps":[2,3,4,5,6,7]}`},
		{"103d_sector_fighters.txt", `{` + l2 + `,"sector":83,"cluster":"Cymbeline",
			"port":{"name":"Nostromo","class":7,"trade":"SSS"},
			"fighters":{"count":10,"owner":"yours","mode":"toll"},"warps":[337,9,996,384,622,98]}`},
	} {
		got := ParseSectors(fixture(t, c.file))
		if len(got) != 1 {
			t.Errorf("%s: %d sectors", c.file, len(got))
			continue
		}
		jsonEq(t, c.file, got[0], c.want)
	}
}

func TestParseSectorsOther(t *testing.T) {
	// Formats from the 1.03d program's strings, and 3.x's bracketed
	// unexplored warps.
	text := "Sector  : 5 in uncharted space.\n" +
		"Ferrengi: Grak, with 400 ftrs,\n" +
		"          in Spoon (Ferrengi Assault Trader)\n" +
		"Traders : Joe [3], w/ 1,200 ftrs,\n" +
		"          in Boat (Merchant Freighter)\n" +
		"          Admiral Ann, w/ 5 ftrs,\n" +
		"          in Barge (Taurean Mule)\n" +
		"Mines   : 12 (NOT yours!)\n" +
		"Gizmo   : something new\n" +
		"Warps to Sector(s) :  (6) - 7\n" +
		"Warps to Sector(s) :  8\n" // a move prompt's list: no sector
	got := ParseSectors(text)
	if len(got) != 1 {
		t.Fatalf("%d sectors", len(got))
	}
	jsonEq(t, "sector", got[0], `{`+l2+`,"sector":5,"cluster":"uncharted space",
		"traders":[{"name":"Grak","kind":"ferrengi","fighters":400,"ship":"Spoon","ship_type":"Ferrengi Assault Trader"},
		{"name":"Joe","corp":3,"fighters":1200,"ship":"Boat","ship_type":"Merchant Freighter"},
		{"name":"Ann","rank":"Admiral","fighters":5,"ship":"Barge","ship_type":"Taurean Mule"}],
		"mines":{"count":12,"owner":"NOT yours!"},
		"unparsed":["Gizmo: something new"],"warps":[6,7]}`)
}

func TestParsePort(t *testing.T) {
	want := `{` + l2 + `,"name":"Nostromo","products":[
		{"product":"fuel_ore","status":"selling","amount":2630,"percent":100,"on_board":0},
		{"product":"organics","status":"selling","amount":2280,"percent":100,"on_board":0},
		{"product":"equipment","status":"selling","amount":2480,"percent":100,"on_board":0}]}`
	jsonEq(t, "port", ParsePort(fixture(t, "103d_port_report.txt")), want)
	if p := ParsePort(fixture(t, "103d_computer_port_class0.txt")); p != nil {
		t.Errorf("class 0 report parsed as %+v", p)
	}
}

func TestParseStatus(t *testing.T) {
	jsonEq(t, "info", ParseStatus(fixture(t, "103d_info.txt")), `{`+l2+`,
		"trader":"Tester","rank":"Civilian","ship":"Probe","ship_type":"Provornyy Merchant Cruiser",
		"sector":83,"turns":56,"credits":159,"holds":20,"holds_empty":11,
		"cargo":{"fuel_ore":5,"organics":3,"equipment":1},"colonists":0,"fighters":30,"shields":0,
		"alignment":0,"experience":1,"gear":{"mines":0,"beacons":0,"genesis_torpedoes":0,
		"ether_probes":0,"atomic_detonators":0,"corbomite":0,"cloaks":0,"mine_disruptors":0,
		"psychic_probe":false,"planet_scanner":false}}`)
	// Equipment, two to a line, from a session that bought one of each.
	jsonEq(t, "info with gear", ParseStatus(fixture(t, "103d_info_gear.txt")), `{`+l2+`,
		"trader":"Tester","rank":"Lance Corporal","ship":"Hauler","ship_type":"Kvertoo Merchant Cruiser",
		"sector":569,"turns":4973,"credits":3531100,"holds":23,"holds_empty":23,
		"cargo":{"fuel_ore":0,"organics":0,"equipment":0},"colonists":0,"fighters":40,"shields":12,
		"alignment":2230,"experience":4,"gear":{"mines":3,"beacons":2,"genesis_torpedoes":1,
		"ether_probes":4,"atomic_detonators":1,"corbomite":1,"cloaks":1,"mine_disruptors":2,
		"scanner":"holo","psychic_probe":true,"planet_scanner":true}}`)
	jsonEq(t, "trade", ParseStatus(fixture(t, "103d_trade.txt")), `{`+l2+`,
		"credits":263,"holds_empty":15}`)
	jsonEq(t, "docking", ParseStatus(fixture(t, "103d_port_report.txt")), `{`+l2+`,
		"turns":56,"credits":300,"holds_empty":20}`)
	if s := ParseStatus(fixture(t, "103d_sector_fighters.txt")); s != nil {
		t.Errorf("sector display gave status %+v", s)
	}
}

func TestParseMessages(t *testing.T) {
	got := ParseMessages(fixture(t, "103d_login_message.txt"))
	if len(got) != 1 {
		t.Fatalf("%d messages", len(got))
	}
	jsonEq(t, "msg", got[0], `{`+l2+`,"channel":"private","from":"Zed",
		"body":"Meet me at sector 83, bring ore"}`)
	got = ParseMessages("Received from Deployed Fighters at 1:02:03 AM S.D. 12/03/38:\n> Hello\n> there\n\n")
	if len(got) != 1 || got[0].Channel != "system" || got[0].Body != "Hello\nthere" {
		t.Errorf("system message = %+v", got)
	}
}

func TestParseNotices(t *testing.T) {
	got := ParseNotices("Your fighters in sector 83 destroyed a Sub Space Ether Probe.\n" +
		"The Ferrengi destroyed 25 fighters.\nnothing\n")
	if len(got) != 2 {
		t.Fatalf("%d notices", len(got))
	}
	jsonEq(t, "probe", got[0], `{`+l2+`,"kind":"probe_destroyed","sector":83,
		"text":"Your fighters in sector 83 destroyed a Sub Space Ether Probe."}`)
	jsonEq(t, "fighters", got[1], `{`+l2+`,"kind":"fighters_destroyed","who":"The Ferrengi","count":25,
		"text":"The Ferrengi destroyed 25 fighters."}`)
	// Captured: the mail the owner of fighters guarding a sector reads.
	got = ParseNotices("> Report Sector 21: Hun Raider is attacking!\n> Hun Raider destroyed 15 of your fighters in sector 21\n")
	if len(got) != 1 {
		t.Fatalf("guard: %d notices", len(got))
	}
	jsonEq(t, "guard", got[0], `{`+l2+`,"kind":"fighters_destroyed","who":"Hun Raider","count":15,"sector":21,
		"text":"Hun Raider destroyed 15 of your fighters in sector 21"}`)
}

func TestDecoderPortSector(t *testing.T) {
	d := &Decoder{}
	d.Turn(&events.Turn{Text: fixture(t, "103d_sector_fighters.txt")})
	text := fixture(t, "103d_computer_port.txt")
	evs := d.Turn(&events.Turn{Text: text, Screen: []string{
		"Computer command (?=Help) ? R", "What sector is the port in? [83] 83",
		"Commerce report for Nostromo: 12/02/38 12:01:45 PM"}})
	if len(evs) != 1 {
		t.Fatalf("events = %+v", evs)
	}
	p := evs[0].(*events.Port)
	if p.Sector == nil || *p.Sector != 83 || p.Class == nil || *p.Class != 7 {
		t.Errorf("port = %+v", p)
	}
}
