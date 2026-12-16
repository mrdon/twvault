package ending

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite testdata's golden files")

// cases are the endings kept stable by golden files. The ten victories
// and "defeat" were checked byte for byte against the approved
// JavaScript prototype (dist/victory) when the files were made.
func cases() map[string]*Stream {
	out := map[string]*Stream{}
	for _, align := range []string{"good", "evil"} {
		for _, win := range []string{"area", "bases", "capitals", "money", "experience", "time"} {
			name := map[string]string{"good": "fed-", "evil": "ug-"}[align] + win
			out[name] = Victory(Sample(win, align))
		}
	}
	out["defeat"] = Defeat(sampleRival(), "Zed")

	none := sampleRival()
	none.How, none.Winner, none.Rival = "end_date", "", false
	none.Day = 30
	out["defeat-nobody"] = Defeat(none, "Zed")

	settled := Sample("area", "evil")
	settled.How, settled.Day = "end_date", 30
	settled.Traders[0].Pct = 68
	out["victory-end-date"] = Victory(settled)

	late := sampleRival()
	late.Days = 0
	out["defeat-late-joiner"] = Defeat(late, "Newcomer")

	long := Sample("experience", "good")
	long.Game = "The Very Long Name Of A Kessel Run Game With Friends"
	long.Traders[0].Name = "Captain Zedediah Longname-Smythe III"
	long.Traders[0].Ship = "Imperial StarShip of the Line, Mark II"
	long.Winner = long.Traders[0].Name
	long.Traders[1].Name = "Baron Bob the Unreasonably Named"
	long.Target.Label = "Most experience points of anyone"
	out["victory-long-names"] = Victory(long)

	odd := Sample("bases", "evil")
	odd.Target = Target{Win: "bases", Label: "Planet bases", Desc: "1 planet with a level 5 citadel", Hold: "held 1 day", Amount: 1, Level: 5, HoldDays: 1}
	odd.Traders = odd.Traders[:1]
	out["victory-one-base"] = Victory(odd)

	unknown := Sample("cosmic", "good")
	out["victory-unknown-win"] = Victory(unknown)
	return out
}

type summary struct {
	Duration int            `json:"duration"`
	Chunks   int            `json:"chunks"`
	Marks    map[string]int `json:"marks"`
}

func TestGolden(t *testing.T) {
	for name, s := range cases() {
		ans := s.Bytes()
		m := s.Pace(Baud)
		sum, _ := json.MarshalIndent(summary{m.Duration, len(m.Chunks), m.Marks}, "", "  ")
		sum = append(sum, '\n')
		base := filepath.Join("testdata", name)
		if *update {
			if err := os.MkdirAll("testdata", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(base+".ans", ans, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(base+".json", sum, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		wantAns, err := os.ReadFile(base + ".ans")
		if err != nil {
			t.Fatalf("%s: %v (run with -update)", name, err)
		}
		wantSum, _ := os.ReadFile(base + ".json")
		if !bytes.Equal(ans, wantAns) {
			t.Errorf("%s: bytes differ from %s.ans", name, base)
		}
		if !bytes.Equal(sum, wantSum) {
			t.Errorf("%s: summary %s, want %s", name, sum, wantSum)
		}
	}
}

var csi = regexp.MustCompile(`^\x1b\[([0-9;]*)([A-Za-z])`)

// TestStaysOnScreen plays each ending's bytes as a cursor would, and
// checks nothing is written past column 80, below row 25, or in the
// corner cell that scrolls the screen.
func TestStaysOnScreen(t *testing.T) {
	for name, s := range cases() {
		b := s.Bytes()
		row, col := 1, 1
		for i := 0; i < len(b); {
			if m := csi.FindSubmatch(b[i:]); m != nil {
				if string(m[2]) == "H" {
					p := strings.Split(string(m[1]), ";")
					row, _ = strconv.Atoi(p[0])
					col, _ = strconv.Atoi(p[1])
				}
				i += len(m[0])
				continue
			}
			if col > 80 || row > 25 || row < 1 || col < 1 || (row == 25 && col == 80) {
				t.Errorf("%s: writes at row %d col %d (byte %d)", name, row, col, i)
				break
			}
			col++
			i++
		}
	}
}

func TestMovieJSON(t *testing.T) {
	m := Victory(Sample("bases", "good")).Pace(Baud)
	if m.Marks["final"] == 0 || !m.Chunks[m.Marks["final"]-2].Wait {
		t.Errorf("final mark %d should follow a wait and its wipe", m.Marks["final"])
	}
	j, err := json.Marshal(m.Chunks[0])
	if err != nil || !strings.HasPrefix(string(j), `{"t":0,"d":"`) {
		t.Errorf("chunk JSON %s %v", j, err)
	}
}
