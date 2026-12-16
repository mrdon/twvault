package assist

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// maxPairs is how many known pairs the menu lists.
const maxPairs = 8

// terra is Sol's sector, where colonists are taken on.
const terra = 1

func (h *helper) publish() {
	if h.show != nil {
		v := h.view()
		h.markStars(&v)
		h.markGroups(&v)
		h.show(v)
	}
}

func (h *helper) view() View {
	w := h.w
	v := View{Ready: h.ready(), Sector: w.Here, Open: h.open, Note: h.note.note, NoteKind: h.note.kind, Report: h.report,
		Settings: Settings{Keep: h.nb.Keep, Haggle: h.nb.haggle(), StopAt: h.nb.stopAt()}, Ship: ship(h.self),
		Port: h.port()}
	if e := h.errand; e != nil {
		r := &Running{Label: e.label(), Progress: e.progress(), Stopping: e.stopping()}
		// Keep turns is the player's own answer: not echoed here.
		if n := len(h.told); n > 0 {
			r.Progress = strings.TrimPrefix(r.Progress+", "+strings.TrimSuffix(h.told[n-1], "."), ", ")
		}
		v.Running = r
	}
	if h.atQuestion() {
		// Trading by hand at a port: only what runs there.
		v.add(SectionHere, "From here", []Item{h.haggleItem()})
		v.add(SectionScripts, "Scripts", h.writeItems())
		h.reportsAndSettings(&v)
		return v
	}
	if h.errand == nil && (h.prompt == events.PromptPortHaggle || h.midAnswer()) {
		// Mid-answer at a port's question or the command prompt: nothing
		// runs from here until the answer is in or erased (QA D2; QA:
		// "5" then Explore sent "5M"); writing a script, reports and
		// settings send nothing.
		v.add(SectionScripts, "Scripts", h.writeItems())
		h.reportsAndSettings(&v)
		return v
	}
	if h.errand == nil && (h.prompt == events.PromptPlanet || h.awayReady()) {
		// Landed, or at another prompt a script runs from: only scripts
		// start here (on_planet, runs_from), never an errand.
		v.add(SectionScripts, "Scripts", h.scriptItems())
		h.reportsAndSettings(&v)
		return v
	}
	scripts := h.scriptItems()
	hops := h.hopsFrom(w.Here)
	pairs := h.knownPairs(hops)
	planets := h.planets(hops)

	// What follows from where the player is: numbered, first.
	var here []Item
	// Every pair this port is in, by the hops to the other end (the
	// same for each, next door: then by its sector).
	var mine []world.Pair
	for _, p := range pairs {
		if (p.Buy == w.Here || p.Sell == w.Here) && !h.hazard(p.Buy) && !h.hazard(p.Sell) {
			mine = append(mine, p)
		}
	}
	other := func(p world.Pair) int { return p.Buy + p.Sell - w.Here }
	slices.SortStableFunc(mine, func(a, b world.Pair) int {
		return cmp.Or(cmp.Compare(hopsTo(hops, other(a)), hopsTo(hops, other(b))), cmp.Compare(other(a), other(b)))
	})
	for _, p := range mine {
		here = append(here, h.pairItem(p, hops, true))
	}
	here = append(here, h.tradeItems()...)
	if it, ok := h.ssmItem(); ok {
		here = append(here, it)
	}
	if it, ok := h.attackItem(); ok {
		here = append(here, it)
	}
	here = append(here, h.planetItems()...)
	if it, ok := h.scannerItem(); ok {
		here = append(here, it)
	}
	for _, p := range planets {
		if w.Here == terra || w.Here == p.Sector {
			it := h.colonizeItem(p, hops)
			it.Label = "Colonize " + p.Name // here: the sector is in the More
			here = append(here, it)
		}
	}
	// Again, unless it would repeat what is already offered here.
	// Nor when it would head for a hazard, or do nothing.
	if a := h.again; a != nil && !slices.ContainsFunc(here, func(it Item) bool { return it.ID == a.id }) && !h.againUseless() {
		here = append(here, Item{ID: "again", Label: "Again: " + a.label})
	}
	if path := h.unexplored(); path != nil {
		to := path[len(path)-1]
		here = append(here, Item{ID: "explore", Label: "Explore",
			Detail: fmt.Sprintf("→ %d (%s)", to, plural(len(path), "hop")) + h.blind(),
			More:   fmt.Sprintf("The nearest unexplored sector is %d, %s away; then the next nearest, and so on. ", to, plural(len(path), "hop")) + h.scanMore(),
			Asks:   h.exploreAsks()})
	}
	here = here[:min(len(here), 9)]
	for i := range here {
		here[i].Key = fmt.Sprint(i + 1)
	}
	v.add(SectionHere, "From here", here)

	// Scripts take their keys from the end of the list; the lists take
	// what is left from the start.
	keys := slices.DeleteFunc(listKeys(), func(k string) bool {
		return slices.ContainsFunc(scripts, func(it Item) bool { return it.Key == k })
	})
	var items []Item
	// Only pairs that trade both ways: a one-way pair wastes every
	// other trip, and a long list buried the rest of the panel.
	twoWay := slices.DeleteFunc(slices.Clone(pairs), func(p world.Pair) bool { return p.Back == "" })
	for _, p := range twoWay[:min(len(twoWay), maxPairs)] {
		if len(keys) == 0 {
			break // many scripts can hold every key
		}
		it := h.pairItem(p, hops, false)
		it.Key, keys = keys[0], keys[1:]
		items = append(items, it)
	}
	v.add(SectionPairs, "Pairs", items)
	items = nil
	for _, p := range planets {
		if len(keys) == 0 {
			break
		}
		it := h.colonizeItem(p, hops)
		it.Key, keys = keys[0], keys[1:]
		items = append(items, it)
	}
	if it, ok := h.moveColonistsItem(&picks{h: h, hops: hops}); ok && h.prompt == events.PromptCommand {
		items = append(items, it)
	}
	v.add(SectionPlanets, "Planets", items)

	commands := []Item{
		{ID: "goto", Key: "G", Label: "Go to", More: "Fly the game's course to a sector a warp at a time; refuses one through a known hazard. " + h.scanMore(),
			Asks: []Ask{{Prompt: "Sector"}, h.keepAsk()}},
		{ID: "smartmove", Key: "M", Label: "Smart move", Detail: strings.TrimPrefix(h.blind(), " · "),
			More: "Fly to a sector a warp at a time, density-scanning before each warp, and stop if the next sector's density isn't what its port and planets explain.",
			Asks: []Ask{{Prompt: "Sector"}, h.keepAsk()}},
		{ID: "explore", Key: "X", Label: "Explore", Detail: strings.TrimPrefix(h.blind(), " · "),
			More: "The nearest unexplored sectors, one after another. " + h.scanMore(),
			Asks: h.exploreAsks()},
	}
	if it, ok := h.probeItem(); ok {
		commands = append(commands, it)
	}
	if it, ok := h.probeSweepItem(); ok {
		commands = append(commands, it)
	}
	if it, ok := h.bustItem(); ok {
		commands = append(commands, it)
	}
	v.add(SectionCommands, "Commands", commands)
	v.add(SectionScripts, "Scripts", scripts)
	h.reportsAndSettings(&v)
	return v
}

