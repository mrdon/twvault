package news

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	_ "github.com/mrdon/twvault/internal/events/decoders" // 1.03d's decoder for the event stream
	"github.com/mrdon/twvault/internal/game"
)

// Bulletin is what the game shows every player, read in one visit.
type Bulletin struct {
	News     []events.News
	Rankings *events.Rankings // nil if the visit didn't get that far
}

// MaxVisit bounds a visit: logging in and listing the traders takes the
// game a few seconds.
const MaxVisit = 2 * time.Minute

// Visit logs into the game in dir as player and reads the Daily Journal
// shown at login, then lists the trader rankings from the computer, the
// way any player could. dir must be a throwaway copy: the visit is a
// real login, and nothing it does may count. It stops at anything else
// the game asks (a new trader's questions, say), with what it has.
//
// Only the news and rankings events are kept. They are what the game
// shows every player alike, so passing them on leaks nothing; the
// player's own mail and status, shown on the way, are dropped.
func Visit(ctx context.Context, v game.Version, dir, player string) (*Bulletin, error) {
	ctx, cancel := context.WithTimeout(ctx, MaxVisit)
	defer cancel()
	pr, pw := io.Pipe()
	s := &game.Session{Version: v, GameDir: dir, Caller: game.Caller{Name: player, Node: 1, Minutes: 60},
		In: dos.NewInput(), Out: io.Discard}
	s.Events = events.New(pw, events.Options{})
	var mach *dos.Machine
	started := make(chan struct{})
	s.Started = func(m *dos.Machine) {
		m.MaxBusy = 0.5 // a background job: leave the cores to live turns
		mach = m
		close(started)
	}
	done := make(chan error, 1)
	go func() {
		err := s.Run()
		s.Events.Close()
		pw.Close()
		done <- err
	}()
	stop := func() {
		select {
		case <-started:
			mach.Stop()
		default:
		}
		s.In.Close()
	}
	go func() {
		<-ctx.Done()
		stop()
	}()

	b := &Bulletin{}
	v2 := &visitor{log: s.Events}
	sc := bufio.NewScanner(pr)
	sc.Buffer(nil, 4<<20)
	for sc.Scan() {
		if v2.line(sc.Bytes(), b) {
			stop()
			break
		}
	}
	go io.Copy(io.Discard, pr) // let the game finish writing as it stops
	err := <-done
	if errors.Is(err, dos.ErrStopped) || b.Rankings != nil {
		err = nil
	}
	if err == nil && ctx.Err() != nil && b.Rankings == nil {
		err = fmt.Errorf("news: the visit took over %v", MaxVisit)
	}
	return b, err
}

// visitor answers the game's prompts on the way to the rankings.
type visitor struct {
	log    *events.Log
	prompt events.Prompt
	text   string
	asked  bool // the rankings were asked for
	steps  int
}

// line takes a line of the event stream; it reports when to stop.
func (v *visitor) line(l []byte, b *Bulletin) bool {
	var h struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(l, &h) != nil {
		return false
	}
	switch h.Type {
	case events.TypeTurn:
		var t events.Turn
		if json.Unmarshal(l, &t) == nil {
			v.prompt, v.text = t.Prompt, t.Text
		}
	case events.TypeNews:
		var n events.News
		if json.Unmarshal(l, &n) == nil {
			b.News = append(b.News, n)
		}
	case events.TypeRankings:
		var r events.Rankings
		if json.Unmarshal(l, &r) == nil {
			b.Rankings = &r
			return true
		}
	case events.TypeExit:
		return true
	case events.TypeTurnEnd:
		keys := v.answer()
		if keys == "" || v.steps > 40 {
			return true
		}
		v.steps++
		cmd, _ := json.Marshal(events.Send{Type: events.TypeSend, Keys: keys})
		v.log.Command(cmd)
	}
	return false
}

// answer is the keys for the prompt the game waits at, "" to stop.
func (v *visitor) answer() string {
	switch {
	case v.prompt.Kind == events.PromptPause:
		return "\r"
	case strings.Contains(v.text, "List by rank (T)itles or by rank (V)alues"):
		return "v"
	case v.asked:
		return "" // the list should have come
	case v.prompt.Kind == events.PromptCommand:
		return "c"
	case v.prompt.Kind == events.PromptComputer:
		v.asked = true
		return "l"
	}
	return ""
}
