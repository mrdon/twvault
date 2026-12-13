package fixes

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/game"
)

// The single-step backport, played on 1.03d's pre-made universe, where
// the course from Sol to sector 500 is 1 > 3 > 577 > 97 > 500: 3 and
// 577 empty, 97 a port. Alert (Y) and Express (E) courses play the same
// on stock and patched; then Single step makes one hop on stock, and on
// patched asks at every sector but the destination.
func TestSingleStepInGame(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 1.03d sessions")
	}
	texts := map[bool]string{}
	for _, patched := range []bool{false, true} {
		t.Run(map[bool]string{false: "stock", true: "patched"}[patched], func(t *testing.T) {
			d := singleStepGame(t, patched)
			// Alert asks only at the port; Express doesn't ask.
			alert := flyCourse(t, d, 500, "y", func(int, int) string { return "\r" })
			if !slices.Equal(alert.path, []int{1, 3, 577, 97, 500}) || !slices.Equal(alert.asked, []int{97}) || !alert.command {
				t.Errorf("alert: %+v", alert)
			}
			express := flyCourse(t, d, 1, "e", nil)
			if len(express.asked) != 0 || express.at != 1 || !express.command {
				t.Errorf("express: %+v", express)
			}
			texts[patched] = alert.text + express.text
			if !patched {
				// Stock: one hop, then the Command prompt.
				single := flyCourse(t, d, 500, "s", nil)
				if single.at != 3 || len(single.asked) != 0 || !single.command {
					t.Errorf("stock single step: %+v", single)
				}
				d.quit()
				return
			}
			playSingleStep(t, d)
			d.quit()
		})
	}
	tl := regexp.MustCompile(`TL=\d\d:\d\d:\d\d`)
	if s, p := tl.ReplaceAllString(texts[false], ""), tl.ReplaceAllString(texts[true], ""); s != p {
		t.Errorf("alert and express differ:\nstock:\n%s\npatched:\n%s", s, p)
	}
}

// playSingleStep flies Single step courses on the patched game, at Sol.
func playSingleStep(t *testing.T, d *door) {
	// Every sector asks, the empty ones too, and N goes on; S at the
	// stop still scans; the destination arrives without asking.
	scanned := false
	c := flyCourse(t, d, 500, "s", func(at, n int) string {
		if n == 1 && !scanned {
			scanned = true
			return "s"
		}
		return "n"
	})
	if !slices.Equal(c.asked, []int{3, 3, 577, 97}) || c.at != 500 || !c.command {
		t.Errorf("single step: %+v", c)
	}
	if !strings.Contains(c.text, "Long Range Scan") {
		t.Errorf("S at the stop didn't scan:\n%s", c.text)
	}
	// Y stops where it is asked.
	c = flyCourse(t, d, 1, "s", func(at, n int) string { return map[bool]string{false: "n", true: "y"}[n == 2] })
	if len(c.asked) != 2 || c.at != c.asked[1] || c.at == 1 || !c.command {
		t.Errorf("single step, Y at the 2nd stop: %+v", c)
	}
	// Express chosen at a stop runs on to the destination.
	c = flyCourse(t, d, 500, "s", func(at, n int) string { return "e" })
	if len(c.asked) != 1 || c.at != 500 || !c.command {
		t.Errorf("single step, then express: %+v", c)
	}
}

type flown struct {
	path    []int  // the course plotted
	asked   []int  // the sectors "Stop in this sector" was asked at
	at      int    // the last sector entered
	command bool   // it ended at the Command prompt
	text    string // what the game showed
}

var (
	pathRE  = regexp.MustCompile(`The shortest path from sector \d+ to sector \d+ is:\s*\n([\d >]+)`)
	enterRE = regexp.MustCompile(`Auto Warping to sector (\d+)`)
)

// flyCourse moves to dest, answering the autopilot with mode and each
// "Stop in this sector" (the nth) with stop(sector, n). Express mode,
// asked after E at a stop, is answered Y.
func flyCourse(t *testing.T, d *door, dest int, mode string, stop func(at, n int) string) flown {
	t.Helper()
	var c flown
	d.send("m")
	out := d.send(strconv.Itoa(dest) + "\r")
	m := pathRE.FindStringSubmatch(out)
	if m == nil {
		t.Fatalf("no course to %d:\n%s", dest, out)
	}
	for _, s := range strings.Split(m[1], ">") {
		n, _ := strconv.Atoi(strings.TrimSpace(s))
		c.path = append(c.path, n)
	}
	out = d.send(mode)
	for c.text = out; ; c.text += out {
		for _, m := range enterRE.FindAllStringSubmatch(out, -1) {
			c.at, _ = strconv.Atoi(m[1])
		}
		last := lastLine(out)
		switch {
		case strings.HasPrefix(last, "Stop in this sector"):
			c.asked = append(c.asked, c.at)
			if stop == nil {
				t.Fatalf("asked at %d:\n%s", c.at, c.text)
			}
			out = d.send(stop(c.at, len(c.asked)))
		case strings.HasPrefix(last, "Engage Express mode?"):
			out = d.send("y")
		default:
			c.command = strings.HasPrefix(last, "Command [")
			return c
		}
	}
}

// singleStepGame starts a session on the browser's pre-made universe,
// with the bug fixes, as twmp makes a game, and the backport or not.
func singleStepGame(t *testing.T, patched bool) *door {
	v, _ := game.Lookup("1.03d")
	dirs := game.Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	dir := dirs.GameDir(v)
	seed, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "static", "seeds", v.SeedID()+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	session := func() *game.Session {
		return &game.Session{Version: v, GameDir: dir, Caller: game.Caller{Name: "Ann", Node: 1}}
	}
	if _, err := session().ApplySeed(seed); err != nil {
		t.Fatal(err)
	}
	if err := session().Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	ids := IDs()
	if patched {
		ids = append(ids, SingleStep)
	}
	if err := Apply(dir, ids); err != nil {
		t.Fatal(err)
	}
	return start(t, session())
}