// reportsAndSettings adds the sections that run anywhere: they send
// the game nothing (Path may plot, from the command prompt only).
func (h *helper) reportsAndSettings(v *View) {
	v.add(SectionReports, "Reports", []Item{
		{ID: "path", Key: "P", Label: "Path to", More: "The known route to a sector, avoiding hazards.",
			Asks: []Ask{{Prompt: "Sector"}}},
		{ID: "ports", Key: "R", Label: "Ports", More: "Ports you know: what they trade, how full, how far."},
		{ID: "deadends", Key: "D", Label: "Dead ends", More: "Dead ends and tunnels you know: good places to hide or guard."},
		// No key: keys are moving to starred items only.
		{ID: "tradepairs", Label: "Trading pairs", More: "Every port pair you know, two-way first: what each way trades, how full, how far."},
		{ID: "ssmpairs", Key: "T", Label: "SSM pairs", More: "Ports a warp apart, both ways, that both buy equipment: for sell-steal-move."},
		{ID: "hazards", Key: "Z", Label: "Hazards", More: "Sectors the helper keeps out of, and why."},
		h.readItem(),
	})
	v.add(SectionSettings, "Settings", []Item{
		{ID: "haggle", Key: "H", Label: "Haggle: " + haggleName(h.nb.haggle()),
			More: "How the helper's trades haggle: best is EP's Perfect Haggle, Elder Prophet's: it works out the port's hidden price from its offers and bids it; quick takes the first price.",
			Asks: []Ask{{Prompt: "Haggle", Default: h.nb.haggle(), Choices: []string{haggleBest, haggleQuick}}}},
		{ID: "stopat", Key: "C", Label: fmt.Sprintf("Stop at: %d%%", h.nb.stopAt()),
			More: fmt.Sprintf("Pair trades stop when a port drops below this %% of its most, or can't fill a load. Ports here regrow %d%% a day.", h.w.RegrowPercent()),
			Asks: []Ask{{Prompt: "Stop at %", Default: fmt.Sprint(h.nb.stopAt())}}},
		{ID: "forget", Key: "U", Label: "Forget hazard", More: "Let errands into a sector the Hazards report lists again; for a busted port, Sell-steal-move works it again.",
			Asks: []Ask{{Prompt: "Sector"}}},
		h.noteItem(),
	})
}

