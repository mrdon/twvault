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
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/dos"
	"github.com/mrdon/twvault/internal/events"
	_ "github.com/mrdon/twvault/internal/events/decoders" // the 1.03d decoder and actions
	"github.com/mrdon/twvault/internal/game"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/brain"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/driver"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Day is one rival's day to play.
type Day struct {
	Version game.Version
	GameDir string // the universe's working game directory
	Name    string // the rival's trader name
	Ship    string // the name it gives a new ship
	// Persona is who the rival is; each number is jittered a little by
	// its seed and name, the same every day, and its hidden trait and
	// day-one ambition drawn the same way. Zero: the merchant preset.
	Persona Persona
	// Seed, with the name and Date, seeds the rival's choices.
	Seed uint64
	Date time.Time
	// Memory is the file the rival remembers the map and ports in from
	// one day to the next. Empty: in the game directory, under
	// .twmp/bots/, by name, so snapshots carry it.
	Memory string
	// MaxTurns is the game turns to spend at most (0: all but a few).
	MaxTurns int
	// Cloaks lets the rival sleep cloaked; without, a rich rival hides,
	// sleeps in a citadel or parks in FedSpace instead.
	Cloaks bool
	// MaxBusy is the share of a core the game may use (0: no limit).
	MaxBusy float64
	// Wall is a backstop on the whole day: past it the carrier drops.
	Wall time.Duration
	Logf func(format string, args ...any)
	// Tap, if set, gets a copy of the day's event stream, for debugging.
	Tap io.Writer
	// Turns, if set, gets the turns used so far each time it grows, from
	// the goroutine reading the game: a page's progress bar.
	Turns func(used int)
	// Wins is the game's targets, which its rules show every player:
	// a rival plans its race by them (zero: none known).
	Wins Wins
}

// Wins is the targets a rival races for (world).
type Wins = world.Wins

// Persona is a rival's leanings (internal/agent).
type Persona = agent.Persona

// Presets are personas by name.
var Presets = agent.Presets

// Report is how a day went.
type Report struct {
	Name          string
	TurnsUsed     int
	TurnsLeft     int
	CreditsBefore int64
	CreditsAfter  int64
	Trades        int
	// Profit is the day's takings at ports less what it paid them, and
	// Sold the units it sold: what the ship earned before errands.
	Profit      int64
	Sold        int
	Actions     int
	Prompts     int // turns of the event stream: waits for input
	Failures    int
	Stopped     string
	LastFailure string // the last failed step, "goal: error"
	Holds       int
	Experience  int
	Rank        string
	SectorsSeen int
	Pair        string // the pair worked at the day's end
	Bank        int64  // the Galactic Bank balance, as the rival knows it
	ShipType    string
	Fighters    int
	Shields     int
	StarDock    int     // the StarDock's sector, 0 while unknown
	Persona     Persona // after jitter
	Focus       string  // the day's focus, as the Strategist chose it
	Ambition    string  // the ambition it reaches for, after today's reconsidering
	Ports       string  // the sectors it traded at today, in order of first trade
	Kills       int     // ships it destroyed today
	Loot        int64   // credits found in them
	KilledBy    string  // the trader who destroyed its ship today, if one did
	// Hunting today: turns spent, attacks on ships, fighters lost in
	// them, and fighters bought.
	HuntTurns, Attacks, FightersLost, FightersBought int
	// Its planets (estate.go): how many, the best citadel level, the
	// treasuries as it reckons them, and the colonists (thousands).
	Planets, Citadel, Colonists int
	Treasury                    int64
	// The evil path today: alignment at the day's end, steals that
	// worked and holds stolen, busts, planets blown up.
	Alignment, Steals, Stolen, Busts, PlanetsBusted int
	Cloaked                                         bool // it quit with its cloak engaged
	Slept                                           bool // it ended the day asleep in its citadel
	// The builder's ISS stage: commissioned, flying an Imperial
	// StarShip with a TransWarp drive; today's jumps and turns spent
	// on its planets' errands; and, all season, what its planets'
	// products sold for and the treasuries' interest.
	Commissioned, Drive          bool
	Jumps, EstateTurns           int
	ProductSales, InterestEarned int64
	// Taxed is the login tax the game took today, Tolls the tolls the
	// rival paid others' fighters.
	Taxed, Tolls int64
	Wall         time.Duration // the whole session, start to exit
	CPU          time.Duration // the emulator's busy time
	Instructions uint64        // emulated instructions
}

