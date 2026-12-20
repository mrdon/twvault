package assist

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Sell-steal-move (bundled/ssm.star) works an SSM pair: two known ports
// a warp apart both ways that both buy equipment. At one it sells the
// equipment aboard and steals it back, warps to the other and does the
// same, and back. The pairs are the SSM pairs report's (ssmPairList),
// less any it must not work (ssmWorkable): the errand and the report
// can't disagree on what a pair is. A player once sent from one to a
// port that sells equipment, because the errand looked for "the nearest
// port that buys anything" instead.

// ssmPair is an SSM pair, a < b, and the hops from here to its nearer
// port (unreachable if neither is).
type ssmPair struct{ a, b, near int }

// ssmBuys says whether the port in n buys equipment, as the player last
// saw it.
func (h *helper) ssmBuys(n int) bool {
	trade := ""
	if v := h.sectorView(n); v != nil && v.Port != nil {
		if v.PortDestroyed {
			return false
		}
		trade = v.Port.Trade
	} else if p := h.w.Ports[n]; p != nil {
		trade = p.Trade
	}
	return len(trade) == 3 && trade[groupIndex("equipment")] == 'B'
}

// ssmPairList is every SSM pair the known map shows, nearest first.
func (h *helper) ssmPairList(hops map[int]int) []ssmPair {
	w := h.w
	var pairs []ssmPair
	for _, s := range w.SectorIDs() {
		if !h.ssmBuys(s) {
			continue
		}
		for _, t := range w.Sectors[s].Warps {
			if t <= s || w.Sectors[t] == nil || !slices.Contains(w.Sectors[t].Warps, s) || !h.ssmBuys(t) {
				continue
			}
			pairs = append(pairs, ssmPair{s, t, min(hopsTo(hops, s), hopsTo(hops, t))})
		}
	}
	slices.SortStableFunc(pairs, func(x, y ssmPair) int {
		return cmp.Or(cmp.Compare(x.near, y.near), cmp.Compare(x.a, y.a))
	})
	return pairs
}

// ssmWorkable says whether SSM may work a pair: it can get there, and
// neither port busted the player, lies in FedSpace or is a hazard (the
// report notes each of these).
func (h *helper) ssmWorkable(p ssmPair) bool {
	if p.near == unreachable {
		return false
	}
	for _, n := range []int{p.a, p.b} {
		if h.w.Busted[n] || h.fedSpace(n) || h.unsafe(n) {
			return false
		}
	}
	return true
}

// ssmPairsHere is the pairs SSM may work, nearest first, each with its
// nearer port first (here, if here is in it).
func (h *helper) ssmPairsHere() [][2]int {
	hops := h.hopsFrom(h.w.Here)
	var out [][2]int
	for _, p := range h.ssmPairList(hops) {
		if !h.ssmWorkable(p) {
			continue
		}
		if hopsTo(hops, p.b) < hopsTo(hops, p.a) {
			p.a, p.b = p.b, p.a
		}
		out = append(out, [2]int{p.a, p.b})
	}
	return out
}

func init() {
	queries["ssm_pairs"] = noArgs("ssm_pairs", func(h *helper) starlark.Value {
		var out []starlark.Value
		for _, p := range h.ssmPairsHere() {
			out = append(out, record(map[string]starlark.Value{"a": starlark.MakeInt(p[0]), "b": starlark.MakeInt(p[1])}))
		}
		return starlark.NewList(out)
	})
}

// groupIndex is a product's column in a port's trade letters.
func groupIndex(prod string) int {
	for i, p := range world.Products {
		if p == prod {
			return i
		}
	}
	return -1
}

// ssmItem is offered at a port while the thievery menu is open
// (alignment -100 or lower), naming the pair it would work.
func (h *helper) ssmItem() (Item, bool) {
	s := h.self.Status
	if p := h.w.Ports[h.w.Here]; h.wrecked || p == nil || len(p.Trade) != 3 ||
		s.Alignment == nil || *s.Alignment > world.EvilAlignment {
		return Item{}, false
	}
	more := "Works an SSM pair (Reports › SSM pairs): sell equipment at one port, steal it back, warp to the other, " +
		"and again. It skips pairs with a port that busted you, in FedSpace or a hazard. When a port won't buy or " +
		"be stolen from, on to the next nearest pair. A bust stops it. Reports › Scripts shows how."
	pairs := h.ssmPairsHere()
	if len(pairs) == 0 {
		return Item{ID: "ssm", Label: "Sell-steal-move", Detail: "no SSM pair known",
			More: more + " Running it says so and sends nothing."}, true
	}
	exp, div, safe := h.safeSteal()
	start := pairs[0]
	if start[0] == h.nb.LastSteal { // as ssm.star starts
		start[0], start[1] = start[1], start[0]
	}
	return Item{ID: "ssm", Label: "Sell-steal-move",
		Detail: fmt.Sprintf("%d ⇄ %d · %s a steal", start[0], start[1], plural(safe, "hold")),
		More:   more,
		Asks: []Ask{
			{Prompt: "Rounds", Default: fmt.Sprint(h.lastCount(lastSSMRounds, defaultSSMRounds)),
				More: "A round is a sale and a steal at one port, then the warp to the other: 3 turns."},
			{Prompt: "Safe holds: experience /", Default: fmt.Sprint(div),
				More: fmt.Sprintf("Steal experience / this many holds at a time. 20 is about 1-3%% a bust, 15 about 4%%, 10 far more. You have %s experience.", num(exp))},
			h.keepAsk(),
		}}, true
}

// safeSteal is the player's experience, the safe-holds divisor last
// answered, and the steal that makes: the safe size, or every hold when
// that covers them (SSM sells first, so the holds are empty). The game
// may still take fewer: a run's note tallies what it took.
func (h *helper) safeSteal() (exp, div, safe int) {
	s := h.self.Status
	if s.Experience != nil {
		exp = *s.Experience
	}
	div = h.lastCount(lastSSMDiv, defaultSSMDiv)
	safe = exp / div
	if s.Holds != nil {
		safe = min(safe, *s.Holds)
	}
	return exp, div, safe
}

const (
	lastSSMRounds    = "ssm.rounds"
	lastSSMDiv       = "ssm.div"
	defaultSSMRounds = 50
	defaultSSMDiv    = 20
)

// ssmErrand reads Sell-steal-move's answers into its bundled script.
func (h *helper) ssmErrand(answers []string) (*scriptErrand, string, error) {
	rounds, err := count(answer(answers, 0), h.lastCount(lastSSMRounds, defaultSSMRounds), "rounds")
	if err != nil {
		return nil, "", err
	}
	div, err := wholeAnswer(answer(answers, 1), h.lastCount(lastSSMDiv, defaultSSMDiv), "Safe holds")
	if err != nil || div < 1 {
		return nil, "", fmt.Errorf("Safe holds: experience / a whole number, 1 or more.")
	}
	h.remember(lastSSMRounds, rounds)
	h.remember(lastSSMDiv, div)
	label := "Sell-steal-move, " + plural(rounds, "round")
	return bundled("ssm", label, map[string]any{"rounds": rounds, "divisor": div}, nil, ""), label, nil
}
