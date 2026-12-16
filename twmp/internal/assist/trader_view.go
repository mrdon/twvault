package assist

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// TraderView is the player's own trader data, read-only, for the model
// behind the helper's Claude items (Ask about the game, Ask for a
// script). It holds only what the helper already keeps for this player:
// their own status, and the ports, warps, pairs and hazards their own
// session showed them (fog of war), plus the game's warp map, which any
// player can plot (known_map.go), and the game's public record, as its
// pages show every member (game_view.go). Never other players' records, data
// files or anything the game didn't display: no names of other traders,
// planets or ports either, since another player could have written
// them to steer the model. Only the in-game helper supplies one; with
// no game attached (the scripts page) the model gets none.
//
// Each call is answered on the helper's goroutine, so it reads the
// notebook as it is now; ctx bounds the wait.
type TraderView interface {
	Status(ctx context.Context) (TraderStatus, error)
	// PortsNear is the known ports within maxHops of sector (0: here),
	// nearest first.
	PortsNear(ctx context.Context, sector, maxHops int) (KnownPorts, error)
	// Pairs is the known port pairs within maxHops of near (0: here).
	Pairs(ctx context.Context, near, maxHops int) (KnownPairs, error)
	// Path is the shortest known route between two sectors (from 0:
	// here).
	Path(ctx context.Context, from, to int) (KnownPath, error)
	Hazards(ctx context.Context) (KnownHazards, error)
	// KnownWarps is the known map within maxHops of sector (0: here):
	// each sector's warps and hops (known_map.go).
	KnownWarps(ctx context.Context, sector, maxHops int) (KnownWarps, error)
	// LastRuns is how the conversation's scripts last ran in this
	// session (runlog.go), newest first.
	LastRuns(ctx context.Context) (KnownRuns, error)
	// Victory is the game's win rules, its day and result, and the
	// player's own progress toward each win (game_view.go).
	Victory(ctx context.Context) (KnownVictory, error)
	// Rivals is the other traders as the player was shown them, by
	// handle, never name (rivals_view.go).
	Rivals(ctx context.Context) (KnownRivals, error)
	// Estate is the player's planets, fighters in space, bank,
	// corporation and gear (estate_view.go).
	Estate(ctx context.Context) (KnownEstate, error)
	// ProbePlan is where to send n ether probes from here, as a
	// script's probe_plan(n) with the default weights; launches >= 0
	// also ranks the launch sectors within that many hops
	// (probe_plan.go).
	ProbePlan(ctx context.Context, n, launches int) (KnownProbePlan, error)
}

// TraderStatus is the player's own state, as their status displays
// showed it; nil fields are unknown.
type TraderStatus struct {
	Sector     int           `json:"sector,omitempty"`
	Prompt     string        `json:"prompt,omitempty"`
	Turns      *int          `json:"turns,omitempty"`
	Credits    *int64        `json:"credits,omitempty"`
	Fighters   *int          `json:"fighters,omitempty"`
	Shields    *int          `json:"shields,omitempty"`
	Holds      *int          `json:"holds,omitempty"`
	HoldsEmpty *int          `json:"holds_empty,omitempty"`
	Cargo      *events.Cargo `json:"cargo,omitempty"`
	Colonists  *int          `json:"colonists,omitempty"`
	ShipType   string        `json:"ship_type,omitempty"`
	// Scanner is "density", "holo" or "none"; absent while unknown.
	Scanner    string `json:"scanner,omitempty"`
	Probes     *int   `json:"probes,omitempty"`
	StarDock   int    `json:"stardock,omitempty"`
	Alignment  *int   `json:"alignment,omitempty"`
	Experience *int   `json:"experience,omitempty"`
}

// KnownPorts is the ports the player has seen near a sector.
type KnownPorts struct {
	From  int         `json:"from"`
	Ports []KnownPort `json:"ports"`
	More  int         `json:"more,omitempty"` // left out past the cap
}

// KnownPort is a port as the player last saw it.
type KnownPort struct {
	Sector int    `json:"sector"`
	Class  int    `json:"class"`
	Trade  string `json:"trade,omitempty"` // "BSS": buys/sells fuel ore, organics, equipment
	Hops   int    `json:"hops"`
	// Report is the last port report the player was shown there.
	Report []events.Product `json:"report,omitempty"`
	// Seen is how old Report is ("today", "3 days ago"), "never" without one.
	Seen string `json:"seen"`
}

// KnownPairs is the known adjacent port pairs near a sector.
type KnownPairs struct {
	Near  int         `json:"near"`
	Pairs []KnownPair `json:"pairs"`
	More  int         `json:"more,omitempty"`
}

