package tw103d

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// Named actions (do commands) for 1.03d: the keys each takes and the
// prompts that answer them, from captured sessions. Actors read prompt
// kinds and L2 events; a prompt line is matched only where the kind
// alone is ambiguous (two different Y/N questions while moving).

func init() {
	events.RegisterActions(func(s events.Session) events.Actions {
		a := newActions()
		if s.Dir != "" {
			a.st.warps = readWarpMap(s.Dir)
		}
		return a
	}, Versions...)
}

// state is what the session's turns have shown, shared by its actors.
type state struct {
	sector  int                // where the ship is, 0 before it is known
	view    *events.Sector     // the last sector display
	planet  *events.PlanetInfo // the last planet display, while landed
	credits *int64
	prompt  events.Prompt     // the prompt the game waits at
	guard   *events.Encounter // a planet's fighters stopping the landing, until landed or back in space
	// planetScanner: the ship carries a planet scanner, as its last
	// status with gear showed.
	planetScanner bool
	// prices are the last price per unit paid for a product at a port,
	// so a later "max" buy there fits the credits.
	prices map[priceKey]float64
	// hag follows the session's haggling for the "exact" haggle.
	hag tracker
	// question is the port's quantity or offer question the game waits
	// at, from the last turn; nil at any other prompt (haggle starts
	// from it).
	question *events.Trade
	// swipeDigits is how many digits the steal prompt reads, learned
	// from its echo; 0 until known (swipeCap).
	swipeDigits int
	// terra is the colonists Terra has ready to leave, from the landing
	// text; nil when not on Terra.
	terra *int
	// warps is the universe's warps, read as the session started, for
	// the warp_map action (warpmap.go); nil when unreadable.
	warps *events.WarpMap
}

type priceKey struct {
	sector  int
	product string
}

// Actions is 1.03d's events.Actions.
type Actions struct{ st *state }

func newActions() *Actions {
	return &Actions{st: &state{prices: map[priceKey]float64{}}}
}

// Turn keeps the state up to date.
func (a *Actions) Turn(t *events.Turn, evs []events.Semantic) {
	st := a.st
	st.learnSwipe(strings.TrimSpace(st.prompt.Line), t)
	st.prompt = t.Prompt
	if t.Prompt.Kind != events.PromptPortHaggle || t.Keys == "" || strings.ContainsAny(t.Keys, "\r\n") {
		// Kept over turns of the player typing (or erasing) an answer:
		// the port still asks the same; haggle checks what is typed.
		st.question = nil
	}
	if t.Prompt.Kind == events.PromptCommand {
		st.planet, st.guard, st.terra = nil, nil, nil // back in space
	}
	if m := terraColonistsRe.FindStringSubmatch(t.Text); m != nil {
		n, _ := strconv.Atoi(strings.ReplaceAll(m[1], ",", ""))
		st.terra = &n
	}
	for _, e := range evs {
		switch e := e.(type) {
		case *events.Status:
			if e.Sector != nil {
				st.sector = *e.Sector
			}
			if e.Credits != nil {
				st.credits = e.Credits
			}
			if e.Gear != nil {
				st.planetScanner = e.Gear.PlanetScanner
			}
		case *events.Sector:
			st.view, st.sector = e, e.Sector
		case *events.Encounter:
			if e.Kind == "planet" {
				st.guard = e
			}
		case *events.PlanetInfo:
			// A copy: planetMoved changes its amounts.
			pl := *e
			pl.Products = slices.Clone(e.Products)
			if e.Fighters != nil {
				f := *e.Fighters
				pl.Fighters = &f
			}
			st.planet = &pl
		case *events.Notice:
			st.planetMoved(e)
		case *events.Trade:
			st.hag.trade(e, st.sector, st.credits)
			st.question = nil
			if t.Prompt.Kind == events.PromptPortHaggle && (e.Step == events.TradeQuantity || e.Step == events.TradeOffer) {
				st.question = e
			}
			if e.Step == events.TradeDone && e.Side == "buy" && e.Sector != nil &&
				e.Quantity != nil && *e.Quantity > 0 && e.Price != nil {
				st.prices[priceKey{*e.Sector, e.Product}] = float64(*e.Price) / float64(*e.Quantity)
			}
		}
	}
}

