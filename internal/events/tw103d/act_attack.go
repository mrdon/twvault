package tw103d

import (
	"fmt"
	"strings"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/internal/events/twtext"
)

// attack sends fighters against a ship in the sector (A at the command
// prompt, which asks about each ship in turn), or against the fighters
// that stopped the ship, or the ship hailing it (A at the encounter
// prompt).
type attack struct {
	st       *state
	who      string
	fighters amount
	chosen   bool // said yes to the target
	sent     bool // fighters sent
}

func (a *attack) Start() []string { return []string{events.PromptCommand, events.PromptMenu} }

func (a *attack) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		standoff := atStandoff(a.st) || atPlanetGuard(a.st) || atHail(a.st)
		switch {
		case a.st.prompt.Kind == events.PromptMenu && !standoff:
			return fail(events.ReasonUnexpected, "not stopped by fighters")
		case standoff && a.who != "":
			return fail(events.ReasonUnexpected, "stopped by fighters or hailed: attack without who")
		case !standoff && a.who == "":
			return fail(events.ReasonUnexpected, "attack needs who: the trader whose ship to attack")
		}
		a.chosen = standoff
		return keys("a")
	}
	switch t.Prompt.Kind {
	case events.PromptYesNo:
		// "Attack Bob's Merchant Cruiser (2,500-500) (Y/N) [N]?", one
		// ship at a time: Ferrengi, aliens, Federal ships, then players.
		line := strings.TrimSpace(t.Prompt.Line)
		if c := confirmOf(evs, "attack_ship"); c != nil && !a.chosen {
			if sameShipOwner(c.Who, a.who) {
				a.chosen = true
				return keys("y")
			}
			return keys("n")
		}
		switch {
		case !a.chosen && strings.HasPrefix(line, "Attack "):
			// A Federal ship ("Attack Captain Zyrain (4,875-75,000)
			// (Y/N) [N]?", no ship type): never the target.
			return keys("n")
		case a.chosen && !a.sent && strings.HasPrefix(line, "Are you sure?"):
			// Asked after yes to an alien, good or evil: the player
			// chose it.
			return keys("y")
		case !a.chosen && strings.HasPrefix(line, "Destroy the Marker Beacon"):
			return keys("n")
		}
	case events.PromptNumber:
		c := confirmOf(evs, "attack_ship")
		if c == nil {
			c = confirmOf(evs, "attack_fighters")
		}
		if p := confirmOf(evs, "attack_planet"); p != nil && a.chosen && !a.sent {
			a.sent = true
			return keys(fmt.Sprint(planetFighters(a.fighters, a.st.guard), "\r"))
		}
		if c != nil && a.chosen && !a.sent {
			a.sent = true
			return keys(fmt.Sprint(fighters(a.fighters, c), "\r"))
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if a.chosen && !a.sent && strings.Contains(t.Text, "No space piracy will take place") {
			// A good, new trader or alien in FedSpace: the Intrepid
			// warns the attacker off and comes to the sector.
			return fail(events.ReasonRefused, "Captain Zyrain of the Intrepid forbids attacking them in Federation space")
		}
		if !a.sent {
			return fail(events.ReasonNoTarget, fmt.Sprintf("no ship of %s's here", a.who))
		}
		s := ok()
		s.Done.Sector = events.Ptr(a.st.sector)
		return s
	case events.PromptPlanet:
		// A planet's last fighters destroyed: the ship landed on it.
		if a.sent && a.st.guard != nil {
			s := ok()
			s.Done.Sector = events.Ptr(a.st.sector)
			if a.st.planet != nil {
				s.Done.Planet = events.Ptr(a.st.planet.Number)
			}
			return s
		}
	case events.PromptMenu:
		// Fighters left: the encounter goes on.
		if a.sent && (atStandoff(a.st) || atPlanetGuard(a.st)) {
			return ok()
		}
		if a.sent && autopilotAsks(t) {
			return keys("y") // the guards are gone, on a course: stop here
		}
		if a.sent && atHail(a.st) {
			// The guards are gone and a Ferrengi in the sector hails
			// (measured December 2026): stopped again, as a move is.
			return hailed(a.st)
		}
	}
	return unexpected(t)
}