func (v *View) add(id, title string, items []Item) {
	for i := range items {
		items[i].Anytime = !sends(items[i].ID)
	}
	if len(items) > 0 {
		v.Sections = append(v.Sections, Section{ID: id, Title: title, Items: items})
	}
}

// ship is the player's own state, for a front end's sidebar.
func ship(w *world.World) *Ship {
	s := w.Status
	if s.Sector == nil && s.Turns == nil && s.Credits == nil && s.Holds == nil {
		return nil
	}
	// A copy: the View goes to a front end on another goroutine.
	var cargo *events.Cargo
	if s.Cargo != nil {
		c := *s.Cargo
		cargo = &c
	}
	return &Ship{Sector: s.Sector, Turns: s.Turns, Credits: s.Credits, Holds: s.Holds,
		HoldsEmpty: s.HoldsEmpty, Cargo: cargo, Colonists: s.Colonists, Fighters: s.Fighters,
		Shields: s.Shields, Alignment: s.Alignment, Experience: s.Experience, ShipType: s.ShipType}
}

func (h *helper) keepAsk() Ask {
	return Ask{Prompt: "Keep turns", Default: fmt.Sprint(h.nb.Keep), More: "Stop before the turns left drop below this."}
}

func (h *helper) exploreAsks() []Ask {
	// Go blind? first: No ends the questions there (Ends), rather than
	// asking the rest of an errand that won't run (QA).
	var asks []Ask
	if h.noScannerKnown() {
		asks = append(asks, Ask{Prompt: "No scanner. Go blind?", Default: "No", Choices: []string{"Yes", "No"},
			Ends: []string{"No"}, More: "Warp into unseen sectors with no density scan first."})
	}
	return append(asks, Ask{Prompt: "Sectors", Default: fmt.Sprint(h.lastCount(lastExplore, defaultExplore))}, h.keepAsk())
}

// scanMore says how errands look ahead, for a More.
func (h *helper) scanMore() string {
	switch {
	case h.scanner() != "":
		return "Density-scans before each warp (no turn) and keeps out of suspect sectors."
	case h.noScannerKnown():
		return "No long range scanner: it warps in blind. A density scanner is 2,000 cr at the StarDock."
	}
	return "Scans ahead if the ship has a long range scanner."
}

// blind is the warning an Explore item carries with no scanner aboard.
func (h *helper) blind() string {
	if h.noScannerKnown() {
		return " · no scanner"
	}
	return ""
}

