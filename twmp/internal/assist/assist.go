// Package assist is TW Kelvin's own helper, in the tradition of SWATH and
// TWX Proxy's scripts: it keeps a notebook of what the player has seen,
// lists what it knows (port pairs, unexplored sectors) and runs tedious
// errands for them (pair trading, exploring, going to a sector).
//
// It is a client of a game session and nothing more: it reads the
// session's event stream and writes commands to its input channel
// (docs/events.md), which is all a Link carries. It never imports the
// server's packages, so the same helper could sit behind a telnet front
// end or play through any server that speaks the event stream. How the
// helper looks is a front end's business too: Run hands it a View, which
// says what can be done and with which keys but nothing about how to
// draw it, and takes Input back.
//
// It plays by the player's rules: it knows only what the player's own
// session showed (L2 events, fog of war), and its errands spend the
// player's turns as the player would. It suggests what follows from
// where the player is, never the best move (twmp/docs/design-direction.md:
// "automations remove tedium; they never choose for you").
package assist

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Link is a game session as a client sees it.
type Link struct {
	Events io.Reader         // the session's event stream, JSON lines
	Send   func(line []byte) // writes one command to its input channel
}

// Store keeps the helper's notebook between sessions: the player's own
// record of the universe, as a helper program kept files on the
// caller's PC. Load returns nil when there is none yet.
type Store interface {
	Load(ctx context.Context) ([]byte, error)
	Save(ctx context.Context, notebook []byte) error
}

// helper is one session's helper. Everything happens on Run's goroutine:
// events, input and errands take turns there, so nothing is locked.
type helper struct {
	panics *panicLog // rescue.go

	w      *world.World
	send   func([]byte)
	show   func(View)
	prompt string // the kind of prompt the game waits at
	start  bool   // the stream started: commands can be sent
	// mapAsked: the game's warp map was asked for (known_map.go askMap).
	mapAsked bool
	nextID   int
	errand   errand
	noted    int     // the sector whose note last showed on arrival
	again    *again  // the last errand the player ran, to run again
	note     end     // how the last errand ended
	report   *Report // the last report asked for, until the next input
	nb       notes   // settings and what was learned of turn costs
	// self is the player's own status, as status events alone gave it:
	// the world adds trades to the cargo too, and 1.03d's status (from
	// the player's record) comes before the trade events of its turn
	// and already counts them.
	self *world.World
	// bestRefused: this game's trade action has no "exact" haggle (the
	// best setting's); trades haggle "auto" for the rest of the call.
	bestRefused bool
	steps       int // actions the errand under way has sent
	// harm is what hurt the ship while the errand ran (mines, fighters
	// attacking on arrival): moves into them succeed, so only notices
	// tell, and the errand stops rather than walk on.
	harm string
	// destroyed is set once the ship was destroyed this call: every
	// errand ends with it. lastHurt is the sector last hurt in.
	destroyed string
	lastHurt  int
	// fresh is a sector just marked a hazard whose arrival display has
	// yet to come: that display doesn't clear it (upClose), a later one
	// may.
	fresh int
	// wrecked: the ship was destroyed this call; no errand runs again
	// until the next (an escape pod has no business on errands).
	wrecked bool
	// question is the port's quantity or offer question the game waits
	// at, while the player trades by hand: Auto-haggle answers it.
	question *events.Trade
	lastID   string // the id of the last action sent
	// asking is the port's question while the player types an answer
	// to it: back when the answer is erased (errand_haggle.go).
	asking *events.Trade
	// typing is what the player has typed at the prompt and not yet
	// sent: the last turn's part answer, edited by the keys in Inputs
	// since (typing.go). Errands would type after it (QA: "5" then
	// Explore sent "5M").
	typing string
	// asks is a unit's price as each port last asked it, by sector and
	// product: what the credits must cover to buy one (trade_plan.go).
	asks map[int]map[string]int
	// cleared is the density each sector had when a holo scan cleared
	// it, this call (scan.go).
	cleared map[int]int
	// at and left are the sector last displayed up close and the one
	// displayed before it: where the ship just came from (scan.go).
	at, left int
	// lastAsked is the last port question, for its amount.
	lastAsked *events.Trade
	// Scanning ahead (scan.go): noScanner once a density scan was
	// refused this call while the gear was unknown; scannedAt and holoAt the sector the errand last
	// scanned from since arriving; wanted the warp the scan came before;
	// scanning the kind of scan under way; told what the scans said.
	noScanner         bool
	hasScanner        bool // a density scan worked this call
	scannedAt, holoAt int
	wanted            int
	scanning          string
	told              []string
	sent              sent        // the action under way, to learn its turn cost
	course            course      // the game's course plotted this errand (course.go)
	views             ships       // each sector's latest view of its ships (script_fight.go)
	densities         map[int]int // each sector's latest density reading (script_fight.go)

	// The player's scripts (script*.go): opts says what the call
	// offers, scripts the ones that parse, draft the one the model
	// wrote until it is saved or discarded, drafting while it writes.
	// Work done off this goroutine comes back through laters.
	opts      Options
	scripts   []*Script
	draft     *draft
	runs      []RunLog // the player's last script runs (runlog.go)
	drafting  bool
	saving    bool // a save is under way: one at a time, so no duplicates
	inquiring bool // a game question is out
	read      read // the own script last read, for Change a script
	// picked is the script last picked from More scripts…, open its
	// item for the next View to open (script_elsewhere.go).
	picked *picked
	open   string
	ctx    context.Context
	laters chan func(*helper)

	// stars are the item IDs the player starred; nil until they first
	// star or unstar one, so the defaults apply (stars.go).
	stars map[string]bool
}

