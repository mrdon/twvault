package fixes

import (
	"bytes"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/game"
)

// Each bug, played on stock 1.03d and then with the fixes: the stock
// game shows the bug, the fixed one doesn't. Both start from the
// browser's pre-made universe: the trader starts in sector 7 at a port,
// then goes by sector 1 to sector 4, whose port sells equipment
// (Jackpot, class 5), and on to sector 62, outside FedSpace.
func TestBugsInGame(t *testing.T) {
	if testing.Short() {
		t.Skip("plays 1.03d sessions")
	}
	for _, fixed := range []bool{false, true} {
		name := "stock"
		if fixed {
			name = "fixed"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			playBugs(t, fixed)
		})
	}
}

// newGame makes the browser's pre-made universe, with every fix if
// fixed, and logs in a new trader, Thief, so the game makes their
// records. It returns the game directory and Thief's sessions.
func newGame(t *testing.T, fixed bool) (string, func() *game.Session) {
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
	newSession := func() *game.Session {
		return &game.Session{Version: v, GameDir: dir, Caller: game.Caller{Name: "Thief", Node: 1}}
	}
	s := newSession()
	if _, err := s.ApplySeed(seed); err != nil {
		t.Fatal(err)
	}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	if fixed {
		if err := Apply(dir, IDs()); err != nil {
			t.Fatal(err)
		}
	}
	start(t, newSession()).quit()
	return dir, newSession
}

func playBugs(t *testing.T, fixed bool) {
	dir, newSession := newGame(t, fixed)

	// Make them an evil thief at the Jackpot port, with colonists
	// aboard, room for a few lucky steals before the bust, and a
	// Genesis torpedo, by patching TWDATA.DAT and
	// SHIPFILE.DAT between sessions (as a sysop's editor would).
	rec := playerRecord(t, dir, "Thief")
	setWords(t, filepath.Join(dir, "TWDATA.DAT"), rec*126, map[int]int{
		88: 500, 92: 7, 96: 250, 98: 0, 100: 0, 102: 0, 108: 10, 116: -500,
	})
	setWords(t, filepath.Join(dir, "SHIPFILE.DAT"), rec*115, map[int]int{91: 1})

	d := start(t, newSession())

	// Negatives, typed as a Real: stock takes a negative embezzlement
	// as leaving; fixed, -5000 is 5,000, more than the port has.
	d.send("p")
	d.send("r")
	d.send("\r")
	d.send("r")
	out := d.send("-5000\r")
	want := "Maybe some other day"
	if fixed {
		want = "aren't that many credits"
	}
	if !strings.Contains(out, want) {
		t.Errorf("embezzling -5000 (fixed=%v):\n%s", fixed, out)
	}
	d.send("1\r")
	if out := d.send("4\r"); !strings.Contains(out, "Jackpot") {
		t.Fatalf("didn't reach sector 4:\n%s", out)
	}

	// Holds bug: steal 365 equipment and get busted (the first try
	// is, fixed or not): 365*90 wraps to -32,686, a fine of -32.
	// Fixed, it is 32,850, and the prompt still takes three digits.
	want = "fines you -32 Cargo Holds"
	if fixed {
		want = "fines you 32 Cargo Holds"
	}
	if out := d.steal("365\r"); !echoed(out, "365") || !strings.Contains(out, want) {
		t.Errorf("stealing 365 equipment (fixed=%v), want %q:\n%s", fixed, want, out)
	}

	// Colonist megaholds: the bust left the colonists aboard.
	info := d.send("i")
	if got := strings.Contains(info, "Colonists=10"); got == fixed {
		t.Errorf("colonists after the bust (fixed=%v):\n%s", fixed, info)
	}

	// Corporate megaholds: (A) on a planet's menu takes everything.
	d.send("62\r")
	d.send("u")
	d.send("y")
	d.send("Rocky\r")
	if out := d.send("l"); !strings.Contains(out, "Planet command") {
		t.Fatalf("didn't land:\n%s", out)
	}
	if got := strings.Contains(d.send("a"), "<Take all>"); got == fixed {
		t.Errorf("(A) Take all ran: %v, fixed %v", got, fixed)
	}
	d.send("l")

	// Negatives, typed as an integer: stock refuses a negative deployment itself, which shows
	// the number came through negative; fixed, -5 deploys 5.
	d.send("f")
	out = d.send("-5\r")
	if fixed {
		if !strings.Contains(out, "(D)efensive") {
			t.Errorf("-5 fighters didn't deploy:\n%s", out)
		}
		d.send("d")
	} else if !strings.Contains(out, "Positive numbers only") {
		t.Errorf("stock game took -5 fighters:\n%s", out)
	}
	d.quit()

	// Port report crash: a new call, so nothing has set the trader's
	// cargo Reals yet, then the computer's interrogation mode (entered
	// with bytes 200-205) and its port report. Stock halts on the
	// first port (Runtime error 207); fixed, it lists all 1,000 sectors.
	d = start(t, newSession())
	d.send("c")
	if out := d.send(string([]byte{200, 201, 202, 203, 204, 205})); lastLine(out) != ":" {
		t.Fatalf("no interrogation prompt:\n%s", out)
	}
	out = d.send("r")
	if !fixed {
		var exit *game.ExitError
		if err := <-d.done; !errors.As(err, &exit) || exit.Code != 207 {
			t.Errorf("stock port report: %v, want exit code 207:\n%s", err, out)
		}
		return
	}
	if !regexp.MustCompile(`(?m)^1000 `).MatchString(out) || strings.Contains(out, "Runtime error") {
		t.Errorf("fixed port report didn't finish:\n%s", out)
	}
	d.send("q")
	d.send("q")
	d.quit()
}

