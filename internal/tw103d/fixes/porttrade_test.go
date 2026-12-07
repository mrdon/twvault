package fixes

import (
	"encoding/binary"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/events/twtext"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// -capture writes each session's sector displays to the directory, as
// the event decoder's fixtures (internal/events/twtext/testdata).
var capture = flag.String("capture", "", "write the port-trade sessions' sector displays to this directory")

// The port-trade-display mode, played on registered 1.03d: the trader
// starts at Sol (sector 1, class 0), goes to Jackpot (4, class 5) and
// Crout (7, class 3), and calls again at the StarDock (class 9). Stock
// shows the class alone; patched adds the trades, except at Sol and the
// StarDock. The event decoder reads the same sectors from both.
func TestPortTradeInGame(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 1.03d sessions")
	}
	v, err := game.Lookup("1.03d-reg")
	if err != nil {
		t.Skip("needs TW_1X_KEY: twmp plays registered 1.03d")
	}
	texts := map[bool]string{}
	for _, patched := range []bool{false, true} {
		texts[patched] = playPortTrade(t, v, patched)
	}
	want := map[bool][]string{
		false: {"Ports   : Sol, Class 0", "Ports   : Jackpot, Class 5", "Ports   : Sol, Class 0",
			"Ports   : Crout, Class 3", "Ports   : Stargate Alpha I, Class 9 (StarDock)"},
		true: {"Ports   : Sol, Class 0", "Ports   : Jackpot, Class 5 (SBS)", "Ports   : Sol, Class 0",
			"Ports   : Crout, Class 3 (SBB)", "Ports   : Stargate Alpha I, Class 9 (StarDock)"},
	}
	portsRE := regexp.MustCompile(`(?m)^Ports   : .*?\s*$`)
	for patched, text := range texts {
		var got []string
		for _, l := range portsRE.FindAllString(text, -1) {
			got = append(got, regexp.MustCompile(`\s+$`).ReplaceAllString(l, ""))
		}
		if !slices.Equal(got, want[patched]) {
			t.Errorf("patched=%v: Ports lines %q, want %q", patched, got, want[patched])
		}
	}
	stock, patched := twtext.ParseSectors(texts[false]), twtext.ParseSectors(texts[true])
	if len(stock) != 5 || len(patched) != len(stock) {
		t.Fatalf("%d sectors stock, %d patched", len(stock), len(patched))
	}
	for i := range stock {
		if s, p := *stock[i].Port, *patched[i].Port; s != p || len(patched[i].Unparsed) != 0 {
			t.Errorf("sector %d: port %+v stock, %+v patched (unparsed %q)", stock[i].Sector, s, p, patched[i].Unparsed)
		}
	}
}

// playPortTrade plays the calls and returns what the game showed.
func playPortTrade(t *testing.T, v game.Version, patched bool) string {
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
		// With the bug fixes, as twmp makes a game.
		if err := Apply(dir, append(IDs(), PortTrade)); err != nil {
			t.Fatal(err)
		}
	}
	d := start(t, session())
	text := d.send("d")
	for _, k := range []string{"4", "1", "7"} {
		text += d.send(k + "\r")
	}
	d.quit()

	// The StarDock, by moving the trader there between calls.
	g, err := twdata.ReadGame(dir)
	if err != nil {
		t.Fatal(err)
	}
	rec := playerRecord(t, dir, "Ann")
	p, err := twdata.Players.Read(dir, rec)
	if err != nil {
		t.Fatal(err)
	}
	p.Sector = g.StarDock
	if err := twdata.Players.Write(dir, rec, p); err != nil {
		t.Fatal(err)
	}
	d = start(t, session())
	text += d.send("d")
	d.quit()
	if *capture != "" {
		name := "103d_sector_port_trade_stock.txt"
		if patched {
			name = "103d_sector_port_trade.txt"
		}
		if err := os.WriteFile(filepath.Join(*capture, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return text
}

// The patch frees two messages by pointing their readers at the
// segment's other copy: each reader must still find its words. And the
// table must say what the event decoder says each class trades.
func TestPortTradePatch(t *testing.T) {
	dir := installed(t)
	stock := read(t, dir)["TW2002.OVR"]
	if err := Apply(dir, []string{PortTrade}); err != nil {
		t.Fatal(err)
	}
	ovr := read(t, dir)["TW2002.OVR"]
	pstr := func(b []byte, at int) string { return string(b[at+1 : at+1+int(b[at])]) }
	for _, reader := range []int{0x36AD, 0x3644} {
		// "mov di,offset" of a string in the segment.
		ref := func(b []byte) int { return ovrSector + int(binary.LittleEndian.Uint16(b[ovrSector+reader+1:])) }
		if was, is := pstr(stock, ref(stock)), pstr(ovr, ref(ovr)); was != is || ref(ovr) == ref(stock) {
			t.Errorf("reader at %#x: %q, was %q", reader, is, was)
		}
	}
	for class := 1; class <= 8; class++ {
		bits, got := portTradeTable[class-1], ""
		for i := range 3 {
			got += map[bool]string{false: "B", true: "S"}[bits&(0x80>>i) != 0]
		}
		if bits&0x1F != 0x10 || got != twtext.PortTrade[class] {
			t.Errorf("class %d: table %#x (%s), decoder %s", class, bits, got, twtext.PortTrade[class])
		}
	}
}
