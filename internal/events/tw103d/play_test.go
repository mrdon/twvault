package tw103d

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
)

// play is a real 1.03d session in a new universe, driven through the
// event stream and its input channel, as a helper would.
type play struct {
	t     *testing.T
	log   *events.Log
	lines chan []byte
	done  chan error
	tail  []string // the last lines read, to show on failure
	id    int

	prompt events.Prompt // of the last turn
	inTurn bool          // a turn was read, its turn_end not yet

	sectors map[int]*events.Sector // every sector displayed
}

// newPlay installs 1.03d in a scratch directory, patches in the fixes
// (internal/tw103d/fixes IDs) given, starts a session as user, and
// plays the new trader's login to the command prompt.
func newPlay(t *testing.T, user string, patches ...string) *play {
	t.Helper()
	if testing.Short() {
		t.Skip("creates a 1.03d universe and plays it")
	}
	v, _ := game.Lookup("1.03d")
	dirs := game.Dirs{Data: t.TempDir()}
	if err := dirs.Install(v, func(string) {}); err != nil {
		t.Fatal(err)
	}
	s := &game.Session{Version: v, GameDir: dirs.GameDir(v), Caller: game.Caller{Name: user, Node: 1}}
	if err := s.Prepare(func(string) {}); err != nil {
		t.Fatal(err)
	}
	if err := fixes.Apply(s.GameDir, patches); err != nil {
		t.Fatal(err)
	}
	pr, pw := io.Pipe()
	s.Out, s.In = io.Discard, dos.NewInput()
	s.Events = events.New(pw, events.Options{})
	p := &play{t: t, log: s.Events, lines: make(chan []byte, 1024), done: make(chan error, 1),
		sectors: map[int]*events.Sector{}}
	go func() {
		sc := bufio.NewScanner(pr)
		sc.Buffer(nil, 4<<20)
		for sc.Scan() {
			p.lines <- append([]byte(nil), sc.Bytes()...)
		}
		close(p.lines)
	}()
	go func() { p.done <- s.Run(); s.Events.Close(); pw.Close() }()
	t.Cleanup(func() {
		s.In.Close()
		select {
		case <-p.done:
		case <-time.After(time.Minute):
		}
	})
	p.login()
	return p
}

// next returns the next line of the stream as a map, failing the test
// if none comes in time (CI runs every package at once, slowly).
func (p *play) next() map[string]any {
	p.t.Helper()
	select {
	case l, ok := <-p.lines:
		if !ok {
			p.fatal("the stream ended")
		}
		var m map[string]any
		if err := json.Unmarshal(l, &m); err != nil {
			p.fatal(fmt.Sprintf("bad line %q", l))
		}
		s := string(l)
		switch m["type"] {
		case events.TypeSector:
			var sec events.Sector
			json.Unmarshal(l, &sec)
			p.sectors[sec.Sector] = &sec
		case events.TypeTurnEnd:
			p.inTurn = false
		case events.TypeTurn:
			p.inTurn = true
		}
		if m["type"] == events.TypeTurn {
			text, _ := m["text"].(string)
			if len(text) > 300 {
				text = text[len(text)-300:]
			}
			s = fmt.Sprintf("turn %v keys=%q prompt=%v\n%s", m["seq"], m["keys"], m["prompt"], text)
			pm := m["prompt"].(map[string]any)
			p.prompt = events.Prompt{Kind: pm["kind"].(string), Line: pm["line"].(string)}
		}
		p.tail = append(p.tail, s)
		if len(p.tail) > 60 {
			p.tail = p.tail[1:]
		}
		return m
	case <-time.After(5 * time.Minute):
		p.fatal("no event for 5 minutes")
	}
	return nil
}

func (p *play) fatal(msg string) {
	p.t.Helper()
	p.t.Fatalf("%s; the stream ended:\n%s", msg, strings.Join(p.tail, "\n"))
}

// untilTurnEnd reads to the next turn_end, returning what came before.
func (p *play) untilTurnEnd() []map[string]any {
	p.t.Helper()
	var out []map[string]any
	for {
		m := p.next()
		if m["type"] == events.TypeTurnEnd {
			return out
		}
		out = append(out, m)
	}
}

// send types keys at the prompt the game waits at and reads to the end
// of the turn they lead to.
func (p *play) send(keys string) []map[string]any {
	p.t.Helper()
	p.id++
	line, _ := json.Marshal(events.Send{Type: events.TypeSend, ID: fmt.Sprint("s", p.id), Keys: keys})
	p.log.Command(line)
	return p.untilTurnEnd()
}

// login answers the new trader's questions up to the command prompt.
func (p *play) login() {
	p.t.Helper()
	p.untilTurnEnd()
	for p.prompt.Kind != events.PromptCommand {
		switch p.prompt.Kind {
		case events.PromptPause:
			p.send("\r")
		case events.PromptMenu:
			p.send("b") // the BBS name
		case events.PromptText:
			p.send("Hauler\r")
		case events.PromptYesNo:
			p.send("y")
		default:
			p.fatal("a login prompt the test does not know")
		}
	}
}

// do runs a named action and returns its done event. The game then
// waits, with nothing pending, at the prompt the action ended at.
func (p *play) do(action string, args map[string]any) map[string]any {
	p.t.Helper()
	p.id++
	if args == nil {
		args = map[string]any{}
	}
	args["type"], args["id"], args["action"] = events.TypeDo, fmt.Sprint("d", p.id), action
	line, _ := json.Marshal(args)
	p.log.Command(line)
	for {
		m := p.next()
		switch m["type"] {
		case events.TypeError:
			p.fatal(fmt.Sprintf("%s rejected: %v", action, m["error"]))
		case events.TypeDone:
			if m["id"] == args["id"] {
				// A done in a turn comes before its turn_end.
				if p.inTurn {
					p.untilTurnEnd()
				}
				return m
			}
		}
	}
}
