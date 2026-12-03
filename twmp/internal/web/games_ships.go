package web

import (
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/ships"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// statHeads are the ship table's column headings, short enough for one
// row per class; the full names are in each heading's title.
var statHeads = map[string]string{
	"hold_cost": "Hold $", "drive_cost": "Drive $", "computer_cost": "Comp $", "hull_cost": "Hull $",
	"max_holds": "Holds", "init_holds": "Start", "max_fighters": "Fighters", "max_shields": "Shields",
	"offense_odds": "Odds", "max_attack": "Wave", "max_mines": "Mines", "max_beacons": "Beacons",
	"max_genesis": "Genesis", "max_photons": "Photons", "long_range": "LR", "transwarp": "TW", "planet_scan": "PS",
}

type statHead struct{ Short, Name string }

func shipStatHeads() []statHead {
	var out []statHead
	for _, f := range ships.StatFields {
		out = append(out, statHead{statHeads[f.Key], f.Name})
	}
	return out
}

// statCell is one stat of one class on the form.
type statCell struct {
	Field   string // form field name
	Label   string // for screen readers: class and stat
	Bool    bool
	Checked bool
	Value   string
	Min     string
	Max     string
	Step    string
}

func statCells(c int, cs ships.ClassStats) []statCell {
	var out []statCell
	for _, f := range ships.StatFields {
		cell := statCell{Field: statField(c, f), Label: ships.StockNames[c] + " " + f.Name, Bool: f.Bool}
		switch {
		case f.Bool:
			cell.Checked = *f.Flag(&cs)
		case f.Tenths:
			cell.Value, cell.Min, cell.Max, cell.Step = tenths(*f.Int(&cs)), tenths(f.Min), tenths(ships.MaxStat), "0.1"
		default:
			cell.Value, cell.Min, cell.Max, cell.Step = strconv.Itoa(*f.Int(&cs)), strconv.Itoa(f.Min), strconv.Itoa(ships.MaxStat), "1"
		}
		out = append(out, cell)
	}
	return out
}

func statField(c int, f ships.StatField) string {
	return "ship_" + strconv.Itoa(c) + "_" + f.Key
}

func tenths(n int) string { return fmt.Sprintf("%d.%d", n/10, n%10) }

// shipStatsFromForm reads the ship table. A class whose row wasn't
// posted keeps its stock stats; the result is nil when every class is
// stock, so a game nobody edited carries no stats. problem names the
// first value that isn't a number.
func shipStatsFromForm(form url.Values) (stats *[ships.Classes]ships.ClassStats, problem string) {
	all := ships.StockClasses()
	for c := range all {
		cs := &all[c]
		if _, ok := form[statField(c, ships.StatFields[0])]; !ok {
			continue
		}
		for _, f := range ships.StatFields {
			v := strings.TrimSpace(form.Get(statField(c, f)))
			if f.Bool {
				*f.Flag(cs) = v != ""
				continue
			}
			n, err := strconv.Atoi(v)
			if f.Tenths {
				var x float64
				x, err = strconv.ParseFloat(v, 64)
				n = int(math.Round(x * 10))
			}
			if err != nil && problem == "" {
				problem = fmt.Sprintf("%s %s needs a number.", ships.StockNames[c], f.Name)
			}
			*f.Int(cs) = n
		}
	}
	if all == ships.StockClasses() {
		return nil, problem
	}
	return &all, problem
}

// changedStat is a class whose stats differ from stock, for the game
// page: e.g. "maximum holds 90 (75)".
type changedStat struct {
	Name    string
	Changes []string
}

func changedStats(s universes.Ships) []changedStat {
	ch := s.StatsChanged()
	stock := ships.StockClasses()
	var out []changedStat
	for c := range ships.Classes {
		if len(ch[c]) == 0 {
			continue
		}
		row := changedStat{Name: ships.StockNames[c]}
		if n, ok := s.Names[c]; ok {
			row.Name = n
		}
		for _, f := range ch[c] {
			got := s.Stats[c]
			switch {
			case f.Bool && *f.Flag(&got):
				row.Changes = append(row.Changes, f.Name)
			case f.Bool:
				row.Changes = append(row.Changes, "no "+f.Name)
			default:
				row.Changes = append(row.Changes, fmt.Sprintf("%s %s (stock %s)", f.Name,
					statNumber(f, *f.Int(&got)), statNumber(f, *f.Int(&stock[c]))))
			}
		}
		out = append(out, row)
	}
	return out
}

func statNumber(f ships.StatField, n int) string {
	if f.Tenths {
		return tenths(n)
	}
	return comma(n)
}

func comma(n int) string {
	s := strconv.Itoa(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}
