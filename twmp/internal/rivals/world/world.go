// Package world is what a rival believes about the game: built only
// from the L2 events its own session showed it (docs/events.md), so it
// knows no more than a player in its seat would. Apply folds in each
// event; the rest reads it.
//
// Nothing here iterates a Go map in an order that can reach a decision:
// readers sort, so the same events always give the same answers.
package world

import (
	"encoding/json"
	"slices"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/tw103d/fixes"
)

// World is a rival's beliefs.
type World struct {
	Status  events.Status          // the latest known value of each field
	Sectors map[int]*events.Sector // the latest display of each sector seen
	Ports   map[int]*PortInfo      // what it has learned about ports
	Here    int                    // the sector the ship is in, 0 before any is known

	// TurnsAtLogin is the turns left when the day's play began (nil
	// until known): turns used is that less Status.Turns.
	TurnsAtLogin *int
	// Cap is the most turns this play may use, 0 for the game's: see
	// Turns. Not remembered: each play sets its own.
	Cap int
	// CreditsAtLogin likewise, for reports.
	CreditsAtLogin *int64

	Notices []events.Notice // what happened to the rival today, in order
	Trades  []events.Trade  // completed trades today
	Busted  map[int]bool    // ports it was caught stealing at
	// BustedOn is the game day of each bust in Busted, when the game's
	// date was known ("" before): the helper's Hazards report says it.
	BustedOn map[int]string
	Mail     []events.Msg  // mail and messages read today
	News     []events.News // the Daily Journal entries seen
	// Encounter is the latest fighters or ship to stop the rival.
	Encounter *events.Encounter
	// Fled is the ships (by captain) the rival fled from today.
	Fled map[string]bool

	// Ships is the Shipyards' catalogue, by number, once read.
	Ships map[int]events.ShipSpec
	// NoShipyards: the Shipyards are closed (an unregistered game).
	NoShipyards bool
	// Refused is the ship classes the Shipyards wouldn't sell it today
	// (the Corporate FlagShip to a trader on no corporation): a
	// refusal isn't retried until tomorrow. Not remembered.
	Refused map[string]bool
	// TerraEmpty: Terra gave no colonists today. Every trader shares
	// its colonists and they come back only overnight, so no trip goes
	// for more until tomorrow. Not remembered.
	TerraEmpty bool
	// Avoids is the sectors the game's course plotter avoids, as last
	// listed: the game adds the sector where the ship was destroyed.
	Avoids map[int]bool
	// Wrecked: the ship was destroyed since Avoids was listed. The game
	// then avoids the sector it died in, which Avoids doesn't show yet.
	Wrecked bool
	// PlainFerrengal: Ferrengal's sector is like any other, kept out of
	// only for what is seen there (a player's helper; guards.go).
	PlainFerrengal bool
	// Danger is sectors seen holding someone else's mines or fighters:
	// the rival plans no routes through them.
	Danger map[int]bool
	// GuardSeen is the day others' fighters (and no mines) were last
	// seen in a Danger sector: such danger is forgiven after GuardDays
	// (guards.go).
	GuardSeen map[int]string
	// Scanned is sectors seen only from afar (a holo scan, a probe), not
	// yet visited; Links is the warps probes were seen to take, by the
	// sector they left; HoloAt is where the rival has holo scanned.
	Scanned map[int]*events.SectorView
	Links   map[int][]int
	// Map is every sector's warps, from the game's warp_map, when the
	// caller hands it over (a player's helper: warpmap.go). Rivals
	// never get it: they plan on what they have found. Not remembered:
	// the game sends it each session.
	Map    map[int][]int
	HoloAt map[int]bool
	// Probe is today's ether probes (scan.go).
	Probe Probing

	// Dock is the StarDock's sector as the game status lists it, when
	// the sysop shows it there; 0 otherwise.
	Dock int
	// Bank is the balance at the StarDock's Galactic Bank, as last
	// shown or reckoned from deposits and withdrawals.
	Bank int64

	// Date is the game day being played: it ages dropped pairs.
	Date time.Time
	// Regrowth is how fast the game's ports regrow, a rule of the game
	// the sysop set (market.go). Not remembered: the caller sets it.
	Regrowth fixes.PortRegen
	// Dropped is the pairs that stopped paying, by key, with the date.
	Dropped map[string]string
	// LastPair is the pair being worked, so a rival keeps to it from
	// one day to the next instead of choosing afresh.
	LastPair *Pair
	// TurnWorth is the credits a turn earns trading, as the pair last
	// chosen promised: what a detour or a trip to collect tolls weighs
	// a move at (tolls.go). 0 until a pair is chosen today.
	TurnWorth int
	// Others is where other traders' ships were last seen, by name;
	// Guards others' fighters guarding sectors; Grudges what traders
	// have done to the rival (others.go). Fights is today's fighting.
	Others  map[string]*Sighting
	Guards  map[int]Guard
	Grudges map[string]*Grudge
	Fights  Fights
	// TollsPaid is the tolls the rival paid today, in credits, by
	// sector: a stack on the way it works (tolls.go). Not remembered.
	TollsPaid map[int]int
	// Tolled is the tolls the rival has paid at each stack over the
	// days (tolls.go).
	Tolled map[int]*TollLog
	// Deaths is the sectors the rival's ship was destroyed in, with the
	// date: never a wall to break through (brain/cornered.go).
	Deaths map[int]string
	// Survival is what its losses taught it (scars.go).
	Survival
	// Detoured is the turns left when the rival last walked a detour
	// from a sector to another, by the two (agent/tolls.go). Not
	// remembered.
	Detoured map[[2]int]int
	// Ranks is today's rankings, by name; LastCombat the latest result
	// of the rival's own attack; Dared the guarded sectors it means to
	// fight its way into today (prey.go).
	Ranks map[string]events.Ranked
	// Standings is other traders' rankings from day to day
	// (standing.go).
	Standings  map[string]*Standing
	LastCombat *events.Combat
	Dared      map[int]bool
	// Killers is the traders the news says destroyed something, with
	// the latest date: armed and willing, wherever they are (others.go).
	Killers map[string]string
	// Victims is the traders whose ships the rival destroyed, with the
	// latest date: a hunter lets a victim rebuild before it strikes
	// again (knobs.K.HuntRest).
	Victims map[string]string
	// Ambition is the win the rival reaches for now, and AmbitionDate
	// the day it last chose or reconsidered it (brain/ambition.go).
	// Kept as strings so world needn't know the persona's types.
	Ambition     string
	AmbitionDate string

	// ParkedAt is the sector the rival left its ship in overnight with
	// fighters guarding it, 0 if it didn't: it recalls them in the
	// morning. Parked says it parked today: the day is over.
	ParkedAt int
	Parked   bool
	// ParkedWith is the guards left at ParkedAt.
	ParkedWith int
	// Lanes is the sectors on the major space lanes, where the night's
	// maintenance destroys fighters (lanes.go); Plotted the lane
	// courses charted so far; LaneLost the guards the Federation's mail
	// says it destroyed where the rival parked.
	Lanes    map[int]bool
	Plotted  map[string]bool
	LaneLost int
	// PhotonWave is how long a photon missile's wave lasts, in seconds,
	// from the game status: 0 while unknown or with photons off.
	// Photons is the photon missiles aboard, as the rival reckons them
	// from buying and firing (status does not show them).
	PhotonWave int
	Photons    int

	// Backdoor is the entrances of bubbles someone got into past the
	// rival's guard (bubbles.go); bubbles and adj cache the believed
	// bubbles and known warps both ways, as of bubblesAt sectors seen.
	Backdoor map[int]bool
	// Confirmed is the hiding places (a bubble's entrance, a corridor
	// sector) the course plotter found no back door into.
	Confirmed map[int]bool
	// Walled counts the times guards kept the rival (a hunter) from a
	// ship: the evidence that a photon ship would pay (goals/gear.go).
	Walled int
	// Blips are today's density readings that hint at a ship (density.go).
	Blips map[int]bool
	// Cloaked: the rival quits tonight with its cloak engaged.
	Cloaked bool
	// ForgetCloak: tonight the rival forgets to cloak, whatever it
	// carries (knobs.CloakLapse), so hunters get a chance at a rich
	// rival. Rolled once a day; not remembered.
	ForgetCloak bool
	// Plan is the day's plan so far, as brain encodes it, and PlanDate
	// the game day it is for: a rival plays a day in slices, and a
	// later slice carries on from it (brain/today.go).
	Plan     json.RawMessage
	PlanDate string
	// NoCloaks: the game doesn't let rivals cloak (rivals.Day.Cloaks).
	// Given each day; not remembered.
	NoCloaks bool
	// Wins is the game's targets, as its rules show every player
	// (zero: unknown or off). Given each day; not remembered.
	Wins      Wins
	bubbles   []Bubble
	adj       map[int][]int
	bubblesAt int

	// Estate is the rival's planets (estate.go).
	Estate Estate
	// Realm is the sectors it holds with its fighters (realm.go).
	Realm Realm
	// Jumps is today's TransWarp jumps; TurnsBy today's turns by the
	// goal that spent them (brain.play), for the season's report.
	Jumps   int
	TurnsBy map[string]int

	// Crime is today's evil path: steals, busts, planets blown up
	// (evil.go).
	Crime Crime

	// Prices is the latest price of one of each item bought at a shop
	// (holds, fighters, shields), by the buy event's item name.
	Prices map[string]int
}

