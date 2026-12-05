package twtext

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// gameIn returns the game events decoding the capture gives.
func gameIn(t *testing.T, name string) []*events.Game {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := &Decoder{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	var out []*events.Game
	for sc.Scan() {
		var tr events.Turn
		if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		tr.Prompt.Kind = events.ClassifyPrompt(tr.Prompt.Line)
		for _, e := range d.Turn(&tr) {
			if g, ok := e.(*events.Game); ok {
				out = append(out, g)
			}
		}
	}
	return out
}

// The game status (V) of a registered 1.03d whose sysop shows where the
// StarDock is, and of an unregistered one that does not.
func TestGameStatus(t *testing.T) {
	gs := gameIn(t, "103d_game_status.jsonl")
	if len(gs) != 1 {
		t.Fatalf("%d game events, want 1", len(gs))
	}
	p := events.Ptr[int]
	want := events.Game{TurnsPerDay: p(60), InitialFighters: p(30), InitialCredits: p(300),
		InitialHolds: p(20), InactiveDays: p(21), MaxPlayers: p(150), Sectors: p(1000), Ports: p(400),
		Planets: p(150), MaxPlanetsSector: p(5), MaxCorpMembers: p(5), Stardock: p(123),
		Registered: events.Ptr(true), DaysRunning: p(0), PhotonWave: p(0)}
	if gs[0].Source != events.SourceText {
		t.Errorf("source %q", gs[0].Source)
	}
	got := *gs[0]
	got.L2 = events.L2{}
	if !reflect.DeepEqual(got, want) {
		g, _ := json.Marshal(got)
		t.Errorf("registered: %s", g)
	}

	gs = gameIn(t, "103d_game_status_unreg.jsonl")
	if len(gs) != 1 {
		t.Fatalf("unregistered: %d game events, want 1", len(gs))
	}
	if g := gs[0]; g.Stardock != nil || g.Registered == nil || *g.Registered || g.Sectors == nil || *g.Sectors != 1000 {
		t.Errorf("unregistered: %+v", g)
	}
}