// PlayDay plays one rival's day in the game directory. The caller holds
// the universe's game lock (as catch-up does); playing without it is
// logged (game.Locked).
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
	if !game.Locked(d.GameDir) {
		log.Warn("rivals: playing a day without the game lock", "dir", d.GameDir, "rival", d.Name)
	}

	// No maintenance: the nightly run (catch-up) does it for everyone.
	s := &game.Session{Version: d.Version, GameDir: d.GameDir, Out: io.Discard, In: dos.NewInput(),
		Caller: game.Caller{Name: d.Name, Node: 1}}
	pr := s.PipeEvents(events.Options{})
	// A background day under its own wall clock; nobody waits on its
	// hang-up, so the game gets longer than a player's turn to save.
	lim := game.Limits{Wall: d.Wall, MaxBusy: d.MaxBusy, Grace: rivalHangupGrace}

	if d.Memory == "" {
		d.Memory = MemoryPath(d.GameDir, d.Name)
	}
	w := world.New()
	if err := w.Load(d.Memory); err != nil {
		return rep, err
	}
	w.Date, w.Cap = d.Date, d.MaxTurns
	// The game's own regrowth, from its program: a rule every player is
	// shown on the game page, not a peek at the game's data.
	var err error
	if w.Regrowth, err = fixes.ReadPortRegen(d.GameDir); err != nil {
		return rep, err
	}
	// So is the last-steal backport (sell-steal needs two ports).
	applied, err := fixes.Applied(d.GameDir)
	if err != nil {
		return rep, err
	}
	w.LastSteal = slices.Contains(applied, fixes.LastSteal)
	w.ForgetCloak, w.NoCloaks = lapses(d), !d.Cloaks
	w.Wins = d.Wins
	r := &agent.Rival{Name: d.Name, Ship: d.Ship, W: w, Rand: rand.New(seed(d)), P: persona(d),
		Plan: rand.New(seed(d, "plan")),
		Logf: func(f string, a ...any) { d.Logf(d.Name+": "+f, a...) }}
	if w.ForgetCloak {
		r.Logf("lapse: forgets to cloak tonight")
	}
	var stream io.Reader = pr
	if d.Tap != nil {
		stream = io.TeeReader(pr, d.Tap)
	}
	var led ledger
	used := 0
	r.D = driver.New(stream, s.Events.Command, func(typ string, line []byte) {
		led.apply(typ, line)
		w.Apply(typ, line)
		if n := w.TurnsUsed(); d.Turns != nil && n > used {
			used = n
			d.Turns(n)
		}
	})

	start := time.Now()
	play := game.Start(ctx, s, lim)
	out, err := brain.Day(ctx, r, planner(d),
		brain.Budget{Turns: d.MaxTurns, Actions: 2000, Failures: 10})
	if err != nil {
		play.Hangup() // drop carrier: the game saves and exits
	}
	r.D.Drain() // so the game never blocks writing a stream nobody reads
	gerr := play.Wait()
	rep.Wall = time.Since(start)

	if m := play.Machine(); m != nil {
		rep.CPU, rep.Instructions = m.CPUTime(), m.CPU.Cycles
	}
	rep.TurnsUsed, rep.TurnsLeft = w.TurnsUsed(), w.GameTurns()
	if w.CreditsAtLogin != nil {
		rep.CreditsBefore = *w.CreditsAtLogin
	}
	rep.CreditsAfter, rep.Trades = w.Credits(), len(w.Trades)
	for _, t := range w.Trades {
		if t.Price == nil || t.Quantity == nil {
			continue
		}
		if t.Side == "sell" {
			rep.Profit += *t.Price
			rep.Sold += *t.Quantity
		} else {
			rep.Profit -= *t.Price
		}
	}
	rep.Actions, rep.Failures, rep.Stopped = r.D.Actions, out.Failures, out.Stopped
	rep.LastFailure = out.LastFailure
	rep.Prompts = r.D.Turns
	rep.Holds, rep.Rank, rep.SectorsSeen = w.Holds(), w.Status.Rank, len(w.Sectors)
	rep.Bank, rep.ShipType, rep.StarDock = w.Bank, w.Status.ShipType, w.StarDock()
	rep.Persona, rep.Kills, rep.Loot, rep.KilledBy = r.P, w.Fights.Kills, w.Fights.Loot, w.Fights.KilledBy
	rep.Focus, rep.Ambition, rep.Ports = string(r.Focus), w.Ambition, portsTraded(w)
	rep.Planets, rep.Treasury = len(w.Estate.Planets), w.Treasuries()
	rep.Cloaked, rep.Slept = w.Cloaked, w.Estate.Slept
	for _, p := range w.Estate.Planets {
		n := w.Now(p)
		rep.Citadel, rep.Colonists = max(rep.Citadel, n.Citadel), rep.Colonists+n.Population()
	}
	rep.HuntTurns, rep.Attacks, rep.FightersLost, rep.FightersBought = w.Fights.HuntTurns, w.Fights.Attacks, w.Fights.FightersLost, w.Fights.Bought
	rep.Alignment, rep.Steals, rep.Stolen = w.Alignment(), w.Crime.Steals, w.Crime.Stolen
	rep.Busts, rep.PlanetsBusted = w.Crime.Busts, w.Crime.Planets
	if w.Status.Fighters != nil {
		rep.Fighters = *w.Status.Fighters
	}
	if w.Status.Shields != nil {
		rep.Shields = *w.Status.Shields
	}
	if w.Status.Experience != nil {
		rep.Experience = *w.Status.Experience
	}
	if p := w.LastPair; p != nil {
		rep.Pair = fmt.Sprintf("%d<->%d %s", p.Buy, p.Sell, p.Product)
	}
	// Tonight's interest on the treasuries, counted as it is earned.
	w.Estate.Interest += int64(float64(w.Treasuries()) * world.TreasuryRate)
	rep.Commissioned, rep.Drive = w.Estate.Commissioned, w.HasDrive()
	rep.Jumps, rep.EstateTurns = w.Jumps, w.EstateTurns()
	rep.ProductSales, rep.InterestEarned = w.Estate.Sales, w.Estate.Interest
	rep.Taxed, rep.Tolls = led.Taxed, led.Tolls
	if serr := w.Save(d.Memory); serr != nil && err == nil {
		err = fmt.Errorf("saving memory: %w", serr)
	}
	if err == nil && gerr != nil {
		err = fmt.Errorf("game: %w", gerr)
	}
	return rep, err
}

