package assist

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Port stock (F17). Repeated trades drain a pair: each load takes from
// what the buying port sells and fills what the selling port buys, and
// 1.03d's prices follow how full a port is (world/market.go, measured:
// a unit of Equipment costs about 81-0.37p and sells for about
// 96+0.41p, p the port's percent), so a drained pair earns less every
// round. Errands that trade over and over stop once a port of the pair
// has less than a full load of the product, or is under the "Stop at
// port %" setting, by the stock the player was last shown (the port's
// report on docking, less what was traded since, regrown a day at a
// time).
//
// The default is 30%: what the rivals leave ports at (knobs.PortFloor),
// where an Equipment pair still makes about 40% of a full one's margin
// (15+0.41s+0.37b: 38 at 30/30 against 93 at 100/100) while each round
// below it costs turns for ever less; ports regrow 5% a day unless the
// sysop changed it (world.World.Regrowth).
const defaultStopAt = 30

func (n *notes) stopAt() int {
	if n.StopAt != nil {
		return *n.StopAt
	}
	return defaultStopAt
}

// stopAtAnswer reads a "Stop at %" answer: blank keeps the
// setting.
func (h *helper) stopAtAnswer(a string) (int, error) {
	a = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(a), "%"))
	if a == "" {
		return h.nb.stopAt(), nil
	}
	n, err := strconv.Atoi(a)
	if err != nil || n < 0 || n > 100 {
		return 0, fmt.Errorf("Stop at what percent? A number from 0 to 100.")
	}
	return n, nil
}

// load is a full load: the ship's holds less colonists, 0 if unknown.
func (h *helper) load() int {
	s := h.self.Status
	if s.Holds == nil {
		return 0
	}
	n := *s.Holds
	if s.Colonists != nil {
		n -= *s.Colonists
	}
	return max(n, 0)
}

// low says why the port at s can't keep trading a product for another
// load: "308's Equipment is down to 18% (stop at 30%)", or "" while it
// can, or while its stock was never shown.
func (h *helper) low(s int, prod string, stopAt int) string {
	st := h.w.Stock(s, prod)
	if !st.Known {
		return ""
	}
	if l := h.load(); l > 0 && st.Amount < l {
		return fmt.Sprintf("%d %s: %s, under a load (%s)", s, product(prod), num(st.Amount), num(l))
	}
	if st.Percent < stopAt {
		return fmt.Sprintf("%d %s at %d%% (< %d%%)", s, product(prod), st.Percent, stopAt)
	}
	return ""
}

// pairLow says why a pair's product can't make another round: the
// port selling it, then the one buying it.
func (h *helper) pairLow(p world.Pair, stopAt int) string {
	if why := h.low(p.Buy, p.Product, stopAt); why != "" {
		return why
	}
	return h.low(p.Sell, p.Product, stopAt)
}

// regrows says how long until a port's product is back over stopAt.
func (h *helper) regrows(s int, prod string, stopAt int) string {
	st, per := h.w.Stock(s, prod), h.w.RegrowPercent()
	if per == 0 {
		return "ports here never regrow"
	}
	days := max(1, (stopAt-st.Percent+per-1)/per)
	if st.Percent >= stopAt {
		days = 1 // short of a load: a day's regrowth
	}
	return fmt.Sprintf("regrows %d%%/day, retry in ~%s", per, plural(days, "day"))
}

// lowError is a pair trade refused because a port is low: a script's
// pair() then returns reason ReasonLow.
type lowError struct{ msg string }

func (e *lowError) Error() string { return e.msg }

// pairLowStart refuses a pair trade that would stop at once.
func (h *helper) pairLowStart(p world.Pair, stopAt int) error {
	for _, s := range []int{p.Buy, p.Sell} {
		if why := h.low(s, p.Product, stopAt); why != "" {
			return &lowError{fmt.Sprintf("Not started: %s; %s.", why, h.regrows(s, p.Product, stopAt))}
		}
	}
	return nil
}

// lowTag is a pair item's word on a drained port: " · 308 low (12%)".
func (h *helper) lowTag(p world.Pair) string {
	for _, s := range []int{p.Buy, p.Sell} {
		st := h.w.Stock(s, p.Product)
		if st.Known && st.Percent < h.nb.stopAt() {
			return fmt.Sprintf(" · %d low (%d%%)", s, st.Percent)
		}
	}
	return ""
}

// pairStock is what a pair's ports had of its products when last seen,
// for the pair's hover: "\nEquipment: 308 sells 2,340 (78%), 412 buys
// 1,200 (40%).\nSeen today (308), 2 days ago (412)." Products or ports
// never reported are said to be unknown.
func (h *helper) pairStock(p world.Pair) string {
	side := func(s int, prod, verb string) string {
		st := h.w.Stock(s, prod)
		if !st.Known {
			return fmt.Sprintf("%d %s ?", s, verb)
		}
		return fmt.Sprintf("%d %s %s (%d%%)", s, verb, num(st.Amount), st.Percent)
	}
	out := fmt.Sprintf("\n%s: %s, %s.", product(p.Product), side(p.Buy, p.Product, "sells"), side(p.Sell, p.Product, "buys"))
	if p.Back != "" {
		out += fmt.Sprintf("\n%s: %s, %s.", product(p.Back), side(p.Sell, p.Back, "sells"), side(p.Buy, p.Back, "buys"))
	}
	var seen []string
	for _, s := range []int{p.Buy, p.Sell} {
		if pi := h.w.Ports[s]; pi != nil && len(pi.Report) > 0 {
			t := seenText(pi.ReportDate, h.nb.PortSeen[s], h.w.Date, time.Now())
			seen = append(seen, fmt.Sprintf("%s (%d)", strings.ToLower(t[:1])+t[1:], s))
		}
	}
	if len(seen) > 0 {
		s := strings.Join(seen, ", ")
		out += "\n" + strings.ToUpper(s[:1]) + s[1:] + fmt.Sprintf("; ports regrow %d%% a day.", h.w.RegrowPercent())
	}
	return out
}
