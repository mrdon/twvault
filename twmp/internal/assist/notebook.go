package assist

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// notes is the helper's own part of the notebook: the player's
// settings and last answers, and what it learned of the game's turn
// costs. It is kept under "helper" beside the world's memory in one
// JSON object, so a notebook saved before it existed still loads, and
// the world reads its part without knowing this one.
type notes struct {
	Keep   int    `json:"keep,omitempty"`
	Haggle string `json:"haggle,omitempty"` // "best" (default) or "quick"
	// StopAt is the "Stop at port %" setting; nil: the default
	// (stock.go).
	StopAt *int `json:"stop_at,omitempty"`
	// The last colonize answers: the defaults of the next.
	Trips int    `json:"trips,omitempty"`
	Group string `json:"group,omitempty"`
	// Sectors is the universe's size, once a game listing showed it.
	Sectors int `json:"sectors,omitempty"`
	// MaxPlanets is the planets one sector may hold, once a game
	// listing showed it (1.03d's V: "Planets per sector: 5").
	MaxPlanets int `json:"max_planets,omitempty"`
	// PerWarp is the turns a one-hop move took, once seen; Cost the
	// most turns each other action took; MaxPath the longest course
	// known, in hops: the guess for a move with no known route.
	PerWarp int            `json:"per_warp,omitempty"`
	Cost    map[string]int `json:"cost,omitempty"`
	MaxPath int            `json:"max_path,omitempty"`
	// Hazards is the sectors the ship was hurt or destroyed in, and why:
	// errands never route into them again (the game's own avoid list,
	// World.Avoids, counts too).
	Hazards map[int]hazard `json:"hazards,omitempty"`
	// PortSeen is when each port's latest report was shown, Unix
	// seconds by sector: its age within a day (port.go).
	PortSeen map[int]int64 `json:"port_seen,omitempty"`
	// Suspects is the sectors a scan made the helper keep out of, by
	// the day of the scan: routes avoid that day's (scan.go).
	Suspects map[int]suspect `json:"suspects,omitempty"`
	// Last is the player's last answer to each remembered question:
	// its next default (remember.go).
	Last map[string]string `json:"last,omitempty"`
	// SectorNotes is the player's own note on each sector
	// (sector_notes.go).
	SectorNotes map[int]string `json:"sector_notes,omitempty"`
	// Fighters is the player's own fighters left in space, as their
	// listing, deploys and displays showed them (estate_view.go).
	Fighters *ownFighters `json:"fighters,omitempty"`
	// Densities is the latest density scan reading of each sector, by
	// game day, for the sector map (nearby.go).
	Densities map[int]densityReading `json:"densities,omitempty"`
	// ShownDay is the game day (gameDay) each sector was last displayed
	// up close, by holo or by probe; ShownSince the day it began, so a
	// sector seen before is known to be at least that old
	// (shown_days.go).
	ShownDay   map[int]int `json:"shown_day,omitempty"`
	ShownSince int         `json:"shown_since,omitempty"`
	// LastSteal is the sector of the player's own last steal or rob,
	// whatever came of it (last_steal.go).
	LastSteal int `json:"last_steal,omitempty"`
	// UGPassword is the StarDock Underground's password, as the grimy
	// trader last told it; forgotten when the door turns it away
	// (underground.go).
	UGPassword string `json:"underground_password,omitempty"`
}

const (
	haggleBest  = "best"
	haggleQuick = "quick"
)

func (n *notes) haggle() string {
	if n.Haggle == haggleQuick {
		return haggleQuick
	}
	return haggleBest
}

// haggleExact is the trade action's haggle for the "best" setting: it
// works out the port's hidden price from its counters (1.03d's own
// formula) and bids it, as Elder Prophet's Perfect Haggle does for 2002
// v3 (docs/events.md). A game without it refuses it, and the helper
// haggles "auto" instead (assist.go noBest).
const haggleExact = "exact"

// haggleMode is the trade action's haggle value for the setting.
func (n *notes) haggleMode() string {
	if n.haggle() == haggleQuick {
		return "none"
	}
	return haggleExact
}

// refusable says whether a game may refuse the haggle mode, and the
// helper then haggles "auto" instead.
func refusable(mode string) bool { return mode == haggleExact }

func (n *notes) trips() int {
	if n.Trips > 0 {
		return n.Trips
	}
	return defaultTrips
}

func (n *notes) group() string {
	if slices.Contains(world.Products, n.Group) {
		return n.Group
	}
	return "organics"
}

// groupChoices are the production groups by the game's names.
func groupChoices() []string {
	var out []string
	for _, p := range world.Products {
		out = append(out, product(p))
	}
	return out
}

// groupOf reads a "Work on" answer back to a product.
func groupOf(answer string) (string, bool) {
	for _, p := range world.Products {
		if strings.EqualFold(answer, product(p)) || strings.EqualFold(answer, p) {
			return p, true
		}
	}
	return "", false
}

// recall loads a notebook: the world's memory and the helper's notes.
// What it can't read is started afresh (the caller logs it).
func (h *helper) recall(b []byte) error {
	var top struct {
		Helper *notes `json:"helper"`
	}
	if err := json.Unmarshal(b, &top); err != nil {
		return err
	}
	if top.Helper != nil {
		h.nb = *top.Helper
	}
	return h.w.Recall(b)
}

// notebook is what Store.Save keeps.
func (h *helper) notebook() ([]byte, error) {
	b, err := h.w.Memory()
	if err != nil {
		return nil, err
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return nil, err
	}
	if top["helper"], err = json.Marshal(h.nb); err != nil {
		return nil, err
	}
	return json.Marshal(top)
}