// today0 is the game's date as the call starts.
func (h *helper) today0() time.Time {
	if !h.opts.Today.IsZero() {
		return h.opts.Today
	}
	return time.Now()
}

// Run plays the helper over link until the stream ends or ctx does,
// showing each new View with show and taking the player's input from
// inputs. The notebook is loaded from store first and saved at the end
// (with ctx's values but not its end, so a call cut off still saves).
func Run(ctx context.Context, link Link, store Store, show func(View), inputs <-chan Input) error {
	return RunWith(ctx, link, store, show, inputs, Options{})
}

// RunWith is Run with the player's scripts and script writer.
func RunWith(ctx context.Context, link Link, store Store, show func(View), inputs <-chan Input, opts Options) error {
	panics := &panicLog{report: opts.OnPanic}
	pub := newPublisher(show, panics)
	defer pub.close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	h := &helper{w: plainWorld(), self: world.New(), send: link.Send, show: pub.put, opts: opts, ctx: ctx, panics: panics,
		laters: make(chan func(*helper))}
	defer func() {
		if c, ok := h.errand.(interface{ close() }); ok {
			c.close()
		}
	}()
	// The game's date: the host's in 1.03d, run ahead by any fast
	// forward. The helper's ages (port reports, scars, suspects' days)
	// count in it, as the game and the rivals do.
	h.w.Date, h.w.Regrowth = h.today0(), opts.Regrowth
	if b, err := store.Load(ctx); err != nil {
		return fmt.Errorf("load notebook: %w", err)
	} else if b != nil {
		if err := h.recall(b); err != nil {
			h.w, h.nb = plainWorld(), notes{}
			h.w.Date, h.w.Regrowth = h.today0(), opts.Regrowth
			// A notebook it can't read is started afresh, not fatal: the
			// player can still play, and the helper relearns.
			log.Error("assist: notebook unreadable; starting a new one", "err", err)
		}
	}
	lines := make(chan []byte, 256)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(link.Events)
		sc.Buffer(nil, 4<<20)
		for sc.Scan() {
			lines <- append([]byte(nil), sc.Bytes()...)
		}
		// Keep draining: the stream's writer must never block on us.
		io.Copy(io.Discard, link.Events)
	}()
	h.loadScripts(ctx)
	h.loadStars(ctx)
	defer func() {
		b, err := h.notebook()
		if err == nil {
			err = store.Save(context.WithoutCancel(ctx), b)
		}
		if err != nil {
			log.Error("assist: save notebook", "err", err)
		}
	}()
	h.publish()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case line, ok := <-lines:
			if !ok {
				return nil
			}
			// A Stop the player sent before this event is taken first:
			// the event may be the done that starts the next step.
			h.guard("event", func() {
				h.drain(inputs)
				h.event(line)
			})
		case in := <-inputs:
			h.guard("input", func() { h.input(in) })
		case f := <-h.laters:
			h.guard("later", func() {
				f(h)
				h.publish()
			})
		}
	}
}