// New makes the actor for a do command.
func (a *Actions) New(action string, line []byte) (events.Actor, error) {
	var args struct {
		Sector    *int            `json:"sector"`
		Transwarp bool            `json:"transwarp"`
		Avoided   bool            `json:"avoided"`
		To        *int            `json:"to"`
		From      *int            `json:"from"`
		Planet    *int            `json:"planet"`
		Item      string          `json:"item"`
		Count     json.RawMessage `json:"count"`
		Mode      string          `json:"mode"`
		Buy       json.RawMessage `json:"buy"`
		Sell      json.RawMessage `json:"sell"`
		Haggle    string          `json:"haggle"`
		// Thievery, combat and equipment.
		Product  string          `json:"product"`
		Credits  json.RawMessage `json:"credits"`
		Who      string          `json:"who"`
		Body     string          `json:"body"`
		Name     string          `json:"name"`
		By       string          `json:"by"`
		Kind     string          `json:"kind"`
		Ship     string          `json:"ship"`
		Alias    string          `json:"alias"`
		Clear    bool            `json:"clear"`
		Deposit  json.RawMessage `json:"deposit"`
		Withdraw json.RawMessage `json:"withdraw"`
		Fighters json.RawMessage `json:"fighters"`
		Rounds   *int            `json:"rounds"`
		Items    json.RawMessage `json:"items"`
		Take     json.RawMessage `json:"take"`
		Leave    json.RawMessage `json:"leave"`
		Corp     bool            `json:"corp"`
	}
	if err := json.Unmarshal(line, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %v", err)
	}
	st := a.st
	switch action {
	case "move":
		if args.Sector == nil || *args.Sector <= 0 {
			return nil, errors.New("move needs a sector")
		}
		return &move{st: st, to: *args.Sector, transwarp: args.Transwarp, intoAvoided: args.Avoided}, nil
	case "plot":
		if args.To == nil || *args.To <= 0 {
			return nil, errors.New("plot needs to")
		}
		return &plot{st: st, to: *args.To, from: args.From}, nil
	case "trade":
		return newTrade(st, args.Buy, args.Sell, args.Haggle)
	case "land":
		return &land{st: st, planet: args.Planet, name: args.Name}, nil
	case "warp_map":
		if st.warps == nil {
			return nil, errors.New("warp_map: this game's warps can't be read")
		}
		return &warpMapAct{m: st.warps}, nil
	case "planet_scan":
		return &planetScan{st: st}, nil
	case "liftoff":
		// L leaves a planet; Q leaves Terra's colonists menu.
		return &keyed{st: st, start: []string{events.PromptPlanet, events.PromptMenu}, keys: "q",
			planetKeys: "l"}, nil
	case "deploy":
		// 0 is a count (take every fighter back); absent is not.
		var n *int
		if len(args.Count) > 0 && json.Unmarshal(args.Count, &n) != nil {
			return nil, errors.New("deploy count: want a number")
		}
		return newDeploy(st, args.Item, n, args.Mode)
	case "steal":
		n, err := number(args.Count, "count", true)
		if err != nil {
			return nil, err
		}
		return newSteal(st, args.Product, n)
	case "rob":
		n, err := number(args.Credits, "credits", true)
		if err != nil || n == 0 {
			return nil, errors.New("rob needs credits above 0, or \"max\"")
		}
		return &rob{st: st, credits: n}, nil
	case "attack", "attack_port":
		n, err := number(args.Fighters, "fighters", true)
		if err != nil || n == 0 {
			return nil, errors.New(action + " needs fighters above 0, or \"max\"")
		}
		if action == "attack" {
			return &attack{st: st, who: args.Who, fighters: n}, nil
		}
		rounds := 1
		if args.Rounds != nil {
			rounds = *args.Rounds
		}
		if rounds < 1 {
			return nil, errors.New("attack_port rounds must be at least 1")
		}
		return &attackPort{st: st, fighters: n, rounds: rounds}, nil
	case "buy":
		return newBuy(st, args.Items)
	case "mail":
		return newMail(st, args.Who, args.Body)
	case "announce":
		return newAnnounce(st, args.Body)
	case "genesis":
		return newGenesis(st, args.Name, args.Corp)
	case "claim":
		return &claim{st: st, corp: args.Corp}, nil
	case "rankings":
		return newRankings(st, args.By)
	case "scan":
		return newScan(st, args.Kind)
	case "probe":
		if args.Sector == nil || *args.Sector <= 0 {
			return nil, fmt.Errorf("probe needs sector")
		}
		return &probe{st: st, sector: *args.Sector}, nil
	case "photon":
		if args.Sector == nil || *args.Sector <= 0 {
			return nil, fmt.Errorf("photon needs sector")
		}
		return &photon{st: st, sector: *args.Sector}, nil
	case "bank":
		return newBank(st, args.Deposit, args.Withdraw)
	case "ship_specs":
		return newShipSpecs(st), nil
	case "buy_ship":
		return newBuyShip(st, args.Ship, args.Name)
	case "login":
		return newLogin(st, args.Ship, args.Alias)
	case "look":
		return &display{st: st, key: "d", want: isSector}, nil
	case "info":
		return &display{st: st, key: "i", want: isStatus}, nil
	case "game_status":
		return &display{st: st, key: "v", want: isGame}, nil
	case "deployed":
		return &display{st: st, key: "g", want: isDeployed}, nil
	case "port_report", "warps":
		if args.Sector == nil || *args.Sector <= 0 {
			return nil, fmt.Errorf("%s needs sector", action)
		}
		if action == "warps" {
			return warps(st, *args.Sector), nil
		}
		return portReport(st, *args.Sector), nil
	case "explored":
		return explored(st), nil
	case "avoid":
		return avoid(st, args.Sector, args.Clear)
	case "escape":
		return &escape{st: st}, nil
	case "planet":
		return newPlanet(st, args.Take, args.Leave)
	case "retreat":
		return &keyed{st: st, start: []string{events.PromptMenu}, keys: "r", standoff: true, hailKeys: "f"}, nil
	case "surrender":
		return &keyed{st: st, start: []string{events.PromptMenu}, hailKeys: "s", hailOnly: true}, nil
	case "pay_toll":
		return &payToll{st: st}, nil
	case "jettison":
		return &jettison{}, nil
	case "destroy_planet":
		return &destroyPlanet{}, nil
	}
	if f := moreActions[action]; f != nil {
		return f(st, line)
	}
	return nil, fmt.Errorf("unknown action %q", action)
}