// PortInfo is a port's class and trades as seen, and the latest
// report's amounts.
type PortInfo struct {
	Sector  int
	Name    string
	Class   int
	Trade   string // "BBS": buys or sells fuel ore, organics, equipment
	Report  []events.Product
	Visited bool // the rival traded or docked there
	// ReportDate is the game day of Report; Cap the most of each
	// product the port holds, learned from reports (market.go).
	ReportDate string         `json:",omitempty"`
	Cap        map[string]int `json:",omitempty"`
	// Draw is the tenths of a percent of each product others trade
	// away a day, learned from reports (market.go).
	Draw map[string]int `json:",omitempty"`
}

// New returns an empty world.
func New() *World {
	return &World{Sectors: map[int]*events.Sector{}, Ports: map[int]*PortInfo{}, Busted: map[int]bool{}}
}

// Apply folds in one event (its type and JSON line). Events it doesn't
// know are ignored, so new kinds in the stream break nothing.
func (w *World) Apply(typ string, line []byte) {
	w.applyEstate(typ, line)
	w.applyScars(typ, line)
	w.applyDrive(typ, line)
	w.applyRealm(typ, line)
	switch typ {
	case events.TypeStatus:
		var s events.Status
		if json.Unmarshal(line, &s) == nil {
			w.merge(&s)
		}
	case events.TypeSector:
		var s events.Sector
		if json.Unmarshal(line, &s) == nil {
			w.sector(&s)
		}
	case events.TypePort:
		var p events.Port
		if json.Unmarshal(line, &p) == nil && p.Sector != nil {
			pi := w.port(*p.Sector)
			pi.Name = p.Name
			w.report(pi, p.Products)
			w.onBoard(p.Products)
			if p.Class != nil {
				pi.Class = *p.Class
			}
		}
	case events.TypeTrade:
		var t events.Trade
		if json.Unmarshal(line, &t) == nil && t.Step == events.TradeDone {
			if t.Sector == nil && w.Here != 0 {
				here := w.Here // where it traded, for the day's report
				t.Sector = &here
			}
			w.Trades = append(w.Trades, t)
			if w.Here != 0 {
				w.port(w.Here).Visited = true
			}
			w.traded(&t)
		}
	case events.TypeNotice:
		var n events.Notice
		if json.Unmarshal(line, &n) == nil {
			w.Notices = append(w.Notices, n)
			w.fight(&n)
			w.laneNotice(&n)
			w.photonNotice(&n)
			w.crime(&n)
			switch {
			case n.Kind == "busted" && w.Here != 0:
				w.Busted[w.Here] = true
				if w.BustedOn == nil {
					w.BustedOn = map[int]string{}
				}
				w.BustedOn[w.Here] = ""
				if !w.Date.IsZero() {
					w.BustedOn[w.Here] = w.Date.Format(time.DateOnly)
				}
			case n.Kind == "ship_destroyed":
				w.Wrecked = true
				if n.Sector != nil {
					w.diedIn(*n.Sector)
				}
			}
		}
	case events.TypeCombat:
		var c events.Combat
		if json.Unmarshal(line, &c) == nil {
			w.combat(&c)
		}
	case events.TypeRankings:
		var rk events.Rankings
		if json.Unmarshal(line, &rk) == nil {
			w.Ranks = map[string]events.Ranked{}
			for _, t := range rk.Traders {
				w.Ranks[t.Name] = t
			}
			w.rank(&rk)
		}
	case events.TypeBuy:
		var b events.Buy
		if json.Unmarshal(line, &b) != nil {
			break
		}
		if b.Item == "fighters" && b.Count > 0 {
			w.Fights.Bought += b.Count
		}
		if b.Item == "photon_missiles" {
			w.Photons += b.Count
		}
		if b.Count > 0 && b.Price != nil && *b.Price > 0 {
			if w.Prices == nil {
				w.Prices = map[string]int{}
			}
			w.Prices[b.Item] = int(*b.Price) / b.Count
		}
	case events.TypeEncounter:
		var e events.Encounter
		if json.Unmarshal(line, &e) == nil {
			w.Encounter = &e
		}
	case events.TypeShipSpec:
		var s events.ShipSpec
		if json.Unmarshal(line, &s) == nil && s.Number > 0 {
			if w.Ships == nil {
				w.Ships = map[int]events.ShipSpec{}
			}
			w.Ships[s.Number] = s
		}
	case events.TypeGame:
		var g events.Game
		if json.Unmarshal(line, &g) == nil && g.Stardock != nil {
			w.Dock = *g.Stardock
		}
		if g.PhotonWave != nil {
			w.PhotonWave = *g.PhotonWave
		}
	case events.TypeBank:
		var b events.Bank
		if json.Unmarshal(line, &b) == nil {
			w.bank(&b)
		}
	case events.TypeScan:
		w.applyScan(line)
	case events.TypeAvoids:
		var a events.Avoids
		if json.Unmarshal(line, &a) == nil {
			w.Avoids = map[int]bool{}
			for _, s := range a.Sectors {
				w.Avoids[s] = true
			}
		}
	case events.TypeMsg:
		var m events.Msg
		if json.Unmarshal(line, &m) == nil {
			w.Mail = append(w.Mail, m)
		}
	case events.TypeNews:
		var n events.News
		if json.Unmarshal(line, &n) == nil {
			w.News = append(w.News, n)
			w.news(&n)
		}
	case events.TypeDone:
		var d events.Done
		if json.Unmarshal(line, &d) == nil && d.Sector != nil && d.Action == "move" {
			w.Here = *d.Sector
		}
		if d.Action == "buy_ship" && d.OK {
			w.Photons = 0 // the new ship comes with none
		}
	}
}