// head is the fields of any event the helper routes on.
type head struct {
	Type   string        `json:"type"`
	ID     string        `json:"id"`
	Error  string        `json:"error"`
	Prompt events.Prompt `json:"prompt"`
	Keys   string        `json:"keys"`
}

func (h *helper) event(line []byte) {
	var hd head
	if json.Unmarshal(line, &hd) != nil {
		return
	}
	if hd.Type == events.TypePort {
		line = h.portHere(line)
	}
	h.w.Apply(hd.Type, line)
	h.sawShips(hd.Type, line)
	h.seenPort(hd.Type, line, time.Now())
	h.noteFighters(hd.Type, line)
	if hd.Type == events.TypeStatus {
		h.self.Apply(hd.Type, line)
	}
	switch hd.Type {
	case events.TypeStart:
		h.start = true
	case events.TypeTurn:
		h.turn(&hd)
	case events.TypeTurnEnd:
		h.askMap()
		h.noteOnArrival()
		h.publish() // once a wait's events are all in
	case events.TypeExit:
		h.start = false
		h.finish(fail(cmp.Or(h.destroyed, "The game exited.")))
	case events.TypeError:
		if h.errand != nil && hd.ID != "" && hd.ID == h.errand.waiting() {
			if h.noBest(hd.Error) {
				return
			}
			h.finish(fail("Stopped: refused (" + hd.Error + ")."))
		}
	case events.TypeWarpMap:
		var m events.WarpMap
		if json.Unmarshal(line, &m) == nil {
			h.w.SetMap(&m)
		}
	case events.TypeSector:
		var sec events.Sector
		// CIM's warp dump: warps alone, for sectors the ship isn't in.
		if json.Unmarshal(line, &sec) == nil && sec.Source != events.SourceCIM {
			h.upClose(&sec.SectorView)
			if sec.Sector != h.at {
				h.at, h.left = sec.Sector, h.at
			}
		}
	case events.TypeScan:
		var sc events.Scan
		if json.Unmarshal(line, &sc) == nil {
			h.scanned(&sc)
		}
	case events.TypeCourse:
		var c events.Course
		if json.Unmarshal(line, &c) == nil {
			h.learnCourse(c.Path)
		}
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) == nil {
			h.hurt(&n)
		}
	case events.TypeGame:
		var g events.Game
		if json.Unmarshal(line, &g) == nil && g.Sectors != nil {
			h.nb.Sectors = *g.Sectors
		}
		if g.MaxPlanetsSector != nil && *g.MaxPlanetsSector > 0 {
			h.nb.MaxPlanets = *g.MaxPlanetsSector
		}
	case events.TypeTrade:
		var t events.Trade
		if json.Unmarshal(line, &t) != nil {
			return
		}
		h.asked(&t)
		if t.Step == events.TradeDone && t.Experience != nil && h.errand != nil {
			h.errand.earned(*t.Experience)
		}
	case events.TypeDone:
		var d events.Done
		if json.Unmarshal(line, &d) != nil {
			return
		}
		h.learnCourse(d.Path)
		if d.OK && d.Action == "plot" {
			h.keepCourse(d.Path)
		}
		if d.Reason == events.ReasonAvoided && d.Action == "move" && hd.ID == h.lastID {
			// The game marks avoids itself (a destroyed ship, a retreat,
			// mines): plan around it from now on.
			h.mark(h.sent.to, avoided)
		}
		if h.errand != nil && hd.ID == h.errand.waiting() {
			h.learnCost(&d)
			h.step(&d)
		}
	}
}

