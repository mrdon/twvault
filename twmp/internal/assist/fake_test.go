package assist_test

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"sync"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// fakeGame is a scripted universe the helper plays through a Link, as it
// would a real session: 1 - 2 - 3 - 4 in a line, Terra at 1, ports at 2
// (SBB) and 3 (BSS), a pair trading fuel ore one way and equipment
// back, and the trader Ann's planet Home (number 1) at 4. Actions
// answer with the events 1.03d's decoder writes for them, in its order
// and with its field names (internal/events/twtext/testdata): turn, L2
// events, done, turn_end.
type fakeGame struct {
	t  *testing.T
	pw *io.PipeWriter

	mu      sync.Mutex
	seq     int64
	here    int
	prompt  string
	turns   int
	credits int64
	cargo   map[string]int
	aboard  int // colonists
	warps   map[int][]int
	trade   map[int]string
	dead    map[int]bool // ports that trade nothing
	blockAt int          // a move into this sector is blocked
	exp     int          // experience each trade earns
	owner   string       // Home's owner, as its display shows it
	onHome  map[string]int
	gate    chan struct{}            // when set, each action waits for it
	noBest  bool                     // the trade action has no "best" haggle
	arrive  map[int][]map[string]any // notices a move into the sector meets
	deadly  map[int]bool             // mines there destroy the ship
	death   []map[string]any         // the notices a deadly sector gives, if not the default
	avoid   map[int]bool             // the game marks these to be avoided
	// question is the port's quantity or offer question the player
	// left the game at, trading by hand (haggle answers it).
	question map[string]any
	// Scanning (scan_test.go): gear (on unless a test says) puts the
	// ship's gear in its status, with scanner ("density", "holo" or
	// none); refuseScan makes every
	// scan fail as if there were none; mass is density on top of a
	// sector's port; holo is what a holo scan shows of a sector beyond
	// its port; dock is the StarDock's sector.
	// stock is ports' amounts of each product (of portCap at most): a
	// port with one reports on docking and trades no more than it has
	// (stock_test.go).
	stock map[int]map[string]int
	gear  bool
	// keys and line are the next turn's keys and prompt line (typed).
	keys, line string
	scanner    string
	refuseScan bool
	mass       map[int]int
	anomaly    map[int]bool // a density scan shows an anomaly there
	holo       map[int]map[string]any
	dock       int
	probes     int          // ether probes aboard, in the gear
	probeDies  map[int]bool // a probe entering these is destroyed
	writing    sync.WaitGroup
	sent       []string // "action {args}" for each do
	// Planet busting (script_gear_test.go): torpedoes and detonators in
	// the gear, the planets genesis made here, the one landed on, and
	// the last command's name and items.
	torps, dets int
	made        []string
	landedOn    string
	argName     string
	argItems    map[string]any
	// fighters is the ship's, in its status; status is more of the
	// status event (alignment, experience, shields); shown is more of a
	// sector's display (traders, fighters, mines); ext answers actions
	// the fake doesn't know, with g.mu held, from the command's
	// arguments.
	fighters int
	terraNo  string // Terra's take refused with these words
	status   map[string]any
	shown    map[int]map[string]any
	ext      func(g *fakeGame, action string, args map[string]any, done map[string]any) []map[string]any
	extArgs  map[string]any
}

var lineWarps = map[int][]int{1: {2}, 2: {1, 3}, 3: {2, 4}, 4: {3}}

const holds = 20

func newFakeGame(t *testing.T) (*fakeGame, assist.Link) {
	pr, pw := io.Pipe()
	g := &fakeGame{t: t, pw: pw, here: 1, prompt: events.PromptCommand, turns: 100, credits: 10000,
		cargo: map[string]int{}, warps: maps.Clone(lineWarps), trade: map[int]string{2: "SBB", 3: "BSS"},
		dead: map[int]bool{}, owner: "Ann", onHome: map[string]int{}, gear: true, fighters: 30}
	t.Cleanup(func() { pw.Close() })
	return g, assist.Link{Events: pr, Send: g.command}
}

func (g *fakeGame) emit(ev map[string]any) {
	b, _ := json.Marshal(ev)
	g.pw.Write(append(b, '\n'))
}