// KnownPair is two adjacent known ports, one selling what the other
// buys. Unsure: the warp back isn't known.
type KnownPair struct {
	Buy     int    `json:"buy"`
	Sell    int    `json:"sell"`
	Product string `json:"product"`
	Back    string `json:"back,omitempty"`
	Unsure  bool   `json:"unsure,omitempty"`
	Hops    int    `json:"hops"`
}

// KnownPath is the shortest route over the warps the player knows,
// around hazards. Through suspects only when no other way is known;
// Unexplored lists sectors on it never displayed up close (known from
// a plotted course or a scan).
type KnownPath struct {
	From       int    `json:"from"`
	To         int    `json:"to"`
	Path       []int  `json:"path"`
	Hops       int    `json:"hops,omitempty"`
	Suspects   []int  `json:"suspects,omitempty"`
	Unexplored []int  `json:"unexplored,omitempty"`
	Note       string `json:"note,omitempty"`
}

// KnownHazards is the sectors the helper keeps out of.
type KnownHazards struct {
	Hazards []KnownHazard `json:"hazards"`
	More    int           `json:"more,omitempty"`
}

// KnownHazard is one: hurt there, avoided by the game, or suspected by
// a scan.
type KnownHazard struct {
	Sector int    `json:"sector"`
	Why    string `json:"why"`
	Since  string `json:"since,omitempty"`
}

// Caps keep each answer small: the model's context is the player's key.
const (
	viewHops     = 3  // default max_hops
	viewMaxHops  = 10 // the most asked for
	viewPorts    = 15
	viewPairs    = 12
	viewHazards  = 25
	maxViewRoute = 60
)

// errNoGame: the helper's call has ended.
var errNoGame = errors.New("the game has ended")

// traderView answers a TraderView on a helper's goroutine.
// traderView is the helper's TraderView. sources are the scripts of
// the conversation it serves, oldest first, for LastRuns.
type traderView struct {
	h       *helper
	sources []string
}

