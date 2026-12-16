package assist

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/mrdon/twvault/internal/events"
)

// The player's estate for the model (TraderView.Estate): their own
// planets, the fighters they left in space, their bank, corporation and
// gear. Only what their own session showed them; no names (a planet's
// is whatever its maker typed, and a claimed one's someone else's).

// ownFighters is the player's own fighters in space, by sector: set
// from the game's listing (G, every sector of theirs), then kept up by
// their deploys, the displays of those sectors and the mail that some
// were destroyed. Personal fighters only: a corporation's count for no
// trader's win (docs/victories.md).
type ownFighters struct {
	// Listed is the game day of the last listing, "" if never listed.
	Listed  string             `json:"listed,omitempty"`
	Sectors map[int]ownFighter `json:"sectors,omitempty"`
}

type ownFighter struct {
	Count int    `json:"count"`
	Mode  string `json:"mode,omitempty"`
}

func (f *ownFighters) set(s, n int, mode string) {
	if n <= 0 {
		delete(f.Sectors, s)
		return
	}
	if f.Sectors == nil {
		f.Sectors = map[int]ownFighter{}
	}
	if mode == "" {
		mode = f.Sectors[s].Mode
	}
	f.Sectors[s] = ownFighter{Count: n, Mode: mode}
}

// noteFighters keeps nb.Fighters from an event.
func (h *helper) noteFighters(typ string, line []byte) {
	f := h.nb.Fighters
	switch typ {
	case events.TypeDeployed:
		var d events.DeployedList
		if json.Unmarshal(line, &d) != nil || d.Item != "fighters" {
			return
		}
		f = &ownFighters{Listed: h.w.Date.Format(time.DateOnly)}
		for _, s := range d.Sectors {
			if s.Owner == "personal" {
				f.set(s.Sector, s.Count, s.Mode)
			}
		}
		h.nb.Fighters = f
	case events.TypeDeploy:
		var d events.Deploy
		if json.Unmarshal(line, &d) != nil || d.Item != "fighters" || d.Sector == nil {
			return
		}
		if f == nil {
			f = &ownFighters{}
			h.nb.Fighters = f
		}
		f.set(*d.Sector, d.Count, d.Mode)
	case events.TypeSector:
		var s events.Sector
		if f == nil || json.Unmarshal(line, &s) != nil || s.Source == events.SourceCIM {
			return
		}
		if d := s.Fighters; d != nil && d.Owner == "yours" {
			f.set(s.Sector, d.Count, d.Mode)
		} else {
			f.set(s.Sector, 0, "")
		}
	case events.TypeNotice:
		var n events.Notice
		if f == nil || json.Unmarshal(line, &n) != nil || n.Sector == nil {
			return
		}
		switch n.Kind {
		case "fighters_destroyed", "fighters_lost":
			if n.Count != nil {
				f.set(*n.Sector, f.Sectors[*n.Sector].Count-*n.Count, "")
			}
		case "lane_cleared":
			if n.Product == "" || n.Product == "fighters" {
				f.set(*n.Sector, 0, "")
			}
		}
	}
}

// ownFightersBySector is the player's fighters in each sector.
func (h *helper) ownFightersBySector() map[int]int {
	out := map[int]int{}
	if f := h.nb.Fighters; f != nil {
		for s, d := range f.Sectors {
			out[s] = d.Count
		}
	}
	return out
}

// KnownEstate is what the player owns beyond their ship, as their
// session showed it.
type KnownEstate struct {
	Corp *int `json:"corp,omitempty"` // their corporation's number
	// Bank is the Galactic Bank balance as last shown or deposited, nil
	// if the helper never saw the bank used.
	Bank         *int64         `json:"bank,omitempty"`
	Gear         *events.Gear   `json:"gear,omitempty"`
	TimesBlownUp *int           `json:"times_blown_up,omitempty"`
	Planets      []EstatePlanet `json:"planets"`
	PlanetsMore  int            `json:"planets_more,omitempty"`
	Fighters     EstateFighters `json:"fighters"`
}

// EstatePlanet is one of the player's planets, its last display
// projected to today. Corp: their corporation's, which counts for no
// trader's win.
type EstatePlanet struct {
	Sector    int    `json:"sector"`
	Number    int    `json:"number,omitempty"`
	Class     string `json:"class,omitempty"`
	Citadel   int    `json:"citadel"`
	Building  int    `json:"building,omitempty"` // the level under construction
	BuildDays int    `json:"build_days,omitempty"`
	Treasury  int64  `json:"treasury,omitempty"`
	Fighters  int    `json:"fighters,omitempty"`
	Colonists int    `json:"colonists,omitempty"` // thousands, all groups
	Corp      bool   `json:"corp,omitempty"`
	SeenDays  int    `json:"seen_days_ago"`
}

// EstateFighters is the player's own fighters in space.
type EstateFighters struct {
	// Listed is the game day of the last full listing, "" if never.
	Listed  string        `json:"listed,omitempty"`
	Total   int           `json:"total"`
	Sectors int           `json:"sectors"`
	List    []EstateGuard `json:"list"`
	More    int           `json:"more,omitempty"`
}

// EstateGuard is the player's fighters in one sector.
type EstateGuard struct {
	Sector int    `json:"sector"`
	Count  int    `json:"count"`
	Mode   string `json:"mode,omitempty"`
}

const (
	viewPlanets = 20
	viewGuards  = 40
)

func (v traderView) Estate(ctx context.Context) (KnownEstate, error) {
	return onHelper(ctx, v.h, (*helper).knownEstate)
}

func (h *helper) knownEstate() KnownEstate {
	s := h.self.Status
	e := KnownEstate{Corp: s.Corp, Gear: s.Gear, TimesBlownUp: s.TimesBlownUp, Planets: []EstatePlanet{}}
	if h.bankSeen() {
		b := h.w.Bank
		e.Bank = &b
	}
	ps := h.planets(h.hopsFrom(h.w.Here))
	for i, raw := range ps {
		if i == viewPlanets {
			e.PlanetsMore = len(ps) - i
			break
		}
		p := h.w.Now(&raw)
		ep := EstatePlanet{Sector: p.Sector, Number: p.Number, Class: p.Class, Citadel: p.Citadel,
			BuildDays: p.BuildDays, Treasury: p.Treasury, Fighters: p.Fighters, Corp: p.Corp != 0}
		if p.BuildDays > 0 || p.Building != "" {
			ep.Building = p.Citadel + 1
		}
		for _, c := range p.Colonists {
			ep.Colonists += c
		}
		if p.Seen != "" {
			ep.SeenDays = max(0, h.w.Age(p.Seen))
		}
		e.Planets = append(e.Planets, ep)
	}
	if f := h.nb.Fighters; f != nil {
		e.Fighters.Listed = f.Listed
		e.Fighters.List = []EstateGuard{}
		secs := sortedSectors(f.Sectors)
		// The biggest stacks first: those are the ones a win counts.
		slices.SortStableFunc(secs, func(a, b int) int { return cmp.Compare(f.Sectors[b].Count, f.Sectors[a].Count) })
		for i, sec := range secs {
			d := f.Sectors[sec]
			e.Fighters.Total += d.Count
			if i >= viewGuards {
				e.Fighters.More++
				continue
			}
			e.Fighters.List = append(e.Fighters.List, EstateGuard{Sector: sec, Count: d.Count, Mode: d.Mode})
		}
		e.Fighters.Sectors = len(secs)
	}
	return e
}

// bankSeen: the helper saw a bank balance or a deposit (world.Bank is
// 0 both when empty and when never seen).
func (h *helper) bankSeen() bool { return h.w.Bank != 0 }