// sector is a sector display, as the game shows it.
func (g *fakeGame) sector(s int) map[string]any {
	sec := map[string]any{"type": events.TypeSector, "sector": s, "warps": g.warps[s]}
	if tr := g.trade[s]; tr != "" {
		sec["port"] = map[string]any{"name": "Port", "class": 1, "trade": tr}
	}
	if s == g.dock && s != 0 {
		sec["port"] = map[string]any{"name": "Stargate Alpha I", "class": 9}
	}
	maps.Copy(sec, g.shown[s])
	return sec
}

// wait is the game at a prompt with the sector shown: the start of
// play, and the end of every action.
func (g *fakeGame) wait(l2 []map[string]any, done map[string]any) {
	g.waitAfter(nil, l2, done)
}

// waitAfter is wait with events written first, in the same goroutine so
// they keep their order. Call it without g.mu held.
func (g *fakeGame) waitAfter(before []map[string]any, l2 []map[string]any, done map[string]any) {
	g.mu.Lock()
	g.seq++
	seq := g.seq
	evs := append(before, map[string]any{"type": events.TypeTurn, "seq": seq, "keys": g.keys,
		"prompt": map[string]any{"kind": g.prompt, "line": g.line}})
	g.keys, g.line = "", ""
	evs = append(evs, g.sector(g.here), map[string]any{"type": events.TypeStatus, "trader": "Ann", "sector": g.here,
		"turns": g.turns, "credits": g.credits, "holds": holds, "colonists": g.aboard, "fighters": g.fighters,
		"ship": "Lucky", "ship_type": "Merchant Cruiser", "cargo": map[string]any{
			"fuel_ore": g.cargo["fuel_ore"], "organics": g.cargo["organics"], "equipment": g.cargo["equipment"]}})
	maps.Copy(evs[len(evs)-1], g.status)
	if g.gear {
		gear := map[string]any{"mines": 0, "ether_probes": g.probes, "genesis_torpedoes": g.torps, "atomic_detonators": g.dets}
		if g.scanner != "" {
			gear["scanner"] = g.scanner
		}
		evs[len(evs)-1]["gear"] = gear
	}
	evs = append(evs, l2...)
	if done != nil {
		done["type"], done["seq"] = events.TypeDone, seq
		evs = append(evs, done)
	}
	evs = append(evs, map[string]any{"type": events.TypeTurnEnd, "seq": seq})
	g.writing.Add(1)
	g.mu.Unlock()
	go func() {
		defer g.writing.Done()
		for _, ev := range evs {
			g.emit(ev)
		}
	}()
}

func (g *fakeGame) start() {
	g.waitAfter([]map[string]any{{"type": events.TypeStart},
		{"type": events.TypeGame, "sectors": 1000}}, nil, nil)
}

// reveal displays sectors without moving there, as if the ship had
// passed through them before.
func (g *fakeGame) reveal(sectors ...int) {
	var before []map[string]any
	g.mu.Lock()
	for _, s := range sectors {
		before = append(before, g.sector(s))
	}
	g.mu.Unlock()
	g.waitAfter(before, nil, nil)
}

// home is Home's display, as landing on it shows it (103d_citadel.want).
func (g *fakeGame) home() map[string]any {
	return map[string]any{"type": events.TypePlanet, "number": 1, "sector": 4, "name": "Home", "class": "M",
		"owner": g.owner, "products": []map[string]any{
			{"product": "fuel_ore", "colonists": g.onHome["fuel_ore"], "amount": 0, "daily": 0, "on_board": 0},
			{"product": "organics", "colonists": g.onHome["organics"], "amount": 0, "daily": 0, "on_board": 0},
			{"product": "equipment", "colonists": g.onHome["equipment"], "amount": 0, "daily": 0, "on_board": 0}}}
}

var prices = map[string]int64{"fuel_ore": 20, "organics": 30, "equipment": 40}

