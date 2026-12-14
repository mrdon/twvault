package world

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// memoryFormat is the memory file's format number. A newer rival reads
// an older file and fills in defaults; it never reads a newer one.
const memoryFormat = 1

// knobs.K.RetryAfter is how many days a dropped pair rests before it is tried
// again: 1.03d's ports regrow 5% a day unless the game changed it.

// memory is what survives the night: the map and ports the rival was
// shown, and what it learned about them. Today's events are not kept.
type memory struct {
	V           int                        `json:"v"`
	Sectors     map[int]*events.Sector     `json:"sectors"`
	Ports       map[int]*PortInfo          `json:"ports"`
	Busted      map[int]bool               `json:"busted,omitempty"`
	BustedOn    map[int]string             `json:"busted_on,omitempty"`
	Dropped     map[string]string          `json:"dropped,omitempty"` // pair key: the date it was dropped
	LastPair    *Pair                      `json:"last_pair,omitempty"`
	Prices      map[string]int             `json:"prices,omitempty"`
	Ships       map[int]events.ShipSpec    `json:"ships,omitempty"`
	NoShipyards bool                       `json:"no_shipyards,omitempty"`
	Danger      map[int]bool               `json:"danger,omitempty"`
	Scanned     map[int]*events.SectorView `json:"scanned,omitempty"`
	Links       map[int][]int              `json:"links,omitempty"`
	HoloAt      map[int]bool               `json:"holo_at,omitempty"`
	Bank        int64                      `json:"bank,omitempty"`
	Others      map[string]*Sighting       `json:"others,omitempty"`
	Guards      map[int]Guard              `json:"guards,omitempty"`
	Grudges     map[string]*Grudge         `json:"grudges,omitempty"`
	Ambition    string                     `json:"ambition,omitempty"`
	AmbitionAt  string                     `json:"ambition_date,omitempty"`
	ParkedAt    int                        `json:"parked_at,omitempty"`
	GuardSeen   map[int]string             `json:"guard_seen,omitempty"`
	Victims     map[string]string          `json:"victims,omitempty"`
	Killers     map[string]string          `json:"killers,omitempty"`
	ParkedWith  int                        `json:"parked_with,omitempty"`
	Lanes       map[int]bool               `json:"lanes,omitempty"`
	Plotted     map[string]bool            `json:"lanes_plotted,omitempty"`
	Photons     int                        `json:"photons,omitempty"`
	Backdoor    map[int]bool               `json:"backdoor,omitempty"`
	Confirmed   map[int]bool               `json:"confirmed,omitempty"`
	Walled      int                        `json:"walled,omitempty"`
	Estate      *Estate                    `json:"estate,omitempty"`
	Realm       *Realm                     `json:"realm,omitempty"`
	Probe       *Probing                   `json:"probe,omitempty"`
	Tolled      map[int]*TollLog           `json:"tolled,omitempty"`
	Deaths      map[int]string             `json:"deaths,omitempty"`
	Standings   map[string]*Standing       `json:"standings,omitempty"`
	Scars       map[int]*Scar              `json:"scars,omitempty"`
	Wrecks      []string                   `json:"wrecks,omitempty"`
	Raids       map[string]*Raid           `json:"raids,omitempty"`
	// Plan is the day's plan so far (brain/today.go), for the day
	// PlanDate: kept so a later slice of the same day carries on.
	Plan     json.RawMessage   `json:"plan,omitempty"`
	PlanDate string            `json:"plan_date,omitempty"`
	Armed    map[string]*Armed `json:"armed,omitempty"`
}

