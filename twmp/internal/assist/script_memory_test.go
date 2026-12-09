package assist_test

import (
	"runtime"
	"strings"
	"testing"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// A script can't take the server's memory: a value too big to build
// ends the run with a note, and the process hardly grows.
func TestScriptMemoryBombs(t *testing.T) {
	for name, body := range map[string]string{
		"list":       "    x = [0] * (1 << 29)\n",
		"string":     "    s = \"x\" * (1 << 29)\n    s = s + s\n",
		"doubling":   "    s = \"x\"\n    for i in range(64):\n        s = s + s\n",
		"range":      "    x = list(range(1 << 30))\n",
		"comprehend": "    d = {i: str(i) for i in range(1 << 30)}\n",
		"join":       "    x = \",\".join([\"xxxxxxxxxx\"] * (1 << 26))\n",
		"keep":       "    k = []\n    while True:\n        k.append(sector(1))\n",
		"top level":  "    pass\nx = [0] * (1 << 29)\n",
	} {
		t.Run(name, func(t *testing.T) {
			src := "meta = {\"name\": \"Bomb\"}\ndef main(a):\n" + body
			var before, after runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			c := playWith(t, assist.Options{Scripts: scripts(src)})
			v := c.runID(t, "script:1", "0")
			runtime.ReadMemStats(&after)
			if v.NoteKind != assist.NoteFailed || !strings.Contains(v.Note, "too much memory") && !strings.Contains(v.Note, "ran too long") {
				t.Fatalf("note %q", v.Note)
			}
			// TotalAlloc counts every byte allocated meanwhile, freed or not.
			if grew := after.TotalAlloc - before.TotalAlloc; grew > 256<<20 {
				t.Fatalf("allocated %d MB", grew>>20)
			}
			t.Logf("%s: %q, allocated %d MB", name, v.Note, (after.TotalAlloc-before.TotalAlloc)>>20)
		})
	}
}
