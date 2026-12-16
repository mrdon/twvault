package twtext

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// Logging in again the day the trader self-destructed (captured on the
// emulator, December 2026): the game retells the death, says how long
// the trader is kept out and exits. One locked_out notice with the
// days; the retold death is not a ship lost now.
func TestLockedOut(t *testing.T) {
	f, err := os.Open(filepath.Join("testdata", "103d_locked_out.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := &Decoder{}
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	var got []*events.Notice
	for sc.Scan() {
		var tr events.Turn
		if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		for _, e := range d.Turn(&tr) {
			if n, ok := e.(*events.Notice); ok {
				got = append(got, n)
			}
		}
	}
	if len(got) != 1 || got[0].Kind != "locked_out" || got[0].Count == nil || *got[0].Count != 2 ||
		got[0].Text != "You must wait for 2 day(s) to get back in." {
		for _, n := range got {
			t.Logf("%+v", *n)
		}
		t.Fatalf("got %d notices, want one locked_out of 2 days", len(got))
	}
}