// number reads an argument that is a number, or "max" when orMax.
// Absent, it is 0.
func number(raw json.RawMessage, name string, orMax bool) (amount, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, nil
	}
	var n int
	if json.Unmarshal(raw, &n) == nil && n >= 0 {
		return amount(n), nil
	}
	var s string
	if orMax && json.Unmarshal(raw, &s) == nil && s == "max" {
		return most, nil
	}
	if orMax {
		return 0, fmt.Errorf("%s: want a number or \"max\"", name)
	}
	return 0, fmt.Errorf("%s: want a number", name)
}

// Results.

func ok() events.Step { return events.Step{Done: &events.Done{OK: true}} }

func fail(reason, msg string) events.Step {
	return events.Step{Done: &events.Done{Reason: reason, Error: msg}}
}

// unexpected stops at a prompt the actor does not know; the game waits
// there.
func unexpected(t *events.Turn) events.Step {
	if strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), hailPrompt) {
		// A Ferrengi warps in and hails whatever the player is doing
		// (seen mid-haggle, after a toll, at the computer): the
		// action is stopped, as a move is, and the hail is the
		// caller's to answer.
		return fail(events.ReasonBlocked, "a ship hails the ship")
	}
	return fail(events.ReasonUnexpected, fmt.Sprintf("unexpected %s prompt %q", t.Prompt.Kind, t.Prompt.Line))
}

func keys(k string) events.Step { return events.Step{Keys: k} }

// noticeOf returns the turn's first notice of kind, or nil.
func noticeOf(evs []events.Semantic, kind string) *events.Notice {
	for _, e := range evs {
		if n, ok := e.(*events.Notice); ok && n.Kind == kind {
			return n
		}
	}
	return nil
}

// said returns the last line the game printed before its prompt, to
// tell a person why an action stopped.
func said(t *events.Turn) string {
	ls := strings.Split(strings.TrimRight(t.Text, " \r\n"), "\n")
	for i := len(ls) - 2; i >= 0; i-- {
		if l := strings.TrimSpace(ls[i]); l != "" {
			return l
		}
	}
	return ""
}

// atStandoff reports whether the game waits at the encounter prompt.
func atStandoff(st *state) bool {
	return strings.HasPrefix(strings.TrimSpace(st.prompt.Line), "Option? (A,D,I,R")
}

// hailPrompt is a ship (a Ferrengi) hailing the player's ship.
const hailPrompt = "Choose your action, Captain : (F)lee"

// atHail reports whether a ship's hail waits for an answer.
func atHail(st *state) bool { return strings.HasPrefix(strings.TrimSpace(st.prompt.Line), hailPrompt) }

