package tw103d

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// planetOp is one move between the ship and the planet landed on.
type planetOp struct {
	side    string // take, leave
	product string // fuel_ore, organics, equipment, colonists, fighters
	group   string // colonists on a planet: the production they work
	n       amount
}

func (o planetOp) String() string {
	if o.group != "" {
		return fmt.Sprintf("%s %s (%s)", o.side, o.product, o.group)
	}
	return o.side + " " + o.product
}

// planetGoods are what can be moved, in the order they are moved.
var planetGoods = []string{"fuel_ore", "organics", "equipment", "colonists", "fighters"}

// planet takes and leaves products, colonists and fighters on the
// planet the ship has landed on: leaving first, to free holds. On Terra
// (its colonists menu) it takes or leaves colonists, and the game
// lifts off after.
type planet struct {
	st    *state
	ops   []planetOp // still to do
	cur   *planetOp
	terra bool
	ready *int // Terra's colonists ready to leave, when taking them
	moved []events.MoveResult
	tried []planetOp
}

func newPlanet(st *state, take, leave json.RawMessage) (events.Actor, error) {
	p := &planet{st: st}
	for _, side := range []struct {
		name string
		raw  json.RawMessage
		word string
	}{{"leave", leave, "all"}, {"take", take, "max"}} {
		ops, err := planetOps(side.name, side.raw, side.word)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", side.name, err)
		}
		p.ops = append(p.ops, ops...)
	}
	if len(p.ops) == 0 {
		return nil, fmt.Errorf("planet needs take or leave")
	}
	return p, nil
}

// planetOps reads {"fuel_ore": 10, "colonists": {"organics": "all"},
// "fighters": "max"}. Colonists are an amount on Terra, and by
// production group on a planet.
func planetOps(side string, raw json.RawMessage, word string) ([]planetOp, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("not an object")
	}
	var out []planetOp
	for _, good := range planetGoods {
		v, ok := m[good]
		if !ok {
			continue
		}
		delete(m, good)
		var groups map[string]json.RawMessage
		if good == "colonists" && json.Unmarshal(v, &groups) == nil {
			for _, g := range products {
				gv, ok := groups[g]
				if !ok {
					continue
				}
				delete(groups, g)
				n, err := planetAmount(gv, word)
				if err != nil {
					return nil, fmt.Errorf("colonists %s: %v", g, err)
				}
				out = append(out, planetOp{side: side, product: good, group: g, n: n})
			}
			for g := range groups {
				return nil, fmt.Errorf("colonists: unknown production %q", g)
			}
			continue
		}
		n, err := planetAmount(v, word)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", good, err)
		}
		out = append(out, planetOp{side: side, product: good, n: n})
	}
	for k := range m {
		return nil, fmt.Errorf("unknown %q", k)
	}
	return out, nil
}

func planetAmount(raw json.RawMessage, word string) (amount, error) {
	var n int
	var s string
	switch {
	case json.Unmarshal(raw, &n) == nil && n > 0:
		return amount(n), nil
	case json.Unmarshal(raw, &s) == nil && (s == "max" || s == "all"):
		return most, nil
	}
	return 0, fmt.Errorf("want a number above 0 or %q", word)
}

func (p *planet) Start() []string { return []string{events.PromptPlanet, events.PromptMenu} }

var (
	terraMenuRe = regexp.MustCompile(`^Do you wish to \(L\)eave or \(T\)ake Colonists\?`)
	// Landing on Terra: "There are currently 19 colonists ready to
	// leave Terra." Taking's default is the empty holds, however few
	// are ready, and more than Terra has moves none ("There aren't
	// that many on Terra!").
	terraColonistsRe = regexp.MustCompile(`There are currently ([\d,]+) colonists ready to leave Terra\.`)
	// "How many holds of Fuel Ore do you want to take ([36] empty
	// holds) ?", "How many Fighters do you want to leave (2500 on
	// board) [2500] ?": the default is the most there is room for, or
	// the ship has.
	planetCountRe = regexp.MustCompile(`^How many (?:Fighters|groups of Colonists|holds of .+?) do you want to (?:take|leave)\b.*?\[([\d,]+)\]`)
	// The fighters' choice is typed, then Enter: "Do you wish to (L)eave
	// or (T)ake Fighters? [T] (Q to Exit) L".
	fighterChoiceRe = regexp.MustCompile(`^Do you wish to \(L\)eave or \(T\)ake Fighters\?.*\)\s*([LT])$`)
)