func (w *World) merge(s *events.Status) {
	st := &w.Status
	if s.Trader != "" {
		st.Trader = s.Trader
	}
	if s.Ship != "" {
		st.Ship, st.ShipType = s.Ship, s.ShipType
	}
	set(&st.Sector, s.Sector)
	set(&st.Turns, s.Turns)
	set(&st.Credits, s.Credits)
	set(&st.Holds, s.Holds)
	set(&st.HoldsEmpty, s.HoldsEmpty)
	set(&st.Colonists, s.Colonists)
	set(&st.Fighters, s.Fighters)
	set(&st.Shields, s.Shields)
	set(&st.Alignment, s.Alignment)
	set(&st.Experience, s.Experience)
	set(&st.Corp, s.Corp) // only the ship's info shows it: the last shown stands
	if s.Cargo != nil {
		st.Cargo = s.Cargo
	}
	if s.Gear != nil {
		st.Gear = s.Gear
	}
	if s.ShipLimits != nil {
		st.ShipLimits = s.ShipLimits
	}
	if s.Sector != nil {
		w.Here = *s.Sector
	}
}

func set[T any](dst **T, src *T) {
	if src != nil {
		v := *src
		*dst = &v
	}
}

func (w *World) sector(s *events.Sector) {
	if s.Source == events.SourceCIM {
		w.warpsOnly(s.Sector, s.Warps)
		return
	}
	if old := w.Sectors[s.Sector]; old != nil && len(s.Warps) == 0 {
		s.Warps = old.Warps // a display without warps keeps the known ones
	}
	w.Sectors[s.Sector] = s
	w.Here = s.Sector
	delete(w.Scanned, s.Sector) // seen up close now
	w.see(&s.SectorView)
	w.gonePrizes(&s.SectorView)
	w.dangerFrom(&s.SectorView)
	w.clearFrom(&s.SectorView)
	if p := s.Port; p != nil && p.Trade != "" {
		pi := w.port(s.Sector)
		pi.Name, pi.Class, pi.Trade = p.Name, p.Class, p.Trade
	}
}

