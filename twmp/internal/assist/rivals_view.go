package assist

import (
	"cmp"
	"context"
	"slices"
	"time"
)

// Other traders for the model (TraderView.Rivals): only what the
// player was shown. The game's rankings and Daily Journal (every
// player sees them), the Daily Log's bulletins (warnings at 75% of a
// target, targets met, experience surges, wins: never where), and
// what their own session saw: ships in sectors, others' fighters, who
// hurt them. Each trader by handle (game_view.go), never by name.

// KnownRivals is the other traders as the player knows them.
type KnownRivals struct {
	// Rankings are the game's latest, from the game page ("page") or
	// the player's own last listing ("session"), DaysAgo old.
	Rankings     []RivalRank  `json:"rankings"`
	RankingsFrom string       `json:"rankings_from,omitempty"`
	RankedDays   *int         `json:"rankings_days_ago,omitempty"`
	Bulletins    []RivalNote  `json:"bulletins"`
	News         []RivalNews  `json:"news"`
	Seen         []RivalShip  `json:"ships_seen"`
	Guards       []RivalGuard `json:"fighters_seen"`
	HurtYou      []RivalNote  `json:"hurt_you,omitempty"`
	More         int          `json:"more,omitempty"` // left out past the caps
	Note         string       `json:"note,omitempty"`
}

// RivalRank is a trader of the rankings: experience and alignment when
// listed by values, corp its number, ship its type.
type RivalRank struct {
	Who        string `json:"who"`
	Experience *int   `json:"experience,omitempty"`
	Alignment  *int   `json:"alignment,omitempty"`
	Corp       *int   `json:"corp,omitempty"`
	Ship       string `json:"ship_type,omitempty"`
}

// RivalNote is a bulletin (Kind warn/complete/surge/won/settled, Win)
// or a grudge (Kind the worst done, Weight), about Who, DaysAgo old.
type RivalNote struct {
	Kind    string `json:"kind"`
	Win     string `json:"win,omitempty"`
	Who     string `json:"who,omitempty"`
	Weight  int    `json:"weight,omitempty"`
	DaysAgo int    `json:"days_ago"`
}

// RivalNews is a Daily Journal entry: Kind (attacked, destroyed, lost,
// invaded, ...) about Who on the game's Day.
type RivalNews struct {
	Kind string `json:"kind"`
	Who  string `json:"who,omitempty"`
	Day  string `json:"day,omitempty"`
}

// RivalShip is where the player last saw another trader's ship.
type RivalShip struct {
	Who      string `json:"who"`
	Sector   int    `json:"sector"`
	DaysAgo  int    `json:"days_ago"`
	Fighters int    `json:"fighters,omitempty"`
	Ship     string `json:"ship_type,omitempty"`
}

// RivalGuard is someone else's fighters the player saw in a sector.
type RivalGuard struct {
	Sector int    `json:"sector"`
	Who    string `json:"who,omitempty"`
	Count  int    `json:"count"`
	Mode   string `json:"mode,omitempty"`
}

// Caps keep the answer within the trader tools' cut.
const (
	viewRanks     = 15
	viewBulletins = 8
	viewNews      = 8
	viewShips     = 10
	viewGuards2   = 12
	viewGrudges   = 5
)

func (v traderView) Rivals(ctx context.Context) (KnownRivals, error) {
	return viewFacts(ctx, v, (*helper).knownRivals)
}

func (h *helper) knownRivals(g GameFacts) KnownRivals {
	hs := h.handles(g)
	out := KnownRivals{Rankings: []RivalRank{}, Bulletins: []RivalNote{}, News: []RivalNews{},
		Seen: []RivalShip{}, Guards: []RivalGuard{}}
	ranks := h.rankings(g)
	switch {
	case len(g.Rankings) > 0:
		out.RankingsFrom = "page"
		d := daysSince(g.RankedAt)
		out.RankedDays = &d
	case len(ranks) > 0:
		out.RankingsFrom = "session"
	default:
		out.Note = "No rankings listed yet: the game's computer lists them (C, then L)."
	}
	for i, t := range ranks {
		who := hs.of(t.Name)
		if i >= viewRanks && who != "you" {
			out.More++
			continue
		}
		out.Rankings = append(out.Rankings, RivalRank{Who: who, Experience: t.Experience,
			Alignment: t.Alignment, Corp: t.Corp, Ship: t.Ship})
	}
	for i, b := range g.Bulletins {
		if i == viewBulletins {
			out.More += len(g.Bulletins) - i
			break
		}
		who := hs.of(b.Who)
		if who == "" {
			who = hs.in(b.Text)
		}
		out.Bulletins = append(out.Bulletins, RivalNote{Kind: b.Kind, Win: b.Win, Who: who, DaysAgo: daysSince(b.At)})
	}
	n := 0
	for _, e := range g.News {
		if e.Kind == "" || e.Kind == "announcement" || e.Kind == "ferrengi" {
			continue // a player's words, or no one's move
		}
		if n == viewNews {
			out.More++
			continue
		}
		n++
		out.News = append(out.News, RivalNews{Kind: e.Kind, Who: hs.of(e.Who), Day: e.Day})
	}
	h.seenRivals(hs, &out)
	return out
}

// seenRivals adds what the player's own session saw of other traders.
func (h *helper) seenRivals(hs *handles, out *KnownRivals) {
	names := h.w.OthersByName()
	slices.SortStableFunc(names, func(a, b string) int {
		return cmp.Compare(h.w.Age(h.w.Others[a].Date), h.w.Age(h.w.Others[b].Date))
	})
	for i, name := range names {
		if i == viewShips {
			out.More += len(names) - i
			break
		}
		s := h.w.Others[name]
		out.Seen = append(out.Seen, RivalShip{Who: hs.of(name), Sector: s.Sector, DaysAgo: h.w.Age(s.Date),
			Fighters: s.Fighters, Ship: s.ShipType})
	}
	secs := sortedSectors(h.w.Guards)
	slices.SortStableFunc(secs, func(a, b int) int { return cmp.Compare(h.w.Guards[b].Count, h.w.Guards[a].Count) })
	for i, s := range secs {
		if i == viewGuards2 {
			out.More += len(secs) - i
			break
		}
		g := h.w.Guards[s]
		out.Guards = append(out.Guards, RivalGuard{Sector: s, Who: hs.of(g.Owner), Count: g.Count, Mode: g.Mode})
	}
	var grudges []string
	for name := range h.w.Grudges {
		grudges = append(grudges, name)
	}
	slices.SortFunc(grudges, func(a, b string) int {
		return cmp.Or(cmp.Compare(h.w.Grudges[b].Weight, h.w.Grudges[a].Weight), cmp.Compare(a, b))
	})
	for i, name := range grudges {
		if i == viewGrudges {
			break
		}
		g := h.w.Grudges[name]
		out.HurtYou = append(out.HurtYou, RivalNote{Kind: "attacked", Who: hs.of(name), Weight: g.Weight,
			DaysAgo: h.w.Age(g.Date)})
	}
}

// daysSince is the whole days since t, 0 for the zero time.
func daysSince(t time.Time) int {
	if t.IsZero() {
		return 0
	}
	return max(int(time.Since(t).Hours()/24), 0)
}
