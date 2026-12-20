package assist

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Sell-steal (bundled/sell_steal.star) sells equipment and steals it
// back at one port, again and again. Stock 1.03d remembers only the
// thief a port caught, and stealing back what was just sold leaves the
// port's buying amount and price where they were: 2 turns a round
// against SSM's 3, the rivals' one-port SellSteal (rivals goals). A
// game with the last-steal backport busts a second steal in a row at
// one port, so there it isn't offered: SSM is the way.

// sellStealPorts is the ports Sell-steal may work, nearest first: they
// buy equipment, it can get there, and none busted the player, lies in
// FedSpace or is a hazard (SSM's rules).
func (h *helper) sellStealPorts() [][2]int {
	hops := h.hopsFrom(h.w.Here)
	var out [][2]int
	for _, s := range h.w.SectorIDs() {
		n := hopsTo(hops, s)
		if n == unreachable || !h.ssmBuys(s) || h.w.Busted[s] || h.fedSpace(s) || h.unsafe(s) {
			continue
		}
		out = append(out, [2]int{s, n})
	}
	slices.SortStableFunc(out, func(x, y [2]int) int { return cmp.Or(cmp.Compare(x[1], y[1]), cmp.Compare(x[0], y[0])) })
	return out
}

func init() {
	queries["sell_steal_ports"] = noArgs("sell_steal_ports", func(h *helper) starlark.Value {
		var out []starlark.Value
		for _, p := range h.sellStealPorts() {
			out = append(out, record(map[string]starlark.Value{"sector": starlark.MakeInt(p[0]), "hops": starlark.MakeInt(p[1])}))
		}
		return starlark.NewList(out)
	})
}

// sellStealItem is offered where SSM is, unless the game remembers the
// last steal.
func (h *helper) sellStealItem() (Item, bool) {
	s := h.self.Status
	if h.opts.LastSteal || h.wrecked || s.Alignment == nil || *s.Alignment > world.EvilAlignment {
		return Item{}, false
	}
	if p := h.w.Ports[h.w.Here]; p == nil || len(p.Trade) != 3 {
		return Item{}, false
	}
	more := "Sell equipment at one port and steal it back, again: 2 turns a round. The nearest port that buys " +
		"equipment, not busted, in FedSpace or a hazard; when it won't buy or be stolen from, the next. " +
		"A bust stops it. Reports › Scripts shows how."
	ports := h.sellStealPorts()
	if len(ports) == 0 {
		return Item{ID: "sellsteal", Label: "Sell-steal", Detail: "no port known", More: more}, true
	}
	exp, div, safe := h.safeSteal()
	at := fmt.Sprint(ports[0][0])
	if ports[0][0] != h.w.Here {
		at = "→ " + at
	}
	return Item{ID: "sellsteal", Label: "Sell-steal",
		Detail: fmt.Sprintf("%s · %s a steal", at, plural(safe, "hold")),
		More:   more,
		Asks: []Ask{
			{Prompt: "Rounds", Default: fmt.Sprint(h.lastCount(lastSellStealRounds, defaultSSMRounds)),
				More: "A round is a sale and a steal: 2 turns."},
			{Prompt: "Safe holds: experience /", Default: fmt.Sprint(div),
				More: fmt.Sprintf("Steal experience / this many holds at a time. 20 is about 1-3%% a bust, 15 about 4%%, 10 far more. You have %s experience.", num(exp))},
			h.keepAsk(),
		}}, true
}

const lastSellStealRounds = "sellsteal.rounds"

// sellStealErrand reads Sell-steal's answers into its bundled script.
// The divisor is SSM's: one safe size for both.
func (h *helper) sellStealErrand(answers []string) (*scriptErrand, string, error) {
	rounds, err := count(answer(answers, 0), h.lastCount(lastSellStealRounds, defaultSSMRounds), "rounds")
	if err != nil {
		return nil, "", err
	}
	div, err := wholeAnswer(answer(answers, 1), h.lastCount(lastSSMDiv, defaultSSMDiv), "Safe holds")
	if err != nil || div < 1 {
		return nil, "", fmt.Errorf("Safe holds: experience / a whole number, 1 or more.")
	}
	h.remember(lastSellStealRounds, rounds)
	h.remember(lastSSMDiv, div)
	label := "Sell-steal, " + plural(rounds, "round")
	return bundled("sell_steal", label, map[string]any{"rounds": rounds, "divisor": div}, nil, ""), label, nil
}
