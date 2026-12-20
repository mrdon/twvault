package web

import (
	"strconv"
	"strings"

	"github.com/mrdon/twvault/internal/tw103d/fixes"
	"github.com/mrdon/twvault/internal/tw103d/settings"
	"github.com/mrdon/twvault/twmp/internal/presets"
	"github.com/mrdon/twvault/twmp/internal/textfmt"
	"github.com/mrdon/twvault/twmp/internal/universes"
)

// gameEdits is the line in Browse games that lists what the creator
// changed from where the game started (its preset, or Classic), so a
// veteran sees the edit before joining, e.g. "5,000 starting credits ·
// Ship prices 50% · Port trades shown · 2 rivals". Turns and add-ons are
// on the rules line; the game page has the details.
func gameEdits(u *universes.Universe, rivals int) string {
	base := classicSettings()
	p, fromPreset := presets.Lookup(u.Preset)
	if fromPreset {
		base = p.Settings
	}
	var parts []string
	for _, f := range settings.Fields {
		if f.Key == "turns_per_day" {
			continue
		}
		if n := u.Settings.Get(f.Key); n != base.Get(f.Key) {
			parts = append(parts, settingEdit(f, n))
		}
	}
	if pc := u.Ships.PricePercent; pc != 0 && pc != 100 {
		parts = append(parts, "Ship prices "+strconv.Itoa(pc)+"%")
	}
	if n := len(u.Ships.Names.Changed()); n > 0 && !fromPreset {
		parts = append(parts, plural(n, "renamed ship"))
	}
	if len(u.Ships.StatsChanged()) > 0 && !(fromPreset && p.ShipStats != nil) {
		parts = append(parts, "Ship stats edited")
	}
	if u.PortTrades() {
		parts = append(parts, "Port trades shown")
	}
	for _, b := range u.Backports() {
		parts = append(parts, b.Name)
	}
	if u.DayEnds == universes.DayAllDone {
		parts = append(parts, "Day ends when all are done")
	}
	n := 0
	for _, id := range u.Fixes {
		if fixes.KindOf(id) == fixes.BugFix {
			n++
		}
	}
	switch {
	case n == 1:
		parts = append(parts, "1 bug fix")
	case n > 1:
		parts = append(parts, strconv.Itoa(n)+" bug fixes")
	}
	if rivals > 0 {
		parts = append(parts, plural(rivals, "bot"))
	}
	return strings.Join(parts, " · ")
}

// settingEdit says a setting's value in a few words for the edits line.
func settingEdit(f settings.Field, n int) string {
	num := textfmt.Comma(n)
	switch f.Key {
	case "initial_credits":
		return num + " starting credits"
	case "initial_fighters":
		return num + " starting fighters"
	case "initial_holds":
		return num + " starting holds"
	case "inactive_days":
		return "Idle traders deleted after " + plural(n, "day")
	case "ferrengi_regen":
		return "Ferrengi regen " + num + "%"
	case "ferrengi_move":
		return "Ferrengi move 1 in " + num
	case "alien_move":
		return "Aliens move 1 in " + num
	case "lock_aliases":
		return yesNo(n, "Real names only", "Aliases allowed")
	case "show_stardock":
		return yesNo(n, "StarDock shown", "StarDock hidden")
	case "max_corp_members":
		if n == 0 {
			return "Corps of any size"
		}
		return "Corps of " + num
	case "max_planets_sector":
		return plural(n, "planet") + " a sector"
	case "colonist_regen":
		return num + " colonists a day"
	case "fedspace_ship_limit":
		switch n {
		case 0:
			return "FedSpace cleared nightly"
		case 151:
			return "No FedSpace limit"
		}
		return "FedSpace holds " + plural(n, "ship")
	case "photon_duration":
		if n == 0 {
			return "No photon missiles"
		}
		return "Photon waves " + num + "s"
	case "port_regen":
		if n == 0 {
			return "Ports never regrow"
		}
		return "Ports regrow " + num + "% a day"
	case "port_regen_days":
		return "Ports catch up " + plural(n, "day")
	case "login_tax":
		if n == 0 {
			return "No login tax"
		}
		return num + "% login tax"
	}
	if f.Bool {
		return f.Name + yesNo(n, ": yes", ": no")
	}
	return f.Name + ": " + num
}

func yesNo(n int, yes, no string) string {
	if n != 0 {
		return yes
	}
	return no
}