// pairItem offers to trade a pair: from here (in the "here" section)
// "Pair ⇄ 3", the other end; in the list "3 ⇄ 2". The detail is what
// it trades and, tersely, anything wrong with it; not the settings the
// player already chose.
func (h *helper) pairItem(p world.Pair, hops map[int]int, here bool) Item {
	label := fmt.Sprintf("%d ⇄ %d", p.Buy, p.Sell)
	if here {
		label = fmt.Sprintf("Pair ⇄ %d", p.Buy+p.Sell-h.w.Here)
	}
	detail := product(p.Product)
	if p.Back != "" {
		detail += " / " + product(p.Back)
	}
	more := fmt.Sprintf("Buy %s at %d, sell it at %d", product(p.Product), p.Buy, p.Sell)
	if p.Back != "" {
		more += fmt.Sprintf("; %s back", product(p.Back))
	}
	more += "."
	n := min(hopsTo(hops, p.Buy), hopsTo(hops, p.Sell))
	switch {
	case h.hazard(p.Buy) || h.hazard(p.Sell):
		detail += " · avoided" // listed, as a fact; it won't run
		more += " A port of it is a hazard: the helper won't go there."
	case n == unreachable:
		detail += " · no route" // the game's autopilot may still find one
		more += " No known route there; the game's autopilot may find one."
	default:
		if p.Unsure {
			detail += " · warp back unknown"
			more += " Seen by holo scan: the warp back isn't known yet."
		}
		detail += h.lowTag(p)
		if n > 0 {
			detail += " · " + plural(n, "hop")
			more += " " + plural(n, "hop") + " away."
		}
		more += h.pairStock(p)
	}
	return Item{ID: fmt.Sprintf("pair:%d:%d", p.Buy, p.Sell), Label: label, Detail: detail, More: more,
		Asks: []Ask{{Prompt: "Rounds", Default: fmt.Sprint(h.lastCount(lastRounds, defaultRounds)), More: "Round trips: a round is a sale at the far port."},
			{Prompt: "Stop at %", Default: fmt.Sprint(h.nb.stopAt()), More: "Stop when a port drops below this % of its most."},
			h.keepAsk()}}
}

// planets is the player's own planets the notebook knows, nearest
// first. Only its own planet events put one there (world.Estate).
func (h *helper) planets(hops map[int]int) []world.Planet {
	var out []world.Planet
	for _, p := range h.w.Estate.Planets {
		out = append(out, *p)
	}
	slices.SortStableFunc(out, func(a, b world.Planet) int {
		return cmp.Or(cmp.Compare(hopsTo(hops, a.Sector), hopsTo(hops, b.Sector)), cmp.Compare(a.Sector, b.Sector),
			cmp.Compare(a.Name, b.Name))
	})
	return out
}

func (h *helper) colonizeItem(p world.Planet, hops map[int]int) Item {
	var where, more []string
	for _, s := range []struct {
		name string
		n    int
	}{{"Terra", hopsTo(hops, terra)}, {p.Name, hopsTo(hops, p.Sector)}} {
		if s.n == unreachable {
			where = append(where, s.name+" no route")
			more = append(more, s.name+": no known route")
		} else {
			where = append(where, fmt.Sprintf("%s %d", s.name, s.n))
			more = append(more, s.name+": "+plural(s.n, "hop"))
		}
	}
	return Item{ID: fmt.Sprintf("colonize:%d:%d:%s", p.Sector, p.Number, p.Name),
		Label: fmt.Sprintf("Colonize %s (%d)", p.Name, p.Sector), Detail: strings.Join(where, ", ") + " hops",
		More: fmt.Sprintf("Ferry colonists from Terra to %s in sector %d, trip after trip. %s.", p.Name, p.Sector,
			strings.Join(more, ", ")),
		Asks: []Ask{{Prompt: "Trips", Default: fmt.Sprint(h.nb.trips())},
			{Prompt: "Work on", Default: product(h.nb.group()), Choices: groupChoices(),
				More: "The planet's production the colonists work on."}, h.keepAsk()}}
}

// knownPairs is the pairs the player knows, each once (a pair that
// trades both ways is listed from either end), nearest first: a fact
// about the map, not advice on which pays best.
func (h *helper) knownPairs(hops map[int]int) []world.Pair {
	return uniquePairs(h.w.SeenPairs(), hops)
}