func (h *helper) input(in Input) {
	if in.Star != "" {
		h.starInput(in)
		return
	}
	h.report = nil // a report shows until the player does anything
	h.open = ""    // opened once, by the View after the pick
	switch {
	case in.Stop:
		if h.errand != nil {
			// The action under way finishes first, so the player gets the
			// game back at its command prompt: an abort would leave them
			// half way through a haggle or an autopilot's questions.
			h.errand.stop()
		}
	case in.Typed:
		h.typed(in.Keys)
	case in.Run != "":
		if h.errand == nil && h.midAnswer() && sends(in.Run) {
			h.setNote(fail("Finish your answer (Enter) or erase it first."))
			break
		}
		if !h.ready() && (sends(in.Run) || !h.start) {
			return
		}
		h.setNote(end{})
		e, err := h.choose(in.Run, in.Answers)
		if err != nil {
			h.setNote(fail(err.Error()))
		} else if e != nil {
			h.launch(e)
			return
		}
	}
	h.publish()
}

// launch starts errand e: its first action goes to the game.
func (h *helper) launch(e errand) {
	h.errand, h.steps, h.harm, h.destroyed = e, 0, "", ""
	h.scannedAt, h.holoAt, h.wanted, h.scanning, h.told = 0, 0, 0, "", nil
	h.course = course{} // each errand asks the game afresh
	h.step(nil)
}

// portHere gives a port report without its sector the sector the ship
// is in: a docking report names only the port (twtext ParsePort), and
// the world drops a report it can't place.
func (h *helper) portHere(line []byte) []byte {
	var p map[string]any
	if json.Unmarshal(line, &p) != nil || p["sector"] != nil || h.w.Here == 0 {
		return line
	}
	p["sector"] = h.w.Here
	if b, err := json.Marshal(p); err == nil {
		return b
	}
	return line
}

// drain takes the inputs already waiting.
func (h *helper) drain(inputs <-chan Input) {
	for {
		select {
		case in := <-inputs:
			h.input(in)
		default:
			return
		}
	}
}

// noBest falls back to the "auto" haggle when the game refused a pair
// trade's "exact" (a build without it), and trades again. It says
// whether it did.
func (h *helper) noBest(why string) bool {
	if !strings.Contains(why, "haggle") {
		return false
	}
	if s, ok := h.errand.(*scriptErrand); ok && s.pend != nil && s.sub == nil {
		// The script's own trade: again, haggling auto.
		if mode, _ := s.pend.s.args["haggle"].(string); !refusable(mode) {
			return false
		}
		h.bestRefused = true
		h.step(nil)
		return true
	}
	switch e := inner(h.errand).(type) {
	case *pairTrade:
		if !refusable(e.haggle) {
			return false
		}
		e.haggle = "auto"
	case *tradeHere:
		if !refusable(e.haggle) {
			return false
		}
		e.haggle = "auto"
	case *autoHaggle:
		if !refusable(e.mode) {
			return false
		}
	default:
		return false
	}
	h.bestRefused = true
	h.step(nil)
	return true
}

// ready says whether items can run: no errand is running, and the game
// waits at its command prompt, where every errand's first action
// starts, or at a port's question the player is answering, where only
// Auto-haggle (and reports and settings) run.
func (h *helper) ready() bool {
	return h.start && h.errand == nil && h.prompt == events.PromptCommand || h.atQuestion() || h.awayReady()
}