func (g *fakeGame) command(line []byte) {
	var c struct {
		Type, ID, Action, Elsewhere, Haggle, Kind, Name string
		Items                                           map[string]any
		Sector, To, Planet                              int
		Buy, Sell                                       map[string]string
		Leave                                           struct{ Colonists map[string]string }
	}
	if err := json.Unmarshal(line, &c); err != nil {
		g.t.Errorf("bad command %s", line)
		return
	}
	if c.Type != events.TypeDo {
		return
	}
	var args map[string]any
	json.Unmarshal(line, &args)
	for _, k := range []string{"type", "id", "action", "elsewhere"} {
		delete(args, k)
	}
	a, _ := json.Marshal(args)
	g.mu.Lock()
	g.sent = append(g.sent, c.Action+" "+string(a))
	g.argName, g.argItems, g.extArgs = c.Name, c.Items, args
	gate, noBest := g.gate, g.noBest
	g.mu.Unlock()
	if noBest && (c.Action == "trade" || c.Action == "haggle") && c.Haggle == "best" {
		// As events.Log rejects an action's bad argument: an error, no done.
		g.emit(map[string]any{"type": events.TypeError, "id": c.ID, "error": `haggle "best" is not auto, hard or none`})
		return
	}
	if c.Elsewhere != events.ElsewhereFail {
		g.t.Errorf("%s: elsewhere %q, want fail: the helper must not escape the player's prompt", c.Action, c.Elsewhere)
	}
	go func() {
		if gate != nil {
			<-gate
		}
		g.act(c.ID, c.Action, c.Kind, c.Sector, c.To, c.Buy, c.Sell, c.Leave.Colonists)
	}()
}