// rivalHangupGrace is how long a rival's game has to save and exit after
// the carrier drops.
const rivalHangupGrace = 30 * time.Second

// planner is the plan for a rival's day. A variable so a test can
// script a day.
var planner = func(Day) brain.Planner { return brain.Strategist() }

// MemoryPath is where a rival's memory lives in a game directory by
// default.
func MemoryPath(gameDir, name string) string {
	slug := strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' {
			return c
		}
		if c >= 'A' && c <= 'Z' {
			return c + 'a' - 'A'
		}
		return '_'
	}, name)
	return filepath.Join(gameDir, ".twmp", "bots", slug+".json")
}

// persona is the day's persona jittered by the universe's seed and the
// rival's name alone, so it is the same every day.
func persona(d Day) Persona {
	if d.Persona.IsZero() {
		d.Persona = Presets["merchant"]
	}
	h := fnv.New64a()
	fmt.Fprintf(h, "persona|%s", d.Name)
	return d.Persona.Jitter(rand.New(rand.NewPCG(d.Seed, h.Sum64())))
}

// seed makes a random source from the universe's seed, the rival's
// name and the game date: the same day decides the same way. A stream
// name gives a separate source for one part of the rival (the
// Strategist's "plan"), so its draws and the goals' never shift each
// other; none is the goals' own, as it always was.
func seed(d Day, stream ...string) *rand.PCG {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s|%s", d.Name, d.Date.Format("2006-01-02"))
	for _, s := range stream {
		fmt.Fprintf(h, "|%s", s)
	}
	return rand.NewPCG(d.Seed, h.Sum64())
}

// lapses says whether the rival forgets to cloak tonight
// (knobs.CloakLapse). Its own stream, so the roll never shifts the
// goals' draws.
func lapses(d Day) bool {
	return rand.New(seed(d, "lapse")).IntN(100) < knobs.K.CloakLapse
}

// portsTraded lists the sectors the rival traded at today, in order of
// first trade, as "123 456": which pairs rivals work, to see whether
// they spread out.
func portsTraded(w *world.World) string {
	var out []string
	seen := map[int]bool{}
	for _, t := range w.Trades {
		if t.Sector != nil && !seen[*t.Sector] {
			seen[*t.Sector] = true
			out = append(out, strconv.Itoa(*t.Sector))
		}
	}
	return strings.Join(out, " ")
}
