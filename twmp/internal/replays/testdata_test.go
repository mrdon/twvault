package replays

import (
	"bufio"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
)

// captures are real 1.03d sessions (the turns a player saw) kept by
// twvault's text decoder tests. TestWriteCaptureEvents turns them into
// event streams in testdata/, through the real decoder, so tagging is
// tested on what a session's stream holds. Run with TWMP_WRITE_TESTDATA=1
// after a decoder change.
var captures = []string{"103d_combat", "103d_destroyed_mail", "103d_port_destroyed",
	"103d_mines_attack", "103d_fed_deploy", "103d_capture_steal", "103d_hardware_planet",
	"103d_trades", "103d_reward", "103d_port_crimes", "103d_fighters_attack"}

func TestWriteCaptureEvents(t *testing.T) {
	if os.Getenv("TWMP_WRITE_TESTDATA") == "" {
		t.Skip("set TWMP_WRITE_TESTDATA=1 to rewrite testdata from twvault's captures")
	}
	for _, name := range captures {
		f, err := os.Open(filepath.Join("../../../internal/events/twtext/testdata", name+".jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		d := &twtext.Decoder{}
		sc := bufio.NewScanner(f)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			var tr events.Turn
			if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
				t.Fatal(err)
			}
			// Turn lines are cut to what tagging reads: their text is
			// in twvault's testdata already.
			line, _ := json.Marshal(map[string]any{"v": 1, "type": events.TypeTurn, "seq": tr.Seq})
			out.Write(append(line, '\n'))
			for _, e := range d.Turn(&tr) {
				j, _ := json.Marshal(e)
				var m map[string]any
				json.Unmarshal(j, &m)
				m["v"], m["seq"], m["type"], m["source"] = 1, tr.Seq, typeOf(e), "text"
				delete(m, "t")
				j, _ = json.Marshal(m)
				out.Write(append(j, '\n'))
			}
		}
		f.Close()
		if err := os.WriteFile(filepath.Join("testdata", name+".events.jsonl"), out.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func typeOf(e events.Semantic) string {
	switch e.(type) {
	case *events.Status:
		return events.TypeStatus
	case *events.Sector:
		return events.TypeSector
	case *events.Port:
		return events.TypePort
	case *events.Trade:
		return events.TypeTrade
	case *events.Msg:
		return events.TypeMsg
	case *events.Notice:
		return events.TypeNotice
	case *events.Confirm:
		return events.TypeConfirm
	case *events.PlanetInfo:
		return events.TypePlanet
	case *events.Deploy:
		return events.TypeDeploy
	case *events.Buy:
		return events.TypeBuy
	case *events.Scan:
		return events.TypeScan
	case *events.Combat:
		return events.TypeCombat
	case *events.Course:
		return events.TypeCourse
	case *events.Encounter:
		return events.TypeEncounter
	case *events.Bank:
		return events.TypeBank
	}
	return strings.ToLower("unknown")
}