// Load restores what the rival remembers from path. A missing file is
// a rival's first day: nothing to remember.
func (w *World) Load(path string) error {
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := w.Recall(b); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// Recall restores what Memory gave: a player's helper keeps it in its
// own store rather than a file in the game.
func (w *World) Recall(b []byte) error {
	var m memory
	if err := json.Unmarshal(b, &m); err != nil {
		return err
	}
	if m.V > memoryFormat {
		return fmt.Errorf("memory format %d is newer than %d", m.V, memoryFormat)
	}
	if m.Sectors != nil {
		w.Sectors = m.Sectors
	}
	if m.Ports != nil {
		w.Ports = m.Ports
	}
	w.BustedOn = m.BustedOn
	if m.Busted != nil {
		w.Busted = m.Busted
	}
	if m.Dropped != nil {
		w.Dropped = m.Dropped
	}
	w.LastPair, w.Prices = m.LastPair, m.Prices
	w.Ships, w.NoShipyards, w.Danger = m.Ships, m.NoShipyards, m.Danger
	w.Scanned, w.Links, w.HoloAt = m.Scanned, m.Links, m.HoloAt
	w.Bank = m.Bank
	w.Others, w.Guards, w.Grudges = m.Others, m.Guards, m.Grudges
	w.Ambition, w.AmbitionDate = m.Ambition, m.AmbitionAt
	w.ParkedAt, w.GuardSeen = m.ParkedAt, m.GuardSeen
	w.Victims, w.Killers = m.Victims, m.Killers
	w.ParkedWith, w.Lanes, w.Plotted, w.Photons, w.Backdoor = m.ParkedWith, m.Lanes, m.Plotted, m.Photons, m.Backdoor
	w.Confirmed, w.Walled, w.Standings = m.Confirmed, m.Walled, m.Standings
	w.Plan, w.PlanDate = m.Plan, m.PlanDate
	w.Tolled, w.Deaths = m.Tolled, m.Deaths
	w.Scars, w.Wrecks, w.Raids, w.Armed = m.Scars, m.Wrecks, m.Raids, m.Armed
	if m.Estate != nil {
		w.Estate = *m.Estate
	}
	if m.Realm != nil {
		w.Realm = *m.Realm
	}
	if m.Probe != nil {
		w.Probe = *m.Probe
	}
	return nil
}

// Save writes what the rival should remember to path, atomically, so a
// day cut short never leaves half a file.
func (w *World) Save(path string) error {
	b, err := w.Memory()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Memory is what should be remembered, as Save writes it.
func (w *World) Memory() ([]byte, error) {
	return json.Marshal(memory{V: memoryFormat, Sectors: w.Sectors, Ports: w.Ports,
		Busted: w.Busted, BustedOn: w.BustedOn, Dropped: w.Dropped, LastPair: w.LastPair, Prices: w.Prices,
		Ships: w.Ships, NoShipyards: w.NoShipyards, Danger: w.Danger,
		Scanned: w.Scanned, Links: w.Links, HoloAt: w.HoloAt, Bank: w.Bank,
		Others: w.Others, Guards: w.Guards, Grudges: w.Grudges,
		Ambition: w.Ambition, AmbitionAt: w.AmbitionDate,
		ParkedAt: w.ParkedAt, GuardSeen: w.GuardSeen, Victims: w.Victims, Killers: w.Killers,
		ParkedWith: w.ParkedWith, Lanes: w.Lanes, Plotted: w.Plotted, Photons: w.Photons, Backdoor: w.Backdoor, Confirmed: w.Confirmed, Walled: w.Walled, Standings: w.Standings,
		Estate: &w.Estate, Realm: &w.Realm, Probe: &w.Probe, Tolled: w.Tolled, Deaths: w.Deaths,
		Scars: w.Scars, Wrecks: w.Wrecks, Raids: w.Raids, Armed: w.Armed,
		Plan: w.Plan, PlanDate: w.PlanDate})
}

// Key names a pair in memory.
func (p Pair) Key() string { return fmt.Sprintf("%d-%d-%s", p.Buy, p.Sell, p.Product) }

// Drop rests a pair that stopped paying, from today.
func (w *World) Drop(p Pair) {
	if w.Dropped == nil {
		w.Dropped = map[string]string{}
	}
	w.Dropped[p.Key()] = w.Date.Format(time.DateOnly)
	if w.LastPair != nil && *w.LastPair == p {
		w.LastPair = nil
	}
}

// Resting reports whether a pair was dropped too recently to try again.
func (w *World) Resting(p Pair) bool {
	d, ok := w.Dropped[p.Key()]
	if !ok {
		return false
	}
	n, ok := w.daysSince(d)
	return ok && n < knobs.K.RetryAfter
}
