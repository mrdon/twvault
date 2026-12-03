package presets

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// shipStats carries an edit's stats for 1.03d's 16 classes (TWGS's first
// 16 records). TWGS stores most numbers wider than 1.03d's 16 bits, so
// values over 32,767 are clamped and noted. Classes the edit left unused
// (filler names, alien derelicts) keep 1.03d's stats, as does anything
// TWGS doesn't have for a class. names are the edit's renames, so notes
// call each class what the game will.
func shipStats(types []ShipType, names ships.Renames) ([ships.Classes]ships.ClassStats, bool, []string) {
	out := ships.StockClasses()
	carried := false
	var notes []string
	for c := 0; c < ships.Classes && c < len(types); c++ {
		t := types[c]
		n := strings.Join(strings.Fields(t.Name), " ")
		if filler[strings.ToLower(n)] || strings.HasPrefix(n, "Alien Derelict") {
			continue
		}
		label := ships.StockNames[c]
		if r, ok := names[c]; ok {
			label = r
		}
		cs := ships.ClassStats{
			MaxHolds: t.MaxHolds, InitHolds: t.InitHolds, MaxFighters: t.MaxFighters, MaxShields: t.MaxShields,
			OffenseOdds: t.OffenseOdds, MaxAttack: t.MaxAttack, MaxMines: t.MaxMines, MaxBeacons: t.MaxBeacons,
			MaxGenesis: t.MaxGenesis, MaxPhotons: t.MaxPhotons,
			LongRange: t.LongRange, TransWarp: t.TransWarp, PlanetScan: t.PlanetScan,
		}
		costs, price, ok := fitCosts(t.Costs)
		cs.HoldCost, cs.DriveCost, cs.ComputerCost, cs.HullCost = costs[0], costs[1], costs[2], costs[3]
		if !ok {
			notes = append(notes, fmt.Sprintf("%s price: %s became %s, the most 1.03d allows",
				label, comma(price), comma(cs.Price())))
		}
		for _, f := range ships.StatFields {
			if f.Bool || strings.HasSuffix(f.Key, "_cost") {
				continue
			}
			p := f.Int(&cs)
			switch {
			case *p > ships.MaxStat:
				notes = append(notes, fmt.Sprintf("%s %s: %s became %s, the most 1.03d allows",
					label, f.Name, statText(f, *p), statText(f, ships.MaxStat)))
				*p = ships.MaxStat
			case *p < f.Min:
				notes = append(notes, fmt.Sprintf("%s %s: %s became %s, the least 1.03d allows",
					label, f.Name, statText(f, *p), statText(f, f.Min)))
				*p = f.Min
			}
		}
		if cs.InitHolds > cs.MaxHolds {
			cs.InitHolds = cs.MaxHolds
		}
		out[c], carried = cs, true
	}
	return out, carried, notes
}

// fitCosts fits TWGS's four 32-bit costs into 1.03d's 16-bit ones. 1.03d
// prices a ship at the four added up, so a cost over the limit spills
// into the others (hull first) and the price stays the edit's; only a
// price over four times the limit is cut.
func fitCosts(c [4]int) ([4]int, int, bool) {
	price := c[0] + c[1] + c[2] + c[3]
	if price > 4*ships.MaxStat {
		return [4]int{ships.MaxStat, ships.MaxStat, ships.MaxStat, ships.MaxStat}, price, false
	}
	spill := 0
	for i := range c {
		if c[i] > ships.MaxStat {
			spill += c[i] - ships.MaxStat
			c[i] = ships.MaxStat
		}
	}
	for _, i := range []int{3, 2, 1, 0} {
		room := min(ships.MaxStat-c[i], spill)
		c[i] += room
		spill -= room
	}
	return c, price, true
}

// statText shows a stat as the game does: odds with one decimal.
func statText(f ships.StatField, n int) string {
	if f.Tenths {
		return fmt.Sprintf("%d.%d", n/10, n%10)
	}
	return comma(n)
}
