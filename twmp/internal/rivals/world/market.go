package world

import (
	"slices"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// What a port has to trade, as the rival last saw it. Ports report each
// product's amount and how full it is (percent of what the port holds
// at most). Both sides regrow toward full, and prices follow how full a
// port is: a full port sells cheap and buys dear.
//
// Ports regrow a set percent of their capacity a day, however full, for
// at most a set number of days since last docked at: 1.03d's 5% for 10
// days, unless the sysop changed them (World.Regrowth). Facts about
// 1.03d, measured from seasons' trades (December 2026, 60,000 trades
// haggled hard): a unit bought costs about buyBase
// less buySwing*percent/100. A unit sold fetches about 96+0.41p credits
// for equipment, 60+0.24p for organics and 35+0.14p for fuel ore, so
// drained ports still pay 40-80% of what full ones do. Pairs are ranked
// by Margin, which instead counts only how full the ports are: seasons
// earned 4-7% more with it than with the measured prices, since it
// sends rivals to full ports and leaves drained ones to regrow.

var (
	swing    = map[string]int{"fuel_ore": 16, "organics": 27, "equipment": 40}
	buyBase  = map[string]int{"fuel_ore": 13, "organics": 43, "equipment": 81}
	buySwing = map[string]int{"fuel_ore": 8, "organics": 29, "equipment": 37}
)

// RegrowPercent is the game's port regrowth, percent of capacity a day.
func (w *World) RegrowPercent() int { return w.regrowth().Percent }

// regrowth is the game's, or 1.03d's own when unset (Days 0: no game
// has fewer than 1).
func (w *World) regrowth() fixes.PortRegen {
	if w.Regrowth.Days == 0 {
		return fixes.StockPortRegen
	}
	return w.Regrowth
}

// regrowDays is the days of regrowth a port gets after days without a
// dock: the game stops counting at its cap.
func (w *World) regrowDays(days int) int { return min(days, w.regrowth().Days) }

// Stock is what a port is believed to have of a product to trade now:
// the latest report, regrown for the days since.
type Stock struct {
	Amount, Percent int
	Known           bool // false: never reported, the numbers are a guess
}

// Above is the stock's amount over floor percent full, 0 if under: what
// a rival that leaves ports no emptier than that may trade.
func (s Stock) Above(floor int) int {
	if floor <= 0 || s.Percent <= 0 {
		return s.Amount
	}
	return max(0, s.Amount-s.Amount*floor/s.Percent)
}

// Stock estimates a port's amount of a product, bought or sold. A port
// never reported is guessed full: worth a free look (port_report).
func (w *World) Stock(sector int, product string) Stock {
	pi := w.Ports[sector]
	if pi == nil {
		return Stock{Amount: unknownAmount, Percent: 100}
	}
	i := slices.IndexFunc(pi.Report, func(p events.Product) bool { return p.Product == product })
	if i < 0 {
		return Stock{Amount: unknownAmount, Percent: 100}
	}
	p := pi.Report[i]
	s := Stock{Amount: p.Amount, Percent: p.Percent, Known: true}
	days := w.reportAge(pi)
	if days <= 0 {
		return s
	}
	// Others trading the port take some of the regrowth: the forecast
	// counts what they took a day before, never below the floor
	// rivals leave ports at (or the report, if under it).
	grow := w.RegrowPercent()*10 - pi.Draw[product]
	pct := min(100, max(min(s.Percent, knobs.K.PortFloor), s.Percent+grow*w.regrowDays(days)/10))
	if c := pi.capacity(product); c > 0 {
		s.Amount = min(c, max(0, s.Amount+c*(pct-s.Percent)/100))
	}
	s.Percent = pct
	return s
}

// unknownAmount is a never-reported port's guessed amount: a typical
// full port.
const unknownAmount = 2000

// ReportedToday says whether the port's report is from today.
func (w *World) ReportedToday(sector int) bool {
	pi := w.Ports[sector]
	return pi != nil && len(pi.Report) > 0 && w.reportAge(pi) == 0
}

func (w *World) reportAge(pi *PortInfo) int {
	n, ok := w.daysSince(pi.ReportDate)
	if !ok || w.Date.IsZero() {
		return 0 // undated (an older memory): taken as it is
	}
	return n
}

// capacity is the most of a product the port holds, from a report that
// showed it partly full.
func (pi *PortInfo) capacity(product string) int {
	if pi.Cap == nil {
		return 0
	}
	return pi.Cap[product]
}

// report keeps a port's report, dated, and learns its capacities and
// how much others draw on it: what the report shows under the forecast
// from the last one (regrowth only) others took, since nobody else
// plays while this rival does. Ports sit near the floor when several
// traders work them, so this ranks pairs others work below those they
// leave alone, even before a fresh report.
func (w *World) report(pi *PortInfo, ps []events.Product) {
	if days := w.reportAge(pi); days > 0 && len(pi.Report) > 0 {
		for _, p := range ps {
			i := slices.IndexFunc(pi.Report, func(o events.Product) bool { return o.Product == p.Product })
			if i < 0 || p.Percent <= 0 {
				continue
			}
			want := min(100, pi.Report[i].Percent+w.RegrowPercent()*w.regrowDays(days))
			took := max(0, min(w.RegrowPercent()*10, (want-p.Percent)*10/days))
			if pi.Draw == nil {
				pi.Draw = map[string]int{}
			}
			// Half the old estimate, half the new: one quiet day
			// doesn't clear a port others work most days.
			pi.Draw[p.Product] = (pi.Draw[p.Product] + took) / 2
		}
	}
	pi.Report = ps
	if !w.Date.IsZero() {
		pi.ReportDate = w.Date.Format(time.DateOnly)
	}
	for _, p := range ps {
		if p.Percent > 0 {
			if pi.Cap == nil {
				pi.Cap = map[string]int{}
			}
			pi.Cap[p.Product] = p.Amount * 100 / p.Percent
		}
	}
}

// traded takes a trade done at a port off its report: the report is
// from before the trade, and what is left is what the next visit finds.
// It also keeps the cargo aboard.
func (w *World) traded(t *events.Trade) {
	if t.Quantity == nil {
		return
	}
	q := *t.Quantity
	if c := w.Status.Cargo; c != nil {
		if t.Side == "sell" {
			q = -q
		}
		switch t.Product {
		case "fuel_ore":
			c.FuelOre = max(0, c.FuelOre+q)
		case "organics":
			c.Organics = max(0, c.Organics+q)
		case "equipment":
			c.Equipment = max(0, c.Equipment+q)
		}
	}
	pi := w.Ports[w.Here]
	if pi == nil {
		return
	}
	for i, p := range pi.Report {
		if p.Product != t.Product {
			continue
		}
		p.Amount = max(0, p.Amount-*t.Quantity)
		if c := pi.capacity(p.Product); c > 0 {
			p.Percent = p.Amount * 100 / c
		}
		pi.Report[i] = p
	}
}

// onBoard keeps the cargo a docking report showed aboard.
func (w *World) onBoard(ps []events.Product) {
	var c events.Cargo
	seen := false
	for _, p := range ps {
		if p.OnBoard == nil {
			continue
		}
		seen = true
		switch p.Product {
		case "fuel_ore":
			c.FuelOre = *p.OnBoard
		case "organics":
			c.Organics = *p.OnBoard
		case "equipment":
			c.Equipment = *p.OnBoard
		}
	}
	if seen {
		w.Status.Cargo = &c
	}
}

// Cargo is the holds of a product aboard, as last known.
func (w *World) Cargo(product string) int {
	c := w.Status.Cargo
	if c == nil {
		return 0
	}
	switch product {
	case "fuel_ore":
		return c.FuelOre
	case "organics":
		return c.Organics
	case "equipment":
		return c.Equipment
	}
	return 0
}

// Margin is what a unit of a product is reckoned to make, bought at a
// port this full and sold at one that full (percent): a ranking that
// favours full ports, under what trades fetch (see above).
func Margin(product string, buyAt, sellAt int) int {
	return swing[product] * (buyAt + sellAt) / 100
}

// UnitCost is a unit's expected price at a port this full.
func UnitCost(product string, percent int) int {
	return max(1, buyBase[product]-buySwing[product]*percent/100)
}

// Buys says whether the port at sector buys the product, by its trade
// string.
func (w *World) Buys(sector int, product string) bool {
	return w.trades(sector, product, 'B')
}

// Sells says whether the port at sector sells the product.
func (w *World) Sells(sector int, product string) bool {
	return w.trades(sector, product, 'S')
}

func (w *World) trades(sector int, product string, side byte) bool {
	pi := w.Ports[sector]
	i := slices.Index(Products, product)
	return pi != nil && i >= 0 && len(pi.Trade) == 3 && pi.Trade[i] == side
}

// Dist is the moves from here to every sector reachable over known
// warps, keeping out of unsafe ones.
func (w *World) Dist() map[int]int { return w.DistFrom(w.Here) }

// DistFrom is Dist from another sector: a trip's later legs.
func (w *World) DistFrom(from int) map[int]int {
	dist := map[int]int{from: 0}
	queue := []int{from}
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		for _, n := range w.warps(s) {
			if _, ok := dist[n]; !ok && !w.Unsafe(n) {
				dist[n] = dist[s] + 1
				queue = append(queue, n)
			}
		}
	}
	return dist
}

// Contested is the percent of ports seen on two days or more that others
// were seen drawing on (a percent a day or more of some product): how
// likely a port not yet found is to be worked already.
func (w *World) Contested() int {
	seen, drawn := 0, 0
	for _, s := range w.SectorIDs() {
		pi := w.Ports[s]
		if pi == nil || pi.Draw == nil {
			continue
		}
		seen++
		for _, prod := range Products {
			if pi.Draw[prod] >= 10 {
				drawn++
				break
			}
		}
	}
	if seen == 0 {
		return 0
	}
	return drawn * 100 / seen
}
