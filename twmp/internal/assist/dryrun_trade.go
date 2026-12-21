package assist

import (
	"fmt"
	"strings"

	"github.com/canonical/starlark/starlark"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Trading and buying in a dry run: guessed from the last port report
// and the prices seen, so every amount is an estimate ("~").

// What a unit sells for at a port this full (percent), as measured
// from seasons' trades (rivals/world/market.go): base + slope*p/100.
var (
	sellBase  = map[string]int{"fuel_ore": 35, "organics": 60, "equipment": 96}
	sellSlope = map[string]int{"fuel_ore": 14, "organics": 24, "equipment": 41}
)

func sellUnit(prod string, percent int) int { return sellBase[prod] + sellSlope[prod]*percent/100 }

// trade is the script's trade action, predicted.
func (d *dryRun) trade(p *pending) starlark.Value {
	sell, _ := p.s.args["sell"].(map[string]any)
	buy, _ := p.s.args["buy"].(map[string]any)
	dn, ok := d.dock(sell, buy)
	if !ok {
		return nil
	}
	return d.done(dn)
}

// dock trades at the port here: sells first, then buys into the holds
// that frees. It fails as the game would where the notebook knows no
// port; false when the run ends at it.
func (d *dryRun) dock(sell, buy map[string]any) (*events.Done, bool) {
	c := d.h
	here := c.w.Here
	switch {
	case c.prompt != events.PromptCommand:
		return &events.Done{Action: "trade", Reason: events.ReasonWrongPrompt}, true
	case d.fog.inPair(here):
		return d.fogDock()
	case c.w.Ports[here] == nil || len(c.w.Ports[here].Trade) != 3:
		return &events.Done{Action: "trade", Reason: events.ReasonNoPort}, true
	case !d.spend(cmpOr(c.nb.Cost["trade"], 1)):
		return nil, false
	}
	cg := events.Cargo{}
	if p := c.self.Status.Cargo; p != nil {
		cg = *p
	}
	t := &dockTally{cargo: cg, credits: c.w.Credits()}
	d.sells(t, sell)
	d.buys(t, buy)
	d.setCargo(t.cargo)
	d.setCredits(t.credits)
	label := strings.Join(t.said, ", ")
	if label == "" {
		label = "nothing to trade"
	}
	d.beats.add(Beat{T: beatTrade, At: here, Label: label, Estimate: true})
	return &events.Done{Action: "trade", OK: true, Trades: t.trades}, true
}

// dockTally is a dock's trades as they add up.
type dockTally struct {
	cargo   events.Cargo
	credits int64
	trades  []events.TradeResult
	said    []string
}

func (t *dockTally) traded(prod, side string, n int, price int64) {
	t.trades = append(t.trades, events.TradeResult{Product: prod, Side: side, Quantity: n, Price: price})
	t.said = append(t.said, fmt.Sprintf("%s %d %s ~%s", side, n, product(prod), num(int(price))))
}

// sells sells what the port here buys of what was asked.
func (d *dryRun) sells(t *dockTally, sell map[string]any) {
	c := d.h
	here := c.w.Here
	for _, prod := range world.Products {
		want, asked := sell[prod]
		have := cargoOf(t.cargo, prod)
		if !asked || !c.w.Buys(here, prod) || have == 0 {
			continue
		}
		st := c.w.Stock(here, prod)
		n := min(have, countOf(want, have), st.Amount)
		if n <= 0 {
			continue
		}
		price := int64(n * sellUnit(prod, st.Percent))
		t.credits += price
		setCargoOf(&t.cargo, prod, have-n)
		d.drain(here, prod, n)
		t.traded(prod, "sell", n, price)
	}
}

// buys fills the empty holds with what was asked that the port here
// sells, as far as the credits go.
func (d *dryRun) buys(t *dockTally, buy map[string]any) {
	c := d.h
	here := c.w.Here
	room := d.room(t.cargo)
	for _, prod := range world.Products {
		want, asked := buy[prod]
		if !asked || !c.w.Sells(here, prod) || room <= 0 {
			continue
		}
		st, unit := c.w.Stock(here, prod), c.unitPrice(here, prod)
		n := min(room, countOf(want, room), st.Amount, int(t.credits/int64(unit)))
		if n <= 0 {
			continue
		}
		price := int64(n * unit)
		t.credits -= price
		room -= n
		setCargoOf(&t.cargo, prod, cargoOf(t.cargo, prod)+n)
		d.drain(here, prod, n)
		t.traded(prod, "buy", n, price)
	}
}

// room is the holds empty with cargo cg aboard; 0 when the holds
// aren't known.
func (d *dryRun) room(cg events.Cargo) int {
	hs := d.h.self.Status.Holds
	if hs == nil {
		d.unknown = append(d.unknown, "How many holds the ship has.")
		return 0
	}
	return max(*hs-cg.FuelOre-cg.Organics-cg.Equipment-colonists(d.h), 0)
}

// drain takes n of a product off a port's stock, as trading does.
func (d *dryRun) drain(s int, prod string, n int) {
	pi := d.h.w.Ports[s]
	if pi == nil {
		return
	}
	for i := range pi.Report {
		r := &pi.Report[i]
		if r.Product == prod && r.Amount > 0 {
			left := max(r.Amount-n, 0)
			r.Percent = r.Percent * left / r.Amount
			r.Amount = left
		}
	}
}

// countOf is a trade's amount: a count, or all there is (whole).
func countOf(v any, whole int) int {
	if n, ok := v.(int); ok {
		return n
	}
	return whole
}

func cargoOf(cg events.Cargo, prod string) int {
	switch prod {
	case "fuel_ore":
		return cg.FuelOre
	case "organics":
		return cg.Organics
	}
	return cg.Equipment
}

func setCargoOf(cg *events.Cargo, prod string, n int) {
	switch prod {
	case "fuel_ore":
		cg.FuelOre = n
	case "organics":
		cg.Organics = n
	default:
		cg.Equipment = n
	}
}

// buy is gear bought at the StarDock (or a class 0 port), at the
// prices last paid for it there; unknown prices are said so.
func (d *dryRun) buy(p *pending) starlark.Value {
	c := d.h
	here := c.w.Here
	items, _ := p.s.args["items"].(map[string]any)
	// Class 0 ports trade nothing, so only the sector display has them.
	if here != c.w.StarDock() && !gearShop(c, here) {
		d.beats.add(Beat{T: beatRisk, At: here, Why: "nothing is sold here"})
		return d.notOK("buy", events.ReasonNoPort)
	}
	credits := c.w.Credits()
	var bought []events.BuyResult
	var said []string
	guess := false
	for _, item := range sortedNames(items) {
		name := strings.ReplaceAll(item, "_", " ")
		n, counted := items[item].(int)
		unit, priced := c.w.Prices[item]
		switch {
		case !counted:
			said, guess = append(said, "as many "+name+" as fit"), true
			d.unknown = append(d.unknown, fmt.Sprintf("How many %s fit.", name))
			continue
		case !priced:
			said, guess = append(said, fmt.Sprintf("%s, price unknown", countWords(n, name))), true
			d.unknown = append(d.unknown, fmt.Sprintf("What %s cost.", name))
			bought = append(bought, events.BuyResult{Item: item, Count: n})
			continue
		}
		total := int64(unit * n)
		if total > credits {
			d.beats.add(Beat{T: beatRisk, At: here, Why: fmt.Sprintf("%s costs ~%s cr, more than aboard", countWords(n, name), num(int(total)))})
			return d.notOK("buy", events.ReasonCredits)
		}
		credits -= total
		said = append(said, fmt.Sprintf("%s, %s cr", countWords(n, name), num(int(total))))
		bought = append(bought, events.BuyResult{Item: item, Count: n, Price: &total})
		d.gained(item, n)
	}
	d.setCredits(credits)
	d.beats.add(Beat{T: beatBuy, At: here, Label: strings.Join(said, ", "), Estimate: guess})
	return d.done(&events.Done{Action: "buy", OK: true, Bought: bought})
}

// gained puts what was bought on the ship, where a script can see it
// (gear(), scanner(), holds()).
func (d *dryRun) gained(item string, n int) {
	c := d.h
	switch item {
	case "density_scanner", "holo_scanner":
		g := events.Gear{}
		if old := c.self.Status.Gear; old != nil {
			g = *old
		}
		g.Scanner = strings.TrimSuffix(item, "_scanner")
		c.w.Status.Gear, c.self.Status.Gear = &g, &g
		c.hasScanner, c.noScanner = true, false
	case "holds":
		if hs := c.self.Status.Holds; hs != nil {
			total := *hs + n
			c.w.Status.Holds, c.self.Status.Holds = &total, &total
		}
	}
}

// countWords is "a density scanner" or "20 fighters".
func countWords(n int, name string) string {
	if n == 1 {
		return name
	}
	return fmt.Sprintf("%d %s", n, name)
}
