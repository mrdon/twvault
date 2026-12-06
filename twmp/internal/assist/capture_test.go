package assist_test

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// captured decodes a captured 1.03d session's turns with the text
// decoder and returns its notices of the given kinds, as the stream
// would carry them.
func captured(t *testing.T, name string, kinds ...string) []map[string]any {
	t.Helper()
	f, err := os.Open("../../../internal/events/twtext/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := &twtext.Decoder{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	var out []map[string]any
	for sc.Scan() {
		var tr events.Turn
		if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		tr.Prompt.Kind = events.ClassifyPrompt(tr.Prompt.Line)
		for _, e := range d.Turn(&tr) {
			n, ok := e.(*events.Notice)
			if !ok || !slices.Contains(kinds, n.Kind) {
				continue
			}
			n.Type = events.TypeNotice
			b, _ := json.Marshal(n)
			var m map[string]any
			json.Unmarshal(b, &m)
			out = append(out, m)
		}
	}
	return out
}

// QA's death from its capture: 450 to 936, mines destroy the ship, the
// pod is back in 450. 936 is the hazard; no errand runs again.
func TestCapturedDeathIn936(t *testing.T) {
	notices := captured(t, "103d_mines_pod.jsonl", "mine_hit", "ship_destroyed")
	if len(notices) < 2 {
		t.Fatalf("capture gave %v", notices)
	}
	c := play(t, &memStore{}, func(g *fakeGame) {
		g.here = 450
		g.warps[450], g.warps[332], g.warps[936] = []int{332, 936}, []int{450}, []int{450}
		g.deadly, g.death = map[int]bool{936: true}, notices[:2] // the first death
	})
	c.g.reveal(332)
	v := c.run(t, "G", "936")
	if v.Note != "Your ship was destroyed in sector 936." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	r := rows(t, c.run(t, "Z"))
	if len(r) != 1 || r[0][:4] != "936\t" {
		t.Fatalf("hazards %q", r)
	}
	c.g.forget()
	if v := c.run(t, "G", "936"); v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
}