// uniquePairs keeps each pair of ports once, nearest first.
func uniquePairs(pairs []world.Pair, hops map[int]int) []world.Pair {
	seen := map[[2]int]bool{}
	var out []world.Pair
	for _, p := range pairs {
		k := [2]int{min(p.Buy, p.Sell), max(p.Buy, p.Sell)}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, p)
	}
	slices.SortStableFunc(out, func(a, b world.Pair) int {
		return cmp.Or(cmp.Compare(min(hopsTo(hops, a.Buy), hopsTo(hops, a.Sell)), min(hopsTo(hops, b.Buy), hopsTo(hops, b.Sell))),
			cmp.Compare(min(a.Buy, a.Sell), min(b.Buy, b.Sell)))
	})
	return out
}

// pairOf finds the known pair of two sectors, either way round.
func (h *helper) pairOf(a, b int) (world.Pair, bool) {
	for _, p := range h.w.SeenPairs() {
		if p.Buy == a && p.Sell == b || p.Buy == b && p.Sell == a {
			return p, true
		}
	}
	return world.Pair{}, false
}

// unreachable sorts after every reachable distance.
const unreachable = 1 << 20

func hopsTo(hops map[int]int, s int) int {
	if n, ok := hops[s]; ok {
		return n
	}
	return unreachable
}

// warpsOf is a sector's warps out: as displayed, or else as the game's
// warp map has them, or else the courses seen to leave it (the
// autopilot flies through sectors without displaying them; assist.go
// learnCourse).
func warpsOf(w *world.World, s int) []int {
	ws := slices.Clone(w.Warps(s))
	slices.Sort(ws)
	return ws
}

// routes is a breadth-first search over the warps the player knows:
// hops to every sector reachable from from, and each one's previous
// sector on a shortest route (ties to the lower sector). Sectors the
// ship was hurt in, or the game avoids, are never on a route.
func (h *helper) routes(from int) (hops, prev map[int]int) {
	w := h.w
	if from == 0 {
		return nil, nil
	}
	hops, prev = map[int]int{from: 0}, map[int]int{}
	queue := []int{from}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		for _, n := range warpsOf(w, s) {
			if _, ok := hops[n]; !ok && !h.unsafe(n) {
				hops[n], prev[n] = hops[s]+1, s
				queue = append(queue, n)
			}
		}
	}
	return hops, prev
}

func (h *helper) hopsFrom(from int) map[int]int {
	hops, _ := h.routes(from)
	return hops
}

// route is the known route from one sector to another, both included,
// or nil.
func (h *helper) route(from, to int) []int {
	hops, prev := h.routes(from)
	if _, ok := hops[to]; !ok {
		return nil
	}
	path := []int{to}
	for s := to; s != from; {
		s = prev[s]
		path = append([]int{s}, path...)
	}
	return path
}

// product names a product as the game does.
func product(p string) string {
	words := strings.Split(p, "_")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return strings.Join(words, " ")
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return num(n) + " " + what + "s"
}

// num writes a count with thousands separators, as the game does.
func num(n int) string { return strings.TrimPrefix(signed(int64(n)), "+") }

// againUseless says whether Again would head for a hazard, go to
// where the ship already is, or repeat a trade at a port.
func (h *helper) againUseless() bool {
	a := h.again
	var x, y int
	switch {
	case a.id == "trade" || strings.HasPrefix(a.id, "tradeto:"):
		// Its own items say what trading here does; Again would only
		// repeat one, or trade at a port it doesn't fit.
		return true
	case strings.HasPrefix(a.id, "pair:"):
		if _, err := fmt.Sscanf(a.id, "pair:%d:%d", &x, &y); err == nil {
			return h.hazard(x) || h.hazard(y)
		}
	case a.id == "goto":
		if n, err := h.sector(answer(a.answers, 0)); err == nil {
			return h.hazard(n) || n == h.w.Here
		}
	}
	return false
}

// haggleName is the haggle setting as the menu shows it. Best is Elder
// Prophet's Perfect Haggle (Mombot's ephaggle), which the exact haggle
// follows: his name stays on it.
func haggleName(mode string) string {
	if mode == haggleBest {
		return "EP's Perfect Haggle"
	}
	return mode
}