// hailed ends an action that met a ship's hail: blocked in the sector,
// the hail's encounter the caller's to answer.
func hailed(st *state) events.Step {
	s := fail(events.ReasonBlocked, "a ship hails the ship")
	s.Done.Sector = events.Ptr(st.sector)
	return s
}

// keyed is an action of one key that ends at the command prompt:
// liftoff (Q on a planet, or Terra's colonists menu) and retreat (R at
// the encounter prompt).
type keyed struct {
	st       *state
	start    []string
	keys     string
	standoff bool // only at the encounter prompt
	// planetKeys, if set, are typed instead of keys at the planet prompt.
	planetKeys string
	// hailKeys, if set, are typed at a ship's hail; hailOnly: only there.
	hailKeys string
	hailOnly bool
	typed    bool
}

func (k *keyed) Start() []string { return k.start }

func (k *keyed) Step(t *events.Turn, evs []events.Semantic) events.Step {
	switch {
	case t == nil && k.hailKeys != "" && atHail(k.st):
		k.typed = true
		return keys(k.hailKeys)
	case t == nil && k.hailOnly:
		return fail(events.ReasonUnexpected, "no ship is hailing")
	case t == nil && k.standoff && !atStandoff(k.st) && !atPlanetGuard(k.st):
		return fail(events.ReasonUnexpected, "not stopped by fighters")
	case t == nil:
		k.typed = true
		if k.planetKeys != "" && k.st.prompt.Kind == events.PromptPlanet {
			return keys(k.planetKeys)
		}
		return keys(k.keys)
	case t.Prompt.Kind == events.PromptCommand:
		s := ok()
		s.Done.Sector = events.Ptr(k.st.sector)
		return s
	case t.Prompt.Kind == events.PromptPause:
		return keys("\r")
	case k.typed && autopilotAsks(t):
		return keys("y")
	case k.typed && strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), clearAvoids):
		// A retreat on a course: the game avoids the sector retreated
		// from and plots the rest of the course again; around the
		// avoided sectors there may be none (measured December 2026,
		// from a dead end). Clearing them is never the action's call.
		return keys("n")
	case k.typed && k.planetKeys != "" && (atStandoff(k.st) || atHail(k.st)):
		// Lifting off into fighters deployed while the trader slept in
		// its citadel (measured December 2026): stopped as a move is.
		s := fail(events.ReasonBlocked, "fighters stopped the ship")
		if atHail(k.st) {
			s = fail(events.ReasonBlocked, "a ship hails the ship")
		}
		s.Done.Sector = events.Ptr(k.st.sector)
		return s
	}
	if s, over := gameOver(t); over {
		return s
	}
	return unexpected(t)
}

// gameOver ends an action whose turn ends the session: an escape pod
// destroyed (retreating with no shields left, or warping into
// fighters) kills the trader, and the game goes straight back to the
// BBS ("You will have to start over from scratch tomorrow.").
func gameOver(t *events.Turn) (events.Step, bool) {
	if !strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), "Returning to a Door.sys BBS") {
		return events.Step{}, false
	}
	return fail(events.ReasonExited, said(t)), true
}

// autopilotAsks says whether the autopilot asks whether to stop in the
// sector: an encounter met on a course (the move stopped there, blocked)
// was answered, and the course would go on. The answering actions say
// yes, so they end at the command prompt as they do off a course, and
// the caller decides where to go next (measured December 2026: after a
// retreat the course would lead straight back into the fighters).
func autopilotAsks(t *events.Turn) bool {
	return t.Prompt.Kind == events.PromptMenu && strings.HasPrefix(strings.TrimSpace(t.Prompt.Line), "Stop in this sector")
}

// planetMoved keeps the planet's amounts and place up to date as products and
// fighters are taken and left, between its displays.
func (st *state) planetMoved(n *events.Notice) {
	pl := st.planet
	if n.Kind == "planet_warped" && n.Sector != nil {
		// The planet jumped, and the ship landed on it with it.
		st.sector = *n.Sector
		if pl != nil {
			pl.Sector = *n.Sector
		}
		return
	}
	if pl == nil || n.Count == nil || (n.Kind != "planet_take" && n.Kind != "planet_leave") {
		return
	}
	d := *n.Count
	if n.Kind == "planet_take" {
		d = -d
	}
	if n.Product == "fighters" && pl.Fighters != nil {
		pl.Fighters.Amount += d
	}
	for i := range pl.Products {
		if pl.Products[i].Product == n.Product {
			pl.Products[i].Amount += d
		}
	}
}
