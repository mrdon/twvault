package twtext

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// A destroyed ship's notices name the sector it died in, not the one the
// escape pod landed in (displayed in the same turn): mines in 986 next
// to 208, a pod back in 208 and then destroyed by the same mines (its
// sector the one warped into, past the avoided-sector warning); the
// same in 936 next to 450, where the game named no avoided sector (helper
// QA's screen, December 2026, split into the turns it was typed in);
// a Ferrengi's parting shot while fleeing in 648; an escape pod's
// retreat that failed.
func TestWreckSector(t *testing.T) {
	for _, c := range []struct {
		file string
		want []string
	}{
		{"103d_mines_destroyed.jsonl", []string{"mine_hit 986", "ship_destroyed 986", "mine_hit 986", "ship_destroyed 986"}},
		// A pod moved next door by the sector typed at the command
		// prompt ("Warping to Sector 786"), from 756 (helper QA).
		{"103d_mines_pod_typed.jsonl", []string{"mine_hit 786", "ship_destroyed 786"}},
		{"103d_mines_pod.jsonl", []string{"mine_hit 936", "ship_destroyed 936", "mine_hit 936", "ship_destroyed 936"}},
		// A pod retreating from toll fighters it can't pay, shields gone.
		{"103d_pod_killed.jsonl", []string{"ship_destroyed -"}},
		{"103d_ferrengi_flee.jsonl", []string{"attacked 648", "ship_destroyed 648"}},
	} {
		got := wreckNotices(t, c.file)
		if fmt.Sprint(got) != fmt.Sprint(c.want) {
			t.Errorf("%s: notices %v, want %v", c.file, got, c.want)
		}
	}
}

// wreckNotices lists the file's mine_hit, attacked and ship_destroyed
// notices as "kind sector".
func wreckNotices(t *testing.T, name string) []string {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := &Decoder{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	var out []string
	for sc.Scan() {
		var tr events.Turn
		if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		tr.Prompt.Kind = events.ClassifyPrompt(tr.Prompt.Line)
		for _, e := range d.Turn(&tr) {
			n, ok := e.(*events.Notice)
			if !ok || (n.Kind != "mine_hit" && n.Kind != "attacked" && n.Kind != "ship_destroyed") {
				continue
			}
			s := "-"
			if n.Sector != nil {
				s = fmt.Sprint(*n.Sector)
			}
			out = append(out, n.Kind+" "+s)
		}
	}
	return out
}