// door drives one session by its screen text.
type door struct {
	t    *testing.T
	in   *dos.Input
	out  *screen
	done chan error
	seen int
}

type screen struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *screen) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *screen) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

var ansiRE = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// start runs the session and answers the login questions (a new trader
// named, its ship christened) up to the command prompt.
func start(t *testing.T, s *game.Session) *door {
	t.Helper()
	d := &door{t: t, in: dos.NewInput(), out: &screen{}, done: make(chan error, 1)}
	s.In, s.Out = d.in, d.out
	go func() { d.done <- s.Run() }()
	t.Cleanup(func() { d.in.Close() })
	text := d.wait()
	for i := 0; ; i++ {
		if i == 30 {
			t.Fatalf("login never reached the command prompt:\n%s", text)
		}
		last := lastLine(text)
		var keys string
		switch {
		case strings.HasPrefix(last, "Command ["):
			return d
		case strings.Contains(last, "[Pause]"):
			keys = "\r"
		case strings.Contains(last, "(B)BS Name"):
			keys = "b"
		case strings.Contains(last, "name your ship"):
			keys = "Sneak\r"
		case strings.Contains(last, "is what you want"):
			keys = "y"
		case strings.Contains(last, "Display Menu?"):
			keys = "n"
		default:
			t.Fatalf("no answer for %q:\n%s", last, text)
		}
		text = d.send(keys)
	}
}

// send types keys and returns what the game showed until it went quiet.
func (d *door) send(keys string) string {
	d.t.Helper()
	for _, k := range []byte(keys) {
		d.in.Write([]byte{k})
		time.Sleep(20 * time.Millisecond)
	}
	return d.wait()
}

// wait returns what the game shows until it waits at a prompt: quiet,
// with the last line ending as prompts do. Quiet alone isn't enough; the
// game pauses for effect mid-sentence ("loading the cargo and...").
func (d *door) wait() string {
	d.t.Helper()
	last, still := d.out.String(), 0
	for deadline := time.Now().Add(2 * time.Minute); ; {
		if time.Now().After(deadline) {
			d.t.Fatalf("the game never stopped at a prompt:\n%s", ansiRE.ReplaceAllString(last[d.seen:], ""))
		}
		ended := false
		select {
		case err := <-d.done:
			d.done <- err
			ended = true
		case <-time.After(100 * time.Millisecond):
		}
		if s := d.out.String(); s != last {
			last, still = s, 0
			continue
		}
		still++
		fresh := ansiRE.ReplaceAllString(last[d.seen:], "")
		l := lastLine(fresh)
		if ended || still >= 5 && l != "" && strings.ContainsAny(l[len(l)-1:], "?]):") {
			d.seen = len(last)
			return fresh
		}
	}
}

// steal tries to steal equipment at the port, typing amount at the
// "How many holds" prompt.
func (d *door) steal(amount string) string {
	d.t.Helper()
	d.send("p")
	d.send("r")
	if out := d.send("\r"); !strings.Contains(out, "(S)teal") {
		d.t.Fatalf("no thievery menu:\n%s", out)
	}
	d.send("s")
	if out := d.send("3"); !strings.Contains(out, "to swipe?") {
		d.t.Fatalf("no steal prompt:\n%s", out)
	}
	return d.send(amount)
}

func (d *door) quit() {
	d.t.Helper()
	d.send("q")
	d.send("y")
	select {
	case err := <-d.done:
		if err != nil {
			d.t.Fatal(err)
		}
	case <-time.After(time.Minute):
		d.t.Fatal("the game didn't end")
	}
}

// echoed reports whether the game echoed count as what it read at a
// prompt: the line its reply starts with.
func echoed(out, count string) bool {
	return regexp.MustCompile(`(?m)^` + count + `\r?$`).MatchString(out)
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimRight(s, " \r\n"), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// playerRecord finds the trader's record number in TWDATA.DAT.
func playerRecord(t *testing.T, dir, name string) int {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "TWDATA.DAT"))
	if err != nil {
		t.Fatal(err)
	}
	for n := 1; n < 150; n++ {
		r := b[n*126:]
		if r[0] == byte(len(name)) && string(r[1:1+len(name)]) == name {
			return n
		}
	}
	t.Fatalf("no record for %s", name)
	return 0
}

func setWords(t *testing.T, path string, rec int, words map[int]int) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for off, v := range words {
		binary.LittleEndian.PutUint16(b[rec+off:], uint16(int16(v)))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