func (w *World) port(sector int) *PortInfo {
	pi := w.Ports[sector]
	if pi == nil {
		pi = &PortInfo{Sector: sector}
		w.Ports[sector] = pi
	}
	return pi
}

func (w *World) bank(b *events.Bank) {
	switch {
	case b.Balance != nil:
		w.Bank = *b.Balance
	case b.Amount != nil && b.Action == "deposit":
		w.Bank += *b.Amount
	case b.Amount != nil && b.Action == "withdraw":
		w.Bank -= *b.Amount
	}
}

// Wealth is the credits aboard and in the bank.
func (w *World) Wealth() int64 { return w.Credits() + w.Bank }

// StartDay marks the day's starting turns and credits, once the status
// after login is known.
func (w *World) StartDay() {
	set(&w.TurnsAtLogin, w.Status.Turns)
	set(&w.CreditsAtLogin, w.Status.Credits)
}

// TurnsUsed is the turns spent since StartDay.
func (w *World) TurnsUsed() int {
	if w.TurnsAtLogin == nil || w.Status.Turns == nil {
		return 0
	}
	return *w.TurnsAtLogin - *w.Status.Turns
}

// Turns is the turns left to plan with, -1 if unknown: the game's, or
// fewer when this play is capped (Cap). Rivals play a day in slices
// around the human's turns, and the human plays as soon as a slice
// ends, so a slice's end is a night's end: parking, cloaking and
// banking all key off this count.
func (w *World) Turns() int {
	if w.Status.Turns == nil {
		return -1
	}
	t := *w.Status.Turns
	if w.Cap > 0 && w.TurnsAtLogin != nil {
		t = min(t, max(0, w.Cap-w.TurnsUsed()))
	}
	return t
}

// GameTurns is the turns the game has left for the rival today, -1 if
// unknown, whatever this play's Cap.
func (w *World) GameTurns() int {
	if w.Status.Turns == nil {
		return -1
	}
	return *w.Status.Turns
}

// Credits is the credits aboard, 0 if unknown.
func (w *World) Credits() int64 {
	if w.Status.Credits == nil {
		return 0
	}
	return *w.Status.Credits
}

// SectorIDs lists the sectors seen, in order.
func (w *World) SectorIDs() []int {
	ids := make([]int, 0, len(w.Sectors))
	for id := range w.Sectors {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// InPod says whether the rival flies an escape pod: its ship was
// destroyed.
func (w *World) InPod() bool { return w.Pod(w.Status.ShipType) }

// Flee records fleeing from a ship's captain today.
func (w *World) Flee(who string) {
	if w.Fled == nil {
		w.Fled = map[string]bool{}
	}
	w.Fled[who] = true
}