func (p *planet) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		return p.begin()
	}
	for _, e := range evs {
		n, ok := e.(*events.Notice)
		if !ok || p.cur == nil || n.Count == nil || n.Kind != "planet_"+p.cur.side || n.Product != p.cur.product {
			continue
		}
		p.moved = append(p.moved, events.MoveResult{Product: n.Product, Side: p.cur.side,
			Count: *n.Count, Group: p.cur.group})
		p.colonistsMoved(*n.Count)
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptPlanet:
		return p.next()
	case events.PromptYesNo:
		if strings.HasPrefix(strings.ToLower(line), "display planet?") && p.cur != nil {
			return keys("n")
		}
	case events.PromptMenu:
		switch {
		case p.cur == nil:
		case strings.HasPrefix(line, "(L)eave or (T)ake Product?"),
			strings.HasPrefix(line, "(L)eave or (T)ake Colonists?"),
			terraMenuRe.MatchString(line) && p.terra:
			return keys(p.cur.side[:1])
		case fighterChoiceRe.MatchString(line):
			return keys("\r")
		case strings.HasPrefix(line, "Do you wish to (L)eave or (T)ake Fighters?"):
			return keys(p.cur.side[:1])
		case strings.HasPrefix(line, "(1)Ore, (2)Org or (3)Equipment"):
			g := p.cur.product
			if g == "colonists" {
				g = p.cur.group
			}
			return keys(strconv.Itoa(slices.Index(products, g) + 1))
		}
	case events.PromptNumber:
		if m := planetCountRe.FindStringSubmatch(line); m != nil && p.cur != nil {
			return keys(p.count(m[1]))
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		// Terra lifts off once the colonists are aboard.
		if p.terra {
			return p.end()
		}
	}
	return unexpected(t)
}

// begin checks the ship is on a planet, and that Terra is only asked
// for colonists.
func (p *planet) begin() events.Step {
	switch {
	case p.st.prompt.Kind == events.PromptPlanet:
		for _, op := range p.ops {
			if op.product == "colonists" && op.group == "" {
				return fail(events.ReasonRefused, `colonists on a planet need a production group: {"colonists": {"fuel_ore": 10}}`)
			}
		}
		return p.next()
	case terraMenuRe.MatchString(strings.TrimSpace(p.st.prompt.Line)):
		if len(p.ops) != 1 || p.ops[0].product != "colonists" || p.ops[0].group != "" {
			return fail(events.ReasonRefused, "Terra only takes or leaves colonists, one at a time, with no production group")
		}
		p.terra = true
		p.cur, p.ops = &p.ops[0], nil
		p.tried = append(p.tried, *p.cur)
		return keys(p.cur.side[:1])
	}
	return fail(events.ReasonNoPlanet, "not landed on a planet")
}

// next starts the next move at the planet prompt, or ends.
func (p *planet) next() events.Step {
	if len(p.ops) == 0 {
		return p.end()
	}
	op := p.ops[0]
	p.cur, p.ops = &op, p.ops[1:]
	p.tried = append(p.tried, op)
	switch op.product {
	case "colonists":
		return keys("s")
	case "fighters":
		return keys("m")
	}
	return keys("t")
}

// count answers how many, given the game's default (the most there is
// room for, or on board).
func (p *planet) count(def string) string {
	d, _ := strconv.Atoi(strings.ReplaceAll(def, ",", ""))
	n := d
	if p.cur.n != most {
		n = min(int(p.cur.n), d)
	}
	// Taking more than the planet has does nothing: "There aren't that
	// many on the planet!"
	if have, ok := p.onPlanet(); ok && p.cur.side == "take" {
		n = min(n, have)
	}
	if p.terra && p.cur.side == "take" && p.st.terra != nil {
		p.ready = p.st.terra
		n = min(n, *p.ready)
	}
	if n == d {
		return "\r"
	}
	return fmt.Sprint(n, "\r")
}

// onPlanet is how much of the current good the planet's last display
// showed.
func (p *planet) onPlanet() (int, bool) {
	pl := p.st.planet
	if pl == nil {
		return 0, false
	}
	if p.cur.product == "fighters" {
		if pl.Fighters == nil {
			return 0, false
		}
		return pl.Fighters.Amount, true
	}
	for _, it := range pl.Products {
		switch {
		case p.cur.product == "colonists" && it.Product == p.cur.group && it.Colonists != nil:
			return *it.Colonists, true
		case it.Product == p.cur.product:
			return it.Amount, true
		}
	}
	return 0, false
}

// colonistsMoved keeps the planet's colonists in the current group up
// to date: the notice does not say which group they joined or left.
func (p *planet) colonistsMoved(n int) {
	pl := p.st.planet
	if pl == nil || p.cur.group == "" {
		return
	}
	if p.cur.side == "take" {
		n = -n
	}
	for i, it := range pl.Products {
		if it.Product == p.cur.group && it.Colonists != nil {
			c := *it.Colonists + n
			pl.Products[i].Colonists = &c
		}
	}
}

// end reports the moves.
func (p *planet) end() events.Step {
	var missed []string
	for _, op := range p.tried {
		if !slices.ContainsFunc(p.moved, func(m events.MoveResult) bool {
			return m.Product == op.product && m.Side == op.side && m.Group == op.group
		}) {
			missed = append(missed, op.String())
		}
	}
	s := ok()
	switch {
	case len(missed) > 0 && p.ready != nil && *p.ready == 0:
		s = fail(events.ReasonRefused, "Terra has no colonists ready to leave")
	case len(missed) > 0:
		s = fail(events.ReasonRefused, "not moved: "+strings.Join(missed, ", "))
	}
	s.Done.Moved = p.moved
	return s
}
