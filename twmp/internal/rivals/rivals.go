// Package rivals is twmp's computer rivals: traders that play their own
// day through the door, as a caller would, from the event stream alone.
// This package is the only one the rest of twmp may import; everything
// else lives under internal/. See twmp/docs/bots.md and
// twmp/docs/bot-architecture.md.
package rivals

import (
	"context"
	"fmt"
	"hash/fnv"
	"io"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	_ "github.com/mrdon/twvault/internal/events/decoders" // the 1.03d decoder and actions
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/brain"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/driver"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Day is one rival's day to play.
type Day struct {
	Version game.Version
	GameDir string // the universe's working game directory
	Name    string // the rival's trader name
	Ship    string // the name it gives a new ship
	// Seed, with the name and Date, seeds the rival's choices.
	Seed uint64
	Date time.Time
	// MaxTurns is the game turns to spend at most (0: all but a few).
	MaxTurns int
	// MaxBusy is the share of a core the game may use (0: no limit).
	MaxBusy float64
	// Wall is a backstop on the whole day: past it the carrier drops.
	Wall time.Duration
	Logf func(format string, args ...any)
}

// Report is how a day went.
type Report struct {
	Name          string
	TurnsUsed     int
	TurnsLeft     int
	CreditsBefore int64
	CreditsAfter  int64
	Trades        int
	Actions       int
	Prompts       int // turns of the event stream: waits for input
	Failures      int
	Stopped       string
	Wall          time.Duration // the whole session, start to exit
	CPU           time.Duration // the emulator's busy time
	Instructions  uint64        // emulated instructions
}

// PlayDay plays one rival's day in the game directory. The caller holds
// the universe's game lock (as catch-up does).
func PlayDay(ctx context.Context, d Day) (Report, error) {
	rep := Report{Name: d.Name}
	if d.Logf == nil {
		d.Logf = func(string, ...any) {}
	}
	if d.Wall <= 0 {
		d.Wall = 20 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, d.Wall)
	defer cancel()

	pr, pw := io.Pipe()
	s := &game.Session{Version: d.Version, GameDir: d.GameDir, Out: io.Discard, In: dos.NewInput(),
		Caller: game.Caller{Name: d.Name, Node: 1, Minutes: int(d.Wall / time.Minute)}}
	s.Events = events.New(pw, events.Options{})
	var mu sync.Mutex
	var machine *dos.Machine
	s.Started = func(m *dos.Machine) {
		m.MaxBusy = d.MaxBusy
		mu.Lock()
		machine = m
		mu.Unlock()
	}

	w := world.New()
	r := &agent.Rival{Name: d.Name, Ship: d.Ship, W: w, Rand: rand.New(seed(d)),
		Logf: func(f string, a ...any) { d.Logf(d.Name+": "+f, a...) }}
	r.D = driver.New(pr, s.Events.Command, w.Apply)

	start := time.Now()
	gameDone := make(chan error, 1)
	go func() {
		err := s.Run()
		s.Events.Close()
		pw.Close()
		gameDone <- err
	}()
	out, err := brain.Day(ctx, r, []agent.Goal{&goals.Trade{}},
		brain.Budget{Turns: d.MaxTurns, Actions: 2000, Failures: 10})
	if err != nil {
		s.In.Close() // drop carrier: the game saves and exits
	}
	r.D.Drain() // so the game never blocks writing a stream nobody reads
	gerr := <-gameDone
	rep.Wall = time.Since(start)

	mu.Lock()
	if machine != nil {
		rep.CPU, rep.Instructions = machine.CPUTime(), machine.CPU.Cycles
	}
	mu.Unlock()
	rep.TurnsUsed, rep.TurnsLeft = w.TurnsUsed(), w.Turns()
	if w.CreditsAtLogin != nil {
		rep.CreditsBefore = *w.CreditsAtLogin
	}
	rep.CreditsAfter, rep.Trades = w.Credits(), len(w.Trades)
	rep.Actions, rep.Failures, rep.Stopped = r.D.Actions, out.Failures, out.Stopped
	rep.Prompts = r.D.Turns
	if err == nil && gerr != nil {
		err = fmt.Errorf("game: %w", gerr)
	}
	return rep, err
}

// seed makes the rival's random source from the universe's seed, its
// name and the game date: the same day decides the same way.
func seed(d Day) *rand.PCG {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%s", d.Name, d.Date.Format("2006-01-02"))
	return rand.NewPCG(d.Seed, h.Sum64())
}
