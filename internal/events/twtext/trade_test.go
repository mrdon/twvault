package twtext

import (
	"bufio"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
)

var update = flag.Bool("update", false, "rewrite the .want files from what the decoder makes")

// turns reads a captured session's turns: a JSON line each, the
// seq, keys and text of turn events from a real 1.03d stream.
func turns(t *testing.T, name string) []*events.Turn {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []*events.Turn
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var tr events.Turn
		if err := json.Unmarshal(sc.Bytes(), &tr); err != nil {
			t.Fatal(err)
		}
		out = append(out, &tr)
	}
	return out
}

// decodeSession runs a captured session through the decoder and returns
// the events of the given types, a JSON line each with the turn's seq.
func decodeSession(t *testing.T, name string, types ...string) string {
	t.Helper()
	d := &Decoder{}
	var b strings.Builder
	for _, tr := range turns(t, name) {
		for _, e := range d.Turn(tr) {
			j, _ := json.Marshal(e)
			var m map[string]any
			json.Unmarshal(j, &m)
			delete(m, "v")
			delete(m, "t")
			delete(m, "source")
			typ := typeName(e)
			if !contains(types, typ) {
				continue
			}
			m["type"], m["seq"] = typ, tr.Seq
			j, _ = json.Marshal(m)
			b.Write(j)
			b.WriteByte('\n')
		}
	}
	return b.String()
}

func typeName(e events.Semantic) string {
	switch e.(type) {
	case *events.Trade:
		return events.TypeTrade
	case *events.Notice:
		return events.TypeNotice
	case *events.Msg:
		return events.TypeMsg
	case *events.Port:
		return events.TypePort
	case *events.Sector:
		return events.TypeSector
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
	case *events.Treasury:
		return events.TypeTreasury
	case *events.News:
		return events.TypeNews
	case *events.Rankings:
		return events.TypeRankings
	case *events.Explored:
		return events.TypeExplored
	case *events.Avoids:
		return events.TypeAvoids
	case *events.DeployedList:
		return events.TypeDeployed
	}
	return events.TypeStatus
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// golden compares got with testdata/name, or rewrites it with -update.
// The .want files were checked by hand against the session's text.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != got {
		t.Errorf("%s differs:\n got:\n%s\nwant:\n%s", name, got, want)
	}
}

// A 1.03d session trading at two ports: buying and selling, haggling
// that worked, that angered the port, that it refused, final offers,
// amounts it refused, a product skipped, and two products in one dock.
func TestTrades(t *testing.T) {
	golden(t, "103d_trades.want", decodeSession(t, "103d_trades.jsonl", events.TypeTrade))
}

// Danger and failures from 1.03d sessions: fighters attacking the
// player, the player destroying a parked ship, its escape pod leaving,
// the victim's mail about it at the next login, and running out of turns.
func TestNotices(t *testing.T) {
	var got string
	for _, f := range []string{"103d_combat.jsonl", "103d_destroyed_mail.jsonl", "103d_no_turns.jsonl"} {
		got += decodeSession(t, f, events.TypeNotice)
	}
	golden(t, "103d_notices.want", got)
}

// QA D4, from a session captured for it (December 2026): selling 50
// Organics, the player typed "37", paused past the echo hold (the stream
// cut "37" as a turn of its own), then "35" and Enter. Nothing settles
// on the part answer; the counter is 3,735, and the port's next offer
// keeps the quantity (103d_haggle_slow.want: offer seq 10, counter
// 3,735, quantity 50; the sale at seq 12 for 3,498).
func TestTradePartAnswer(t *testing.T) {
	got := decodeSession(t, "103d_haggle_slow.jsonl", events.TypeTrade)
	golden(t, "103d_haggle_slow.want", got)
	if strings.Contains(got, `"seq":9`) {
		t.Errorf("the part answer settled something:\n%s", got)
	}
}
