// Package textui draws the helper's View as plain text lines, in the
// manner of TWX Proxy's menus: what a telnet front end would print, and
// what tests read to see what a player would be offered. It knows only
// assist's View and Input, as any front end should.
package textui

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Menu draws the view as a menu: the status line, the report if any,
// then each section with its items' keys.
func Menu(v assist.View) string {
	var b strings.Builder
	b.WriteString(Status(v) + "\n")
	b.WriteString(Report(v))
	if !v.Ready {
		return b.String()
	}
	for _, s := range v.Sections {
		fmt.Fprintf(&b, "-- %s\n", s.Title)
		for _, it := range s.Items {
			fmt.Fprintf(&b, "  %s  %s", it.Key, it.Label)
			if it.Detail != "" {
				fmt.Fprintf(&b, "  (%s)", it.Detail)
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// Groups draws the view's actions by kind (View.Groups), as a front
// end short of room does: a kind with a Likely item open, each item
// once; the others folded to their heading and a count. With nothing
// Likely, every kind is open.
func Groups(v assist.View) string {
	var b strings.Builder
	any := false
	for _, g := range v.Groups {
		any = any || g.Likely
	}
	for _, g := range v.Groups {
		var its []assist.Item
		seen := map[string]bool{}
		for _, s := range v.Sections {
			for _, it := range s.Items {
				if it.Group == g.ID && !seen[it.ID] {
					seen[it.ID] = true
					its = append(its, it)
				}
			}
		}
		if g.Likely || !any {
			fmt.Fprintf(&b, "-- %s\n", g.Title)
			for _, it := range its {
				fmt.Fprintf(&b, "  %s  %s\n", it.Key, it.Label)
			}
		} else {
			fmt.Fprintf(&b, "+ %s (%d)\n", g.Title, len(its))
		}
	}
	return b.String()
}

// Report draws the view's report, a table's cells split by " | ".
func Report(v assist.View) string {
	r := v.Report
	if r == nil {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "== %s\n", r.Title)
	if len(r.Columns) > 0 {
		fmt.Fprintf(&b, "%s\n", strings.Join(r.Columns, " | "))
	}
	for _, row := range r.Rows {
		fmt.Fprintf(&b, "%s\n", strings.ReplaceAll(row, "\t", " | "))
	}
	return b.String()
}

// Status is the one line a front end shows all the time.
func Status(v assist.View) string {
	if r := v.Running; r != nil {
		s := r.Label
		if r.Progress != "" {
			s += ": " + r.Progress
		}
		if r.Stopping {
			return s + ". Stopping after this step."
		}
		return s + ". Press Esc to stop."
	}
	if v.Note != "" {
		return v.Note
	}
	if v.Ready {
		return "Helper ready: $ for the menu."
	}
	return "Helper: waiting for the command prompt."
}

// Ship draws the player's own state, as a sidebar would.
func Ship(v assist.View) string {
	s := v.Ship
	if s == nil {
		return ""
	}
	var parts []string
	num := func(name string, n *int) {
		if n != nil {
			parts = append(parts, fmt.Sprintf("%s %d", name, *n))
		}
	}
	num("sector", s.Sector)
	num("turns", s.Turns)
	if s.Credits != nil {
		parts = append(parts, fmt.Sprintf("credits %d", *s.Credits))
	}
	num("holds", s.Holds)
	num("empty", s.HoldsEmpty)
	if c := s.Cargo; c != nil {
		parts = append(parts, fmt.Sprintf("cargo %d/%d/%d", c.FuelOre, c.Organics, c.Equipment))
	}
	num("colonists", s.Colonists)
	num("fighters", s.Fighters)
	num("shields", s.Shields)
	num("alignment", s.Alignment)
	num("experience", s.Experience)
	if s.ShipType != "" {
		parts = append(parts, s.ShipType)
	}
	return strings.Join(parts, ", ")
}

// Pick finds the item for a key, case ignored. A keyless item is never
// picked by key: PickID finds it.
func Pick(v assist.View, key string) (assist.Item, bool) {
	for _, s := range v.Sections {
		for _, it := range s.Items {
			if it.Key != "" && strings.EqualFold(it.Key, key) {
				return it, true
			}
		}
	}
	return assist.Item{}, false
}

// PickID finds the first item with an ID, as a click on it would.
func PickID(v assist.View, id string) (assist.Item, bool) {
	for _, s := range v.Sections {
		for _, it := range s.Items {
			if it.ID == id {
				return it, true
			}
		}
	}
	return assist.Item{}, false
}

// Section finds a section by its ID.
func Section(v assist.View, id string) (assist.Section, bool) {
	for _, s := range v.Sections {
		if s.ID == id {
			return s, true
		}
	}
	return assist.Section{}, false
}
