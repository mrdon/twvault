package assist

import (
	"fmt"

	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Sell-steal-move (bundled/ssm.star): sell a product to the port here,
// steal it back, again; on to the next port that buys when one won't
// play, stopping at a bust. Offered where it can start: at a port that
// buys a product, outside FedSpace, that hasn't busted the player,
// with the thievery menu open (alignment -100 or lower).

// ssmProducts is the order SSM works products in: equipment pays most.
var ssmProducts = []string{"equipment", "organics", "fuel_ore"}

// ssmProduct is the product SSM would work at the port in n, "" if
// none (no port, or one it can't work).
func (h *helper) ssmProduct(n int) string {
	if h.w.Busted[n] || h.fedSpace(n) || h.unsafe(n) {
		return ""
	}
	trade := ""
	if v := h.sectorView(n); v != nil && v.Port != nil && !v.PortDestroyed {
		trade = v.Port.Trade
	} else if p := h.w.Ports[n]; p != nil {
		trade = p.Trade
	}
	if len(trade) != 3 {
		return ""
	}
	for _, prod := range ssmProducts {
		if trade[groupIndex(prod)] == 'B' {
			return prod
		}
	}
	return ""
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

func (h *helper) ssmItem() (Item, bool) {
	s := h.self.Status
	prod := h.ssmProduct(h.w.Here)
	if h.wrecked || prod == "" || s.Alignment == nil || *s.Alignment > world.EvilAlignment {
		return Item{}, false
	}
	exp := 0
	if s.Experience != nil {
		exp = *s.Experience
	}
	div := h.lastCount(lastSSMDiv, defaultSSMDiv)
	// A steal is the safe size, or every hold when that covers them (SSM
	// sells first, so the holds are empty). The game may still take
	// fewer: the run's note tallies what it took.
	safe := exp / div
	if s.Holds != nil {
		safe = min(safe, *s.Holds)
	}
	return Item{ID: "ssm", Label: "Sell-steal-move",
		Detail: fmt.Sprintf("%s · %s a steal", product(prod), plural(safe, "hold")),
		More: "Sell " + product(prod) + " here, steal it back, and again. When a port won't trade or be stolen from, " +
			"on to the nearest other port outside FedSpace that buys, never one that busted you. A bust stops it. " +
			"Reports › Scripts shows how.",
		Asks: []Ask{
			{Prompt: "Rounds", Default: fmt.Sprint(h.lastCount(lastSSMRounds, defaultSSMRounds)), More: "A round is a sale and a steal: 2 turns."},
			{Prompt: "Safe holds: experience /", Default: fmt.Sprint(div),
				More: fmt.Sprintf("Steal experience / this many holds at a time. 20 is about 1-3%% a bust, 15 about 4%%, 10 far more. You have %s experience.", num(exp))},
			h.keepAsk(),
		}}, true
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
