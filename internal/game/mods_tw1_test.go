package game

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Each TW 1.03 mod, run on a real 1.03d game, changes what it should.
// See mods_test.go for the helpers and the Roaming StarDock.

// galabank writes the bank's accounts with credits in player 2's.
func galabank(t *testing.T, s *Session, credits float64) {
	t.Helper()
	b := make([]byte, 151*6)
	putReal48(b[2*6-6:], credits)
	if err := os.WriteFile(filepath.Join(s.GameDir, "GALABANK.DAT"), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func bankBalance(t *testing.T, s *Session) float64 {
	t.Helper()
	return real48(readTW(t, s, "GALABANK.DAT").b[2*6-6:])
}

func TestModBankInterest(t *testing.T) {
	s := modGame(t)
	enable(t, s, "twbank")
	nightly(t, s) // no bank yet: skipped
	galabank(t, s, 10000)
	nightly(t, s)
	if got := bankBalance(t, s); got < 10100 || got > 10500 {
		t.Errorf("10000 credits earned 1-5%% interest to %v", got)
	} else {
		t.Logf("10000 credits earned interest: %v", got)
	}
}

func TestModFighters(t *testing.T) {
	for _, id := range []string{"fedfite", "portdef", "rogue"} {
		t.Run(id, func(t *testing.T) {
			s := modGame(t)
			enable(t, s, id)
			// The mods draw their count at random, and Pascal's
			// Random(M) can come up 0: a night may place nothing.
			// Retry a few nights; five empty draws in a row are
			// vanishingly rare.
			var after twFile
			var secs []int
			for night := 0; night < 5 && len(secs) == 0; night++ {
				// Each night at its own time of day: the mod seeds its
				// Random from the clock, so a retry at the same moment
				// draws the same empty night again.
				s.asOf = time.Now().Add(time.Duration(night)*(97*time.Minute) + time.Duration(night)*130*time.Millisecond)
				before := readTW(t, s, "TWDATA.DAT")
				nightly(t, s)
				after = readTW(t, s, "TWDATA.DAT")
				secs = newFighters(before, after)
			}
			if len(secs) != 1 {
				t.Fatalf("fighters changed in sectors %v, want one", secs)
			}
			n := secs[0]
			t.Logf("%d fighters, owner %d, mode %d, in sector %d", after.int(sectorOff(n)+104),
				after.int(sectorOff(n)+110), after.int(sectorOff(n)+118), n)
		})
	}
}

func TestModRandomMessage(t *testing.T) {
	s := modGame(t)
	enable(t, s, "rmsg")
	before := readTW(t, s, "TWSMF.DAT")
	nightly(t, s)
	after := readTW(t, s, "TWSMF.DAT")
	if len(after.b) != len(before.b)+2*186 {
		t.Fatalf("TWSMF.DAT grew %d bytes, want two 186-byte messages", len(after.b)-len(before.b))
	}
	for i := 0; i < 2; i++ {
		off := len(before.b) + 186*i
		msg := string(after.b[off+1 : off+1+int(after.b[off])])
		to, from := after.int(off+161), after.int(off+163)
		if to != 2 || (from != 1 && from != -1) || msg == "" {
			t.Errorf("message %q to %d from %d", msg, to, from)
		}
		t.Logf("message to %d from %d: %q", to, from, msg)
	}
}

func TestModWarpFail(t *testing.T) {
	s := modGame(t)
	enable(t, s, "warpfail")
	before := readTW(t, s, "TWDATA.DAT")
	nightly(t, s)
	after := readTW(t, s, "TWDATA.DAT")
	var cut []int
	for n := 1; n <= twSectors; n++ {
		if before.int(sectorOff(n)+84) != 0 && after.int(sectorOff(n)+84) == 0 {
			cut = append(cut, n)
		}
	}
	if len(cut) != 1 {
		t.Fatalf("warps cut in sectors %v, want one", cut)
	}
	nightly(t, s) // the hole moves on and the sector's warps come back
	again := readTW(t, s, "TWDATA.DAT")
	if again.int(sectorOff(cut[0])+84) != before.int(sectorOff(cut[0])+84) {
		t.Errorf("sector %d's warps were not restored", cut[0])
	}
}

// Mods whose evidence is their entry in the sysop's log.
func TestModLogged(t *testing.T) {
	for _, c := range []struct{ id, log string }{
		{"crystal", "The Crystalline Entity appears in Sector"},
		{"meteor", "A meteor shower hits in Sector"},
		{"events", "TW Events Booted in Daily Mode"},
		{"missions", "TW Missions Booted in"},
	} {
		t.Run(c.id, func(t *testing.T) {
			s := modGame(t)
			enable(t, s, c.id)
			nightly(t, s)
			if !logHas(t, s, c.log) {
				t.Errorf("TWGAME.LOG has no %q", c.log)
			}
		})
	}
}

func TestModRestock(t *testing.T) {
	s := modGame(t)
	enable(t, s, "restock")
	nightly(t, s)
	nightly(t, s)
	b, err := os.ReadFile(filepath.Join(s.GameDir, "RESTOCK.DAT"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(b)); got != "2" {
		t.Errorf("RESTOCK.DAT counts %q days, want 2", got)
	}
}

func TestModFerrengi(t *testing.T) {
	for _, c := range []struct {
		id      string
		records []int // Ferrengi records it must change
	}{
		{"romulan", []int{40}},
		{"hooman", []int{1, 2, 3}},
		{"hoomlite", []int{9, 23, 35}},
	} {
		t.Run(c.id, func(t *testing.T) {
			s := modGame(t)
			enable(t, s, c.id)
			before := readTW(t, s, "FERRENGI.DAT")
			nightly(t, s)
			after := readTW(t, s, "FERRENGI.DAT")
			for _, n := range c.records {
				if bytes.Equal(before.b[n*70:n*70+70], after.b[n*70:n*70+70]) {
					t.Errorf("Ferrengi %d unchanged", n)
				}
			}
			for n := 1; n <= 40; n++ {
				r := after.b[n*70:]
				if r[0] > 0 && r[0] < 26 {
					t.Logf("%2d %-25q sector %4d fighters %5d mode %d", n, r[1:1+r[0]],
						after.int(n*70+52), after.int(n*70+54), after.int(n*70+68))
				}
			}
		})
	}
}