// sameShipOwner reports whether the prompt's owner is who: the sector
// display may name them with a title the attack prompt leaves off
// (aliens: "Ensign Hutho Vuethosh" asked as "Hutho Vuethosh").
func sameShipOwner(prompt, who string) bool {
	p, w := strings.TrimSpace(prompt), strings.TrimSpace(who)
	if p == "" {
		return false
	}
	if strings.EqualFold(p, w) {
		return true
	}
	for _, r := range twtext.Ranks {
		if strings.EqualFold(r+" "+p, w) {
			return true
		}
	}
	return false
}

// fighters is how many to send at a confirm's number prompt: the most
// it allows for "max", never more.
func fighters(n amount, c *events.Confirm) int {
	if c.Max == nil {
		return max(int(n), 0)
	}
	if n == most || int(n) > *c.Max {
		return *c.Max
	}
	return int(n)
}

// planetInput is the most fighters the planet's attack prompt takes: it
// reads four digits ("10000" sent 1000; measured December 2026).
const planetInput = 9999

// planetFighters is how many to send against a planet's fighters, which
// the prompt doesn't bound: "max" is all the ship has, as the encounter
// showed, within what the prompt reads.
func planetFighters(n amount, g *events.Encounter) int {
	if n == most {
		if g == nil || g.Own == nil {
			return planetInput
		}
		return min(*g.Own, planetInput)
	}
	return min(int(n), planetInput)
}

// atPlanetGuard reports whether a planet's fighters stop the landing:
// the game waits at their "Option? (A,I,R,?)" prompt.
func atPlanetGuard(st *state) bool {
	return strings.HasPrefix(strings.TrimSpace(st.prompt.Line), "Option? (A,I,R,?)")
}

// confirmOf returns the turn's confirm for action, or nil.
func confirmOf(evs []events.Semantic, action string) *events.Confirm {
	for _, e := range evs {
		if c, ok := e.(*events.Confirm); ok && c.Action == action {
			return c
		}
	}
	return nil
}

// attackPort attacks the sector's port: P, A, Y, then fighters each
// round, until rounds are fought (then 0), the port is destroyed or the
// ship is.
type attackPort struct {
	st       *state
	fighters amount
	rounds   int
	docked   bool
	fought   int
}

func (a *attackPort) Start() []string { return []string{events.PromptCommand} }

func (a *attackPort) Step(t *events.Turn, evs []events.Semantic) events.Step {
	if t == nil {
		v := a.st.view
		if v == nil || v.Sector != a.st.sector || v.Port == nil {
			return fail(events.ReasonNoPort, "no port in this sector")
		}
		return keys("p")
	}
	line := strings.TrimSpace(t.Prompt.Line)
	switch t.Prompt.Kind {
	case events.PromptMenu:
		if strings.HasPrefix(line, "Enter your choice") && !a.docked {
			a.docked = true
			return keys("a")
		}
	case events.PromptYesNo:
		if c := confirmOf(evs, "attack_port"); c != nil && a.fought == 0 {
			return keys("y")
		}
	case events.PromptNumber:
		if c := confirmOf(evs, "attack_port"); c != nil {
			if a.fought >= a.rounds {
				return keys("0\r")
			}
			a.fought++
			return keys(fmt.Sprint(fighters(a.fighters, c), "\r"))
		}
	case events.PromptPause:
		return keys("\r")
	case events.PromptCommand:
		if a.fought == 0 {
			return fail(events.ReasonRefused, said(t))
		}
		s := ok()
		s.Done.Sector = events.Ptr(a.st.sector)
		return s
	}
	return unexpected(t)
}
