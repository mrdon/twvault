package replays

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// tagFile tags an event stream from testdata. The captures have no
// times, so each turn is taken to come a second after the last.
func tagFile(t *testing.T, name string) []Moment {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tg := NewTagger()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	var at time.Duration
	for sc.Scan() {
		if strings.Contains(sc.Text(), `"type":"turn"`) {
			at += time.Second
		}
		tg.Event(at, sc.Bytes())
	}
	return tg.Moments(at)
}

// Highlights tagged from real 1.03d sessions' events: combat, ships
// destroyed both ways, an escape pod, a port destroyed, mines, the
// Federation, planets, crimes, a reward, and no highlight for trades
// too small to matter. The golden file says what a player would read.
func TestTagCaptures(t *testing.T) {
	var got strings.Builder
	for _, name := range captures {
		fmt.Fprintf(&got, "# %s\n", name)
		for _, m := range tagFile(t, name+".events.jsonl") {
			fmt.Fprintf(&got, "%s seq=%d at=%v play=%v-%v value=%d: %s\n", m.Kind, m.Seq, m.At, m.Start, m.End, m.Value, m.Text)
			if m.Start > m.At || m.End < m.At || m.At-m.Start > ClimaxLead || m.End-m.At > Tail {
				t.Errorf("%s: bad span %v-%v for %v", name, m.Start, m.End, m.At)
			}
		}
	}
	golden := filepath.Join("testdata", "tags.want")
	if os.Getenv("TWMP_WRITE_TESTDATA") != "" {
		os.WriteFile(golden, []byte(got.String()), 0o644)
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("tags differ:\n got:\n%s\nwant:\n%s", got.String(), want)
	}
}

// A rank change is tagged once the rank was known before; a big trade
// is tagged, a small one isn't.
func TestTagRankAndTrade(t *testing.T) {
	tg := NewTagger()
	lines := []string{
		`{"v":1,"type":"turn","seq":1}`,
		`{"v":1,"type":"status","seq":1,"source":"file","rank":"Civilian"}`,
		`{"v":1,"type":"turn","seq":2}`,
		`{"v":1,"type":"trade","seq":2,"source":"text","step":"done","product":"equipment","side":"sell","quantity":20,"price":1500}`,
		`{"v":1,"type":"turn","seq":3}`,
		`{"v":1,"type":"trade","seq":3,"source":"text","step":"done","product":"fuel_ore","side":"buy","quantity":900,"price":21500}`,
		`{"v":1,"type":"status","seq":3,"source":"file","rank":"Private"}`,
	}
	for i, l := range lines {
		tg.Event(time.Duration(i)*time.Second, []byte(l))
	}
	ms := tg.Moments(10 * time.Second)
	var got []string
	for _, m := range ms {
		got = append(got, m.Kind+": "+m.Text)
	}
	want := []string{"trade: Bought 900 holds of fuel ore for 21,500 credits", "rank: Now a Private (was Civilian)"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got %q, want %q", got, want)
	}
}

// tagTimed tags an event stream from a real call on TW Kelvin, each
// line with its time on the game's clock ("ms\tline"). The player's
// handle is changed to Zed.
func tagTimed(t *testing.T, name string) []Moment {
	t.Helper()
	f, err := os.Open(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	tg := NewTagger()
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	var at time.Duration
	for sc.Scan() {
		ms, line, _ := strings.Cut(sc.Text(), "\t")
		n, err := strconv.Atoi(ms)
		if err != nil {
			t.Fatal(err)
		}
		at = time.Duration(n) * time.Millisecond
		tg.Event(at, []byte(line))
	}
	return tg.Moments(at + Tail)
}

// Real fights from a game on TW Kelvin. A helper's chase of Careful
// Carl across four sectors is one highlight, from the first shot to the
// kill, worth the experience it gave. Pirate Pete's kill is worth far
// more. Taking the Ferrengi's home planet, and Baron Bob's, is a capture
// that tells the fight for it, worth the fighters destroyed and the
// citadel, played from the warp into the planet's sector; claiming
// your own planet again is nothing.
func TestTagKelvinFights(t *testing.T) {
	var got strings.Builder
	for _, name := range []string{"kelvin_chase", "kelvin_ferrengal", "kelvin_bob_prime"} {
		fmt.Fprintf(&got, "# %s\n", name)
		for _, m := range tagTimed(t, name+".events.tsv") {
			if m.Kind == KindRank {
				continue
			}
			fmt.Fprintf(&got, "%s seq=%d at=%v play=%v-%v value=%d: %s\n", m.Kind, m.Seq, m.At, m.Start, m.End, m.Value, m.Text)
		}
	}
	golden := filepath.Join("testdata", "kelvin_fights.want")
	if os.Getenv("TWMP_WRITE_TESTDATA") != "" {
		os.WriteFile(golden, []byte(got.String()), 0o644)
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Errorf("tags differ:\n got:\n%s\nwant:\n%s", got.String(), want)
	}
}