func (g *fakeGame) act(id, action, kind string, sector, to int, buy, sell, leave map[string]string) {
	g.mu.Lock()
	done := map[string]any{"id": id, "action": action, "ok": true}
	fail := func(reason string) { done["ok"], done["reason"] = false, reason }
	var l2 []map[string]any
	switch action {
	case "move":
		path := g.route(g.here, sector)
		switch {
		case g.turns < len(path)-1:
			fail(events.ReasonNoTurns)
		case path == nil:
			fail(events.ReasonNoRoute)
		case g.avoid[sector]:
			// events.ReasonAvoided: declined, still where it started.
			fail(events.ReasonAvoided)
			done["error"] = fmt.Sprintf("sector %d is marked to be avoided", sector)
			done["sector"] = g.here
		case g.deadly[sector]:
			// As in QA's screen (450 to 936): mines destroy the ship on
			// arrival, neither notice names a sector, and the escape pod
			// is back where it set out.
			fail(events.ReasonStopped)
			if g.death != nil {
				l2 = append(l2, g.death...)
				break
			}
			l2 = append(l2, map[string]any{"type": events.TypeNotice, "kind": "mine_hit", "count": 25,
				"text": "25 space mine(s) detonate near you!"},
				map[string]any{"type": events.TypeNotice, "kind": "ship_destroyed",
					"text": "You rush to an escape pod and abandon ship..."})
		case sector == g.blockAt:
			fail(events.ReasonBlocked)
			g.here = sector
			done["sector"] = sector
		default:
			g.turns -= len(path) - 1
			g.here = sector
			done["sector"] = sector
			l2 = append(l2, g.arrive[sector]...)
		}
	case "plot":
		if path := g.route(g.here, to); path != nil {
			done["path"] = path
			l2 = append(l2, map[string]any{"type": events.TypeCourse, "from": g.here, "to": to, "path": path})
		} else {
			fail(events.ReasonNoRoute)
		}
	case "trade":
		if g.turns < 1 {
			fail(events.ReasonNoTurns)
			break
		}
		g.turns--
		trades := []map[string]any{}
		if st := g.stock[g.here]; st != nil {
			l2 = append(l2, g.report(st)) // the docking report, before the trades
		}
		if !g.dead[g.here] {
			trades = g.deal(buy, sell)
		}
		// After the status: 1.03d's comes from the player's record,
		// already written, ahead of the turn's trade events.
		for _, t := range trades {
			ev := map[string]any{"type": events.TypeTrade, "step": events.TradeDone,
				"product": t["product"], "side": t["side"], "quantity": t["quantity"], "price": t["price"]}
			if g.exp > 0 {
				ev["experience"] = g.exp
			}
			l2 = append(l2, ev)
		}
		done["trades"] = trades
	case "scan":
		if g.scanner == "" || g.refuseScan || kind == "holo" && g.scanner != "holo" {
			fail(events.ReasonRefused)
			done["error"] = "no " + kind + " scan: You don't have a long range scanner."
			break
		}
		l2 = append(l2, g.scan(kind))
	case "probe":
		l2 = append(l2, g.probe(sector, fail, done)...)
	case "info":
	case "genesis":
		if g.torps == 0 {
			fail(events.ReasonRefused)
			break
		}
		g.torps--
		g.made = append(g.made, g.argName)
	case "destroy_planet":
		i := slices.Index(g.made, g.landedOn)
		if g.prompt != events.PromptPlanet || i < 0 || g.dets == 0 {
			fail(events.ReasonRefused)
			break
		}
		g.dets--
		g.made = slices.Delete(g.made, i, i+1)
		g.prompt, g.landedOn = events.PromptCommand, ""
	case "buy":
		if n, ok := g.argItems["genesis_torpedoes"]; ok && n == "max" {
			g.torps, g.dets, g.credits = 5, 5, g.credits-4000
			done["bought"] = []map[string]any{{"item": "genesis_torpedoes", "count": 5}, {"item": "atomic_detonators", "count": 5}}
			break
		}
		g.scanner, g.credits = "density", g.credits-2000
		done["bought"] = []map[string]any{{"item": "density_scanner", "count": 1}}
	case "haggle":
		q := g.question
		if g.prompt != events.PromptPortHaggle || q == nil {
			fail(events.ReasonWrongPrompt)
			break
		}
		g.question, g.prompt = nil, events.PromptCommand
		prod, side := q["product"].(string), q["side"].(string)
		n := holds - g.aboard - g.cargo["fuel_ore"] - g.cargo["organics"] - g.cargo["equipment"]
		price := int64(n) * prices[prod]
		if side == "sell" {
			n = g.cargo[prod]
			price = int64(n) * prices[prod] * 2
			g.credits += price
			g.cargo[prod] = 0
		} else {
			g.credits -= price
			g.cargo[prod] += n
		}
		ev := map[string]any{"type": events.TypeTrade, "step": events.TradeDone, "product": prod, "side": side,
			"quantity": n, "price": price}
		if g.exp > 0 {
			ev["experience"] = g.exp
		}
		l2 = append(l2, ev)
		done["trades"] = []map[string]any{{"product": prod, "side": side, "quantity": n, "price": price}}
	case "land":
		switch {
		case slices.Contains(g.made, g.argName):
			g.prompt, g.landedOn = events.PromptPlanet, g.argName
			l2 = append(l2, map[string]any{"type": events.TypePlanet, "number": 9, "sector": g.here, "name": g.argName,
				"class": "M", "owner": "Ann"})
			done["planet"] = 9
		case g.here == 1:
			g.prompt = events.PromptMenu
		case g.here == 4:
			g.prompt = events.PromptPlanet
			l2 = append(l2, g.home())
			done["planet"] = 1
		default:
			fail(events.ReasonNoPlanet)
		}
	case "planet":
		var moved []map[string]any
		switch {
		case g.here == 1 && g.prompt == events.PromptMenu && g.terraNo != "":
			fail(events.ReasonRefused)
			done["error"] = g.terraNo
		case g.here == 1 && g.prompt == events.PromptMenu:
			n := holds - g.aboard - g.cargo["fuel_ore"] - g.cargo["organics"] - g.cargo["equipment"]
			g.aboard += n
			moved = append(moved, map[string]any{"product": "colonists", "side": "take", "count": n})
			g.prompt = events.PromptCommand // Terra lifts off
		case g.prompt == events.PromptPlanet:
			for grp, amt := range leave {
				if amt == "all" {
					g.onHome[grp] += g.aboard
					moved = append(moved, map[string]any{"product": "colonists", "side": "leave", "count": g.aboard, "group": grp})
					g.aboard = 0
				}
			}
		default:
			fail(events.ReasonNoPlanet)
		}
		done["moved"] = moved
	case "liftoff":
		g.prompt = events.PromptCommand
		done["sector"] = g.here
	default:
		if g.ext == nil {
			fail(events.ReasonRefused)
			break
		}
		l2 = g.ext(g, action, g.extArgs, done)
	}
	g.mu.Unlock()
	g.wait(l2, done)
}

// deal trades at the port here. Call with g.mu held.
const portCap = 1000

