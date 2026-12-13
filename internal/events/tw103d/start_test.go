package tw103d

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

// The status the decoder sends by the first command prompt, from the
// game's own reads of the player's records, is what the info display
// (I) then shows, so a helper needs no I. Captured with --events-raw on
// a scratch universe (testdata/103d_start_*.jsonl: the turns, and the
// reads and writes of TWDATA.DAT, SHIPFILE.DAT and SHIPSTAT.DAT):
//
//   - new: a new trader christens a ship; I; buys a fighter at Sol; I.
//   - bought: the same trader back, patched beforehand to 100,000
//     credits, 147 experience and alignment -5 (an evil rank, Robber);
//     I; buys holds, shields and fighters; I.
func TestStartStatusMatchesInfo(t *testing.T) {
	for _, c := range []struct {
		file  string
		infos int // I displays in the capture
	}{{"103d_start_new.jsonl", 2}, {"103d_start_bought.jsonl", 2}} {
		t.Run(c.file, func(t *testing.T) {
			d := New("Tester")
			var file *events.Status // the latest file status
			infos, prompted := 0, false
			for _, ln := range rawCapture(t, c.file) {
				if ln.Type != events.TypeTurn {
					data, err := hex.DecodeString(ln.Data)
					if err != nil {
						t.Fatal(err)
					}
					d.File(events.FileOp{Write: ln.Type == events.TypeWrite, Name: ln.File, Off: ln.Off, Data: data})
					continue
				}
				tr := &events.Turn{Seq: ln.Seq, Keys: ln.Keys, Text: ln.Text, Prompt: ln.Prompt}
				var text *events.Status
				for _, e := range d.Turn(tr) {
					if s, ok := e.(*events.Status); ok && s.Source == events.SourceFile {
						file = s
					} else if ok && s.Rank != "" {
						text = s // an info display
					}
				}
				if !prompted && tr.Prompt.Kind == events.PromptCommand {
					prompted = true
					if file == nil || file.Ship == "" || file.Gear == nil || file.ShipLimits == nil {
						t.Fatalf("first command prompt (seq %d): status %+v", tr.Seq, file)
					}
				}
				if text != nil {
					infos++
					sameAsShown(t, tr.Seq, file, text)
				}
			}
			if infos != c.infos {
				t.Errorf("%d info displays, want %d", infos, c.infos)
			}
		})
	}
}

// sameAsShown checks every field the info display showed against the
// file status.
func sameAsShown(t *testing.T, seq int64, file, shown *events.Status) {
	t.Helper()
	if file == nil {
		t.Fatalf("seq %d: no file status", seq)
	}
	got, want := map[string]any{}, map[string]any{}
	for v, m := range map[*events.Status]map[string]any{file: got, shown: want} {
		b, _ := json.Marshal(v)
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
	}
	for k, w := range want {
		if k == "source" || k == "v" || k == "type" || k == "seq" || k == "t" {
			continue
		}
		if !reflect.DeepEqual(got[k], w) {
			t.Errorf("seq %d: %s = %v, the info display showed %v", seq, k, got[k], w)
		}
	}
	if file.Rank == "" || file.Ship == "" || file.ShipType == "" {
		t.Errorf("seq %d: rank %q ship %q type %q", seq, file.Rank, file.Ship, file.ShipType)
	}
}

// rawLine is a line of a raw capture: a turn, or a file read or write.
type rawLine struct {
	Type   string        `json:"type"`
	Seq    int64         `json:"seq"`
	Keys   string        `json:"keys"`
	Text   string        `json:"text"`
	Prompt events.Prompt `json:"prompt"`
	File   string        `json:"file"`
	Off    int64         `json:"off"`
	Data   string        `json:"data"`
}

func rawCapture(t *testing.T, name string) []rawLine {
	t.Helper()
	f, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []rawLine
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var l rawLine
		if err := json.Unmarshal(sc.Bytes(), &l); err != nil {
			t.Fatal(err)
		}
		out = append(out, l)
	}
	return out
}
