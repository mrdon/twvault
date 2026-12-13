package world

// Terra's colonists are shared by every trader and grow back only
// overnight (the game's colonist_regen: 750 thousand a day by default),
// so in a game where the player and several rivals colonize, Terra runs
// dry. The rival sees that on its own screens: Terra refuses it, or
// gives it fewer than its holds would take. It remembers the days that
// happened and plans by them (goals/colonize.go, brain/builder.go).

// terraDryKept is the days of Terra running dry remembered.
const terraDryKept = 7

// TerraRanDry notes that Terra ran out of colonists today: none are
// left for another trip until tomorrow.
func (w *World) TerraRanDry() {
	w.TerraEmpty = true
	today := dayKey(w)
	d := w.Estate.TerraDry
	if len(d) == 0 || d[len(d)-1] != today {
		d = append(d, today)
	}
	if len(d) > terraDryKept {
		d = d[len(d)-terraDryKept:]
	}
	w.Estate.TerraDry = d
}

// TerraDryDays counts the days Terra ran dry in the last within days,
// today included.
func (w *World) TerraDryDays(within int) int {
	n := 0
	for _, d := range w.Estate.TerraDry {
		if w.Age(d) < within {
			n++
		}
	}
	return n
}
