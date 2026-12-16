package rolling

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/tw103d/twdata"
)

// game is a played registered universe (package census's testdata)
// with the stock ship classes, its traders' ships made Scouts, at 240
// turns a day.
func game(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	f, err := os.Open("../census/testdata/" + twdata.DataFile + ".gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(z)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := os.ReadFile("../ships/stock.dat")
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{twdata.DataFile: data, twdata.StatsFile: stats,
		twdata.ShipFile: make([]byte, (twdata.Ships.Last+1)*twdata.ShipSize)} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	g, err := twdata.ReadGame(dir)
	if err != nil {
		t.Fatal(err)
	}
	g.TurnsPerDay = 240
	if err := twdata.WriteGame(dir, g); err != nil {
		t.Fatal(err)
	}
	for n := twdata.Ships.First; n <= twdata.Ships.Last; n++ {
		s, _ := twdata.Ships.Read(dir, n)
		s.Class = 2
		if err := twdata.Ships.Write(dir, n, s); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestUpdate(t *testing.T) {
	dir := game(t)
	players, err := twdata.Players.ReadAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	rec := -1
	for i, p := range players {
		if p.Name == "Zed Owner" {
			rec = twdata.Players.First + i
		}
	}
	if rec < 0 {
		t.Fatal("no Zed Owner")
	}
	zed := players[rec-twdata.Players.First]
	before, _ := os.ReadFile(filepath.Join(dir, twdata.DataFile))

	// By the caller's name, in any case; only Zed's turns change.
	var got Trader
	found, err := Update(dir, strings.ToUpper(zed.BBSName), func(tr Trader) int { got = tr; return tr.Turns + 100 })
	if err != nil || !found {
		t.Fatalf("found %v, %v", found, err)
	}
	if got != (Trader{Turns: zed.Turns, DayShare: 2, PerDay: 240}) {
		t.Errorf("read %+v", got)
	}
	after, _ := os.ReadFile(filepath.Join(dir, twdata.DataFile))
	at := int(twdata.Players.Offset(rec)) + twdata.PlayerTurns
	if twdata.Word(after, at) != zed.Turns+100 || !bytes.Equal(after[:at], before[:at]) || !bytes.Equal(after[at+2:], before[at+2:]) {
		t.Error("changed more than Zed's turns, or not them")
	}

	// Kept to what the turns word holds.
	Update(dir, zed.BBSName, func(Trader) int { return 40_000 })
	if p, _ := twdata.Players.Read(dir, rec); p.Turns != MaxTurns {
		t.Errorf("turns %d", p.Turns)
	}

	// Destroyed until they restart.
	p, _ := twdata.Players.Read(dir, rec)
	p.KilledBy = 3
	twdata.Players.Write(dir, rec, p)
	Update(dir, zed.BBSName, func(tr Trader) int { got = tr; return tr.Turns })
	if !got.Destroyed {
		t.Error("a destroyed trader isn't")
	}

	// Last on before the game's day: its next login is a new day's.
	g, _ := twdata.ReadGame(dir)
	p.KilledBy, p.LastOn = 0, g.Day-1
	twdata.Players.Write(dir, rec, p)
	Update(dir, zed.BBSName, func(tr Trader) int { got = tr; return tr.Turns })
	if !got.NewDay || got.Destroyed {
		t.Errorf("last on yesterday: %+v", got)
	}

	// Destroyed today (a self-destruct moves the next day on by two):
	// the game keeps them out 2 more days.
	p.KilledBy, p.LastOn = 3, g.Day+2
	twdata.Players.Write(dir, rec, p)
	Update(dir, zed.BBSName, func(tr Trader) int { got = tr; return tr.Turns })
	if got.WaitDays != 2 || !got.Destroyed || got.NewDay {
		t.Errorf("locked out: %+v", got)
	}

	// No trader: nothing asked, nothing changed.
	found, err = Update(dir, "Nobody Here", func(Trader) int { t.Error("asked about nobody"); return 0 })
	if found || err != nil {
		t.Errorf("found %v, %v", found, err)
	}
}