// step advances the errand with the done of its last action (nil to
// start it), and sends its next action or ends it.
func (h *helper) step(d *events.Done) {
	if d != nil && d.Action == "scan" && h.scanning != "" {
		if e, _ := h.scanDone(d); e.note != "" {
			h.finish(e)
			return
		}
		d = nil // the errand goes on as it was, with what the scan showed
	}
	if d != nil && d.Action == "move" {
		h.scannedAt, h.holoAt, h.wanted = 0, 0, 0 // somewhere new
	}
	next, end := h.errand.next(h, d)
	if end.note == "" && next.action != "" {
		if s, ok := h.look(next); ok {
			next, h.scanning = s, "density"
		}
		end = h.reserved(next)
	}
	if s, ok := h.holoFirst(end); ok {
		next, end.note, end.kind, h.scanning = s, "", "", "holo"
	}
	h.spentStop()
	if h.harm != "" && (end.note != "" && end.kind != NoteFailed || end.note == "" && atCommand(next.action)) {
		end = fail(h.harm + h.errand.summary())
	}
	if h.destroyed != "" {
		end = fail(h.destroyed + h.errand.summary())
	}
	if end.note != "" || next.action == "" { // a report ends with no note
		h.finish(end)
		return
	}
	h.nextID++
	id := fmt.Sprintf("a%d", h.nextID)
	cmd := map[string]any{}
	for k, v := range next.args {
		cmd[k] = v
	}
	// fail, not escape: the helper never types its way out of a prompt
	// the player is at. Its errands only ever start at the command
	// prompt, where each of their steps ends; a script started elsewhere
	// (runs_from) leaves only by asking, with to_command().
	cmd["type"], cmd["id"], cmd["action"], cmd["elsewhere"] = events.TypeDo, id, next.action, events.ElsewhereFail
	to, _ := next.args["sector"].(int)
	h.sent = sent{action: next.action, hops: h.hops(next), turns: h.w.Turns(), to: to}
	h.errand.sent(id)
	h.lastID = id
	h.steps++
	h.sendJSON(cmd)
	h.publish()
}

func (h *helper) setNote(e end) {
	if e.note == "" {
		e.kind = ""
	}
	h.note = e
}

func (h *helper) finish(note end) {
	if h.errand == nil {
		return
	}
	if len(h.told) > 0 && note.note != "" {
		note.note += " " + strings.Join(h.told, " ")
	}
	note.note = h.arrivalNote(note.note)
	if s, ok := h.errand.(*scriptErrand); ok && s.goes && note.kind == NoteFailed && !s.moved {
		h.again = nil // refused before a warp: Again would only refuse again (QA)
	}
	if c, ok := h.errand.(interface{ close() }); ok {
		c.close() // a script's goroutine ends with its errand
	}
	if s, ok := h.errand.(*scriptErrand); ok {
		h.keepRun(s, note)
		if d := h.draft; d != nil && s.sc.Hash == d.sc.Hash && !h.drafting {
			// A draft's run: back to its chat, with how it ended, so the
			// player can ask for a fix there.
			h.report = h.draftReport(d)
		}
	}
	h.errand, h.scanning, h.told = nil, "", nil
	h.setNote(note)
	h.publish()
}

func (h *helper) sendJSON(v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	h.send(b)
}

// learnCourse keeps the warps of a course the game showed: the
// autopilot flies through sectors without displaying them, and the
// helper's routes would otherwise stop at the first of them.
func (h *helper) learnCourse(path []int) {
	w := h.w
	h.nb.MaxPath = max(h.nb.MaxPath, len(path)-1)
	for i := 0; i+1 < len(path); i++ {
		a, b := path[i], path[i+1]
		if w.Links == nil {
			w.Links = map[int][]int{}
		}
		if !slices.Contains(w.Links[a], b) {
			w.Links[a] = append(w.Links[a], b)
		}
	}
}

// plainWorld is the player's map: Ferrengal is no rival's no-go there,
// since a player may take it (rivals/world PlainFerrengal).
func plainWorld() *world.World {
	w := world.New()
	w.PlainFerrengal = true
	return w
}