// onHelper runs f on the helper's goroutine and waits for its answer.
func onHelper[T any](ctx context.Context, h *helper, f func(*helper) T) (T, error) {
	var zero T
	out := make(chan T, 1)
	select {
	case h.laters <- func(h *helper) { out <- f(h) }:
	case <-ctx.Done():
		return zero, ctx.Err()
	case <-h.ctx.Done():
		return zero, errNoGame
	}
	select {
	case v := <-out:
		return v, nil
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

func (v traderView) Status(ctx context.Context) (TraderStatus, error) {
	return onHelper(ctx, v.h, (*helper).traderStatus)
}

func (v traderView) PortsNear(ctx context.Context, sector, maxHops int) (KnownPorts, error) {
	return onHelper(ctx, v.h, func(h *helper) KnownPorts { return h.portsNear(sector, maxHops) })
}

func (v traderView) Pairs(ctx context.Context, near, maxHops int) (KnownPairs, error) {
	return onHelper(ctx, v.h, func(h *helper) KnownPairs { return h.pairsNear(near, maxHops) })
}

func (v traderView) Path(ctx context.Context, from, to int) (KnownPath, error) {
	return onHelper(ctx, v.h, func(h *helper) KnownPath { return h.knownPath(from, to) })
}

func (v traderView) ProbePlan(ctx context.Context, n, launches int) (KnownProbePlan, error) {
	return onHelper(ctx, v.h, func(h *helper) KnownProbePlan {
		return h.planProbes(n, h.w.Here, nil, maps.Clone(probeWeights), launches)
	})
}

func (v traderView) Hazards(ctx context.Context) (KnownHazards, error) {
	return onHelper(ctx, v.h, (*helper).knownHazards)
}

func (h *helper) traderStatus() TraderStatus {
	s := h.self.Status
	t := TraderStatus{Sector: h.w.Here, Prompt: h.prompt, Turns: s.Turns, Credits: s.Credits, Fighters: s.Fighters,
		Shields: s.Shields, Holds: s.Holds, HoldsEmpty: s.HoldsEmpty, Colonists: s.Colonists, ShipType: s.ShipType,
		StarDock: h.w.StarDock(), Alignment: s.Alignment, Experience: s.Experience}
	if s.Cargo != nil {
		c := *s.Cargo
		t.Cargo = &c
	}
	if h.gearKnown() {
		t.Scanner = cmp.Or(h.scanner(), "none")
	}
	if n := h.probesAboard(); n >= 0 {
		t.Probes = &n
	}
	return t
}

// around is the sector a query is about (0: here) and the hops asked
// for, within the caps.
func (h *helper) around(s, maxHops int) (int, int) {
	if s <= 0 {
		s = h.w.Here
	}
	if maxHops <= 0 {
		maxHops = viewHops
	}
	return s, min(maxHops, viewMaxHops)
}

func (h *helper) portsNear(sector, maxHops int) KnownPorts {
	from, maxHops := h.around(sector, maxHops)
	out := KnownPorts{From: from, Ports: []KnownPort{}}
	hops := h.hopsFrom(from)
	var near []int
	for s, n := range hops {
		if p := h.w.Ports[s]; p != nil && n <= maxHops && h.portStands(s) {
			near = append(near, s)
		}
	}
	slices.SortFunc(near, func(a, b int) int { return cmp.Or(cmp.Compare(hops[a], hops[b]), cmp.Compare(a, b)) })
	for i, s := range near {
		if i == viewPorts {
			out.More = len(near) - i
			break
		}
		p := h.w.Ports[s]
		kp := KnownPort{Sector: s, Class: p.Class, Trade: p.Trade, Hops: hops[s], Seen: "never"}
		if len(p.Report) > 0 {
			kp.Report = make([]events.Product, len(p.Report))
			for j, r := range p.Report {
				kp.Report[j] = events.Product{Product: r.Product, Status: r.Status, Amount: r.Amount, Percent: r.Percent}
			}
			seen := seenText(p.ReportDate, h.nb.PortSeen[s], h.w.Date, time.Now())
			kp.Seen = strings.ToLower(strings.TrimPrefix(seen, "Seen "))
		}
		out.Ports = append(out.Ports, kp)
	}
	return out
}

// portStands: the last display of the sector didn't show the port
// destroyed.
func (h *helper) portStands(s int) bool {
	v := h.sectorView(s)
	return v == nil || !v.PortDestroyed
}

func (h *helper) pairsNear(sector, maxHops int) KnownPairs {
	near, maxHops := h.around(sector, maxHops)
	out := KnownPairs{Near: near, Pairs: []KnownPair{}}
	hops := h.hopsFrom(near)
	var in []world.Pair
	for _, p := range h.knownPairs(hops) {
		if min(hopsTo(hops, p.Buy), hopsTo(hops, p.Sell)) <= maxHops {
			in = append(in, p)
		}
	}
	for i, p := range in {
		if i == viewPairs {
			out.More = len(in) - i
			break
		}
		out.Pairs = append(out.Pairs, KnownPair{Buy: p.Buy, Sell: p.Sell, Product: p.Product, Back: p.Back,
			Unsure: p.Unsure, Hops: min(hopsTo(hops, p.Buy), hopsTo(hops, p.Sell))})
	}
	return out
}

func (h *helper) knownPath(from, to int) KnownPath {
	if from <= 0 {
		from = h.w.Here
	}
	out := KnownPath{From: from, To: to, Path: []int{}}
	r := h.route(from, to)
	if r == nil {
		r = h.routeThrough(from, to, func(int) bool { return true })
		for _, s := range r {
			if h.suspected(s) {
				out.Suspects = append(out.Suspects, s)
			}
		}
	}
	switch {
	case from == to:
		out.Path, out.Note = []int{from}, "already there"
		return out
	case r == nil:
		out.Note = "no known route; the game's computer can plot one"
		return out
	case len(r) > maxViewRoute:
		out.Note = "route too long to list"
		out.Hops = len(r) - 1
		return out
	}
	out.Path, out.Hops = r, len(r)-1
	for _, s := range r {
		if !h.w.Seen(s) {
			out.Unexplored = append(out.Unexplored, s)
		}
	}
	return out
}

func (h *helper) knownHazards() KnownHazards {
	out := KnownHazards{Hazards: []KnownHazard{}}
	add := func(z KnownHazard) {
		if len(out.Hazards) == viewHazards {
			out.More++
			return
		}
		out.Hazards = append(out.Hazards, z)
	}
	for _, s := range h.hazardSectors() {
		z, ok := h.nb.Hazards[s]
		if !ok {
			z = hazard{Why: avoided}
		}
		add(KnownHazard{Sector: s, Why: hazardWhy(z.Why), Since: z.Date})
	}
	for _, s := range sortedSectors(h.nb.Suspects) {
		if !h.suspected(s) {
			continue // a day old: no longer kept out of
		}
		add(KnownHazard{Sector: s, Why: "suspected: " + strings.TrimSuffix(odd(h, s), "."), Since: h.nb.Suspects[s].Date})
	}
	return out
}