// report is a docking report of the port here. Call with g.mu held.
func (g *fakeGame) report(st map[string]int) map[string]any {
	var ps []map[string]any
	for i, prod := range []string{"fuel_ore", "organics", "equipment"} {
		status := "selling"
		if g.trade[g.here][i] == 'B' {
			status = "buying"
		}
		ps = append(ps, map[string]any{"product": prod, "status": status, "amount": st[prod],
			"percent": st[prod] * 100 / portCap, "on_board": g.cargo[prod]})
	}
	return map[string]any{"type": events.TypePort, "sector": g.here, "name": "Port", "class": 1, "products": ps}
}

// most is what the port here will trade of a product, up to n, taking
// it from its stock.
func (g *fakeGame) most(prod string, n int) int {
	if st := g.stock[g.here]; st != nil {
		n = min(n, st[prod])
		st[prod] -= n
	}
	return n
}

func (g *fakeGame) deal(buy, sell map[string]string) []map[string]any {
	trades := []map[string]any{}
	tr := g.trade[g.here]
	for i, prod := range []string{"fuel_ore", "organics", "equipment"} {
		if sell[prod] == "all" && tr != "" && tr[i] == 'B' && g.cargo[prod] > 0 {
			n := g.most(prod, g.cargo[prod])
			if n == 0 {
				continue
			}
			g.credits += int64(n) * prices[prod] * 2
			g.cargo[prod] -= n
			trades = append(trades, map[string]any{"product": prod, "side": "sell", "quantity": n, "price": int64(n) * prices[prod] * 2})
		}
	}
	for i, prod := range []string{"fuel_ore", "organics", "equipment"} {
		if buy[prod] == "max" && tr != "" && tr[i] == 'S' {
			n := g.most(prod, holds-g.aboard-g.cargo["fuel_ore"]-g.cargo["organics"]-g.cargo["equipment"])
			if n == 0 {
				continue
			}
			g.credits -= int64(n) * prices[prod]
			g.cargo[prod] += n
			trades = append(trades, map[string]any{"product": prod, "side": "buy", "quantity": n, "price": int64(n) * prices[prod]})
		}
	}
	return trades
}

// scan is a long range scan's event from here. Call with g.mu held. A
// holo scan costs a turn, as 1.03d's does.
func (g *fakeGame) scan(kind string) map[string]any {
	var ss []map[string]any
	for _, s := range g.warps[g.here] {
		if kind == "holo" {
			v := g.sector(s)
			delete(v, "type")
			delete(v, "warps")
			for k, x := range g.holo[s] {
				v[k] = x
			}
			ss = append(ss, v)
			continue
		}
		d := g.mass[s]
		if g.trade[s] != "" || s == g.dock {
			d += 100
		}
		v := map[string]any{"sector": s, "density": d, "warp_count": len(g.warps[s])}
		if g.anomaly[s] {
			v["anomaly"] = true
		}
		ss = append(ss, v)
	}
	if kind == "holo" {
		g.turns--
	}
	return map[string]any{"type": events.TypeScan, "kind": kind, "sectors": ss}
}

// typed is the turn of the player typing keys at the prompt, the
// prompt line then showing line.
func (g *fakeGame) typed(keys, line string) {
	g.mu.Lock()
	g.keys, g.line = keys, line
	g.mu.Unlock()
	g.wait(nil, nil)
}

// ask leaves the game at a port's question, as a player trading by hand
// does after docking (P, T): q is its trade event (step quantity or
// offer, product, side, ...).
func (g *fakeGame) ask(q map[string]any) {
	g.mu.Lock()
	q["type"] = events.TypeTrade
	g.question, g.prompt = q, events.PromptPortHaggle
	g.mu.Unlock()
	g.wait([]map[string]any{q}, nil)
}

// route is the game's own shortest route, from the whole map, around
// the sectors it avoids (all but the destination), as its plotter's.
func (g *fakeGame) route(from, to int) []int {
	prev := map[int]int{from: from}
	queue := []int{from}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		if s == to {
			path := []int{to}
			for s != from {
				s = prev[s]
				path = append([]int{s}, path...)
			}
			return path
		}
		for _, n := range g.warps[s] {
			if _, ok := prev[n]; !ok && (!g.avoid[n] || n == to) {
				prev[n] = s
				queue = append(queue, n)
			}
		}
	}
	return nil
}

func (g *fakeGame) commands() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.sent)
}

func (g *fakeGame) forget() {
	g.mu.Lock()
	g.sent = nil
	g.mu.Unlock()
}
