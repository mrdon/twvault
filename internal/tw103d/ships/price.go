package ships

import "fmt"

// MaxPrice is the highest shipyard price 1.03d can store: its four
// 16-bit costs, each at the most.
const MaxPrice = 4 * MaxStat

// IsCost reports whether f is one of the four costs whose sum is the
// class's price. The game only ever uses the sum, so sysops (and the
// form) set the price, not the parts.
func (f StatField) IsCost() bool {
	switch f.Key {
	case "hold_cost", "drive_cost", "computer_cost", "hull_cost":
		return true
	}
	return false
}

// SetPrice sets c's costs to add up to p, split in split's proportions
// (e.g. the class's stock costs). A cost over MaxStat spills into the
// others, hull first, so any price up to MaxPrice fits.
func (c *ClassStats) SetPrice(p int, split ClassStats) error {
	if p < 0 || p > MaxPrice {
		return fmt.Errorf("price must be 0 to %d", MaxPrice)
	}
	costs := [4]int{split.HoldCost, split.DriveCost, split.ComputerCost, split.HullCost}
	base, sum := split.Price(), 0
	for i := range costs {
		if base > 0 {
			costs[i] = int(int64(costs[i]) * int64(p) / int64(base))
		} else {
			costs[i] = 0
		}
		sum += costs[i]
	}
	costs[3] += p - sum // rounding, or all of it when split has no costs
	spill := 0
	for i := range costs {
		if costs[i] > MaxStat {
			spill += costs[i] - MaxStat
			costs[i] = MaxStat
		}
	}
	for _, i := range []int{3, 2, 1, 0} {
		room := min(MaxStat-costs[i], spill)
		costs[i] += room
		spill -= room
	}
	c.HoldCost, c.DriveCost, c.ComputerCost, c.HullCost = costs[0], costs[1], costs[2], costs[3]
	return nil
}
