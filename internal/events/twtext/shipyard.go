package twtext

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The Shipyards (1.03d registered). Their lists, "<7> CargoTran" (with
// the cost, buying), come at "Which ship are you interested in (?=List)
// ?"; a ship's specs are a picture with the class and number wrapped
// into it ("CargoTran ┌───...S\nhip Category #7"), then clean lines of
// "Label: value" pairs:
//
//	Basic Hold Cost: 25,000        Min Holds:    40       Maximum Holds:   125
//	                         TransWarp Drive?    No      Planet Scanner?   Yes
var (
	shipListRe = regexp.MustCompile(`^<(\d+)> (.+?)(?:\s{2,}([\d,]+))?$`)
	shipAskRe  = regexp.MustCompile(`^Which ship are you interested in`)
	shipNumRe  = regexp.MustCompile(`Category #\s*(\d+)`)
	specPairRe = regexp.MustCompile(`([A-Z][A-Za-z ./]*?)\s*[:?]\s*(\d[\d,]*(?:\.\d+)?(?::1)?|Yes|No)\b`)
	specMarker = "Ship Base Cost"
)

// shipyard returns the ship_spec event in t, and notes the Shipyards'
// lists so a spec can be named by its number.
func (d *Decoder) shipyard(t *events.Turn) *events.ShipSpec {
	if !strings.Contains(t.Text, specMarker) && !shipAskRe.MatchString(strings.TrimSpace(t.Prompt.Line)) {
		return nil
	}
	for _, l := range lines(t.Text) {
		if m := shipListRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			n, _ := strconv.Atoi(m[1])
			if d.shipClasses == nil {
				d.shipClasses = map[int]string{}
			}
			d.shipClasses[n] = m[2]
		}
	}
	if !strings.Contains(t.Text, specMarker) {
		return nil
	}
	s := &events.ShipSpec{}
	s.Source = events.SourceText
	if m := shipNumRe.FindStringSubmatch(strings.ReplaceAll(t.Text, "\n", "")); m != nil {
		s.Number, _ = strconv.Atoi(m[1])
		s.Class = d.shipClasses[s.Number]
	}
	ints := map[string]*int{
		"Basic Hold Cost": &s.HoldCost, "Min Holds": &s.MinHolds, "Maximum Holds": &s.MaxHolds,
		"Main Drive Cost": &s.DriveCost, "Max Fighters": &s.MaxFighters, "Maximum Shields": &s.MaxShields,
		"Computer Cost": &s.ComputerCost, "Move rate/day": &s.MovesPerDay, "Ship Hull Cost": &s.HullCost,
		"Mine Max": &s.MaxMines, "Beacon Max": &s.MaxBeacons, "Ship Base Cost": &s.Cost,
		"Genesis Max": &s.MaxGenesis, "Max Fighters Per Attack": &s.FightersPerAttack,
	}
	bools := map[string]*bool{"Long Range Scan": &s.LongRangeScan, "TransWarp Drive": &s.TransWarp,
		"Planet Scanner": &s.PlanetScanner, "Photon Missiles": &s.PhotonMissiles}
	for _, l := range lines(t.Text) {
		for _, m := range specPairRe.FindAllStringSubmatch(l, -1) {
			label := strings.TrimSpace(m[1])
			switch {
			case ints[label] != nil:
				*ints[label], _ = atoi(m[2])
			case bools[label] != nil:
				*bools[label] = m[2] == "Yes"
			case label == "Offensive Odds":
				s.OffensiveOdds, _ = strconv.ParseFloat(strings.TrimSuffix(m[2], ":1"), 64)
			}
		}
	}
	if s.Cost == 0 || s.MaxHolds == 0 {
		return nil // not the whole screen
	}
	return s
}
