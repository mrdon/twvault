package presets

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/ships"
)

// shipStatsResult is what of an edit's ship stats reaches 1.03d.
type shipStatsResult struct {
	Stats   [ships.Classes]ships.ClassStats
	Carried bool     // some stat differs from 1.03d's stock
	Notes   []string // what had to change to fit
	// TurnsChanged: the edit changed a class's turns per warp, which
	// 1.03d counts its own way.
	TurnsChanged bool
}

// shipStats carries what an edit changed in 1.03d's 16 classes (TWGS's
// first 16 records). A stat the edit left at TW3's stock value
// (tw3Stock) keeps 1.03d's own, so an edit that never touched its ships
// leaves 1.03d's as they are; TW3's stock ships differ from 1.03d's, and
// copying them would change the game for no reason the edit's author
// chose. Changed stats are carried and, where TWGS's wider fields hold
// more than 1.03d's 16 bits, clamped with a note. Classes the edit left
// unused (filler names, alien derelicts) keep 1.03d's stats. names are
// the edit's renames, so notes call each class what the game will.
func shipStats(types []ShipType, names ships.Renames) shipStatsResult {
	out := shipStatsResult{Stats: ships.StockClasses()}
	scaled := false
	for c := 0; c < ships.Classes && c < len(types); c++ {
		t, stock := types[c], tw3Stock[c]
		n := strings.Join(strings.Fields(t.Name), " ")
		if filler[strings.ToLower(n)] || strings.HasPrefix(n, "Alien Derelict") {
			continue
		}
		label := ships.StockNames[c]
		if r, ok := names[c]; ok {
			label = r
		}
		if t.TurnsPerWarp != stock.TurnsPerWarp {
			out.TurnsChanged = true
		}
		cs := &out.Stats[c]
		if p, sp := price(t), price(stock); p != sp {
			want, ok := scalePrice(cs, p, sp)
			if !ok {
				out.Notes = append(out.Notes, fmt.Sprintf("%s price: %s at 1.03d's prices became %s, the most 1.03d allows",
					label, comma(want), comma(cs.Price())))
			}
			scaled = true
		}
		edit, was := tw3Class(t), tw3Class(stock)
		for _, f := range ships.StatFields {
			switch {
			case strings.HasSuffix(f.Key, "_cost"):
			case f.Bool:
				if *f.Flag(&edit) != *f.Flag(&was) {
					*f.Flag(cs) = *f.Flag(&edit)
				}
			case *f.Int(&edit) != *f.Int(&was):
				*f.Int(cs) = clampStat(f, *f.Int(&edit), label, &out.Notes)
			}
		}
		if cs.InitHolds > cs.MaxHolds {
			cs.InitHolds = cs.MaxHolds
		}
	}
	out.Carried = out.Stats != ships.StockClasses()
	if scaled {
		out.Notes = append([]string{"Ship prices: scaled from TradeWars 3's stock prices to 1.03d's"}, out.Notes...)
	}
	return out
}

func price(t ShipType) int { return t.Costs[0] + t.Costs[1] + t.Costs[2] + t.Costs[3] }

// tw3Class is a TWGS record's stats in 1.03d's shape, not yet clamped.
func tw3Class(t ShipType) ships.ClassStats {
	return ships.ClassStats{HoldCost: t.Costs[0], DriveCost: t.Costs[1], ComputerCost: t.Costs[2], HullCost: t.Costs[3],
		MaxHolds: t.MaxHolds, InitHolds: t.InitHolds, MaxFighters: t.MaxFighters, MaxShields: t.MaxShields,
		OffenseOdds: t.OffenseOdds, MaxAttack: t.MaxAttack, MaxMines: t.MaxMines, MaxBeacons: t.MaxBeacons,
		MaxGenesis: t.MaxGenesis, MaxPhotons: t.MaxPhotons,
		LongRange: t.LongRange, TransWarp: t.TransWarp, PlanetScan: t.PlanetScan}
}

// clampStat fits a changed stat into 1.03d's range, noting any change.
func clampStat(f ships.StatField, n int, label string, notes *[]string) int {
	switch {
	case n > ships.MaxStat:
		*notes = append(*notes, fmt.Sprintf("%s %s: %s became %s, the most 1.03d allows",
			label, f.Name, statText(f, n), statText(f, ships.MaxStat)))
		return ships.MaxStat
	case n < f.Min:
		*notes = append(*notes, fmt.Sprintf("%s %s: %s became %s, the least 1.03d allows",
			label, f.Name, statText(f, n), statText(f, f.Min)))
		return f.Min
	}
	return n
}

// scalePrice sets cs's costs (1.03d's stock) to the edit's price p as a
// share of TW3's stock price sp. TW3's stock prices run 1.4 to 3.5 times
// 1.03d's (the Merchant Cruiser 41,300 against 26,300), and 1.03d's
// credits and ports are sized to its own, so an edit that raised a price
// by a tenth raises 1.03d's by a tenth rather than by TW3's whole gap.
// It returns the price wanted and whether it fit.
func scalePrice(cs *ships.ClassStats, p, sp int) (int, bool) {
	base := cs.Price()
	want := int((int64(base)*int64(p) + int64(sp)/2) / int64(sp))
	costs := [4]int{cs.HoldCost, cs.DriveCost, cs.ComputerCost, cs.HullCost}
	sum := 0
	for i := range costs {
		costs[i] = int(int64(costs[i]) * int64(want) / int64(base))
		sum += costs[i]
	}
	costs[3] += want - sum // rounding
	costs, _, ok := fitCosts(costs)
	cs.HoldCost, cs.DriveCost, cs.ComputerCost, cs.HullCost = costs[0], costs[1], costs[2], costs[3]
	return want, ok
}

// fitCosts fits four costs into 1.03d's 16-bit ones. 1.03d prices a ship
// at the four added up, so a cost over the limit spills into the others
// (hull first) and the price stays; only a price over four times the
// limit is cut.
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
