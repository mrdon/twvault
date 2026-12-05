package twtext

import (
	"regexp"
	"strings"

	"github.com/mrdon/twvault/internal/events"
)

// The game's configuration and status (1.03d: V at the command prompt),
// all on one screen:
//
//	        Trade Wars 2002 Game Configuration and Status
//
//	Initial Turns per day 60, fighters 30, credits 300, holds 20.
//	Inactive players will be deleted after 21 days.
//	Maximum players 150, sectors 1000, ports 400, planets 150.
//	The Maximum number of Planets per sector: 5, Traders on a Corp: 5,
//	        The StarDock is located in sector 123.
//	        Photon Missiles are disabled.
//	        This is a registered copy of TW2002.
//	        This game has been running for 0 days.
//
// The StarDock line is there only when the sysop has turned it on; the
// unregistered game says "This is an UNREGISTERED copy of the game."
// With photon missiles on, their line is "Photon Missile Wave duration
// is 10 seconds."
const gameMarker = "Game Configuration and Status"

var (
	gameInitialRe  = regexp.MustCompile(`Initial Turns per day ([\d,]+), fighters ([\d,]+), credits ([\d,]+), holds ([\d,]+)`)
	gameInactiveRe = regexp.MustCompile(`Inactive players will be deleted after ([\d,]+) days`)
	gameMaxRe      = regexp.MustCompile(`Maximum players ([\d,]+), sectors ([\d,]+), ports ([\d,]+), planets ([\d,]+)`)
	gamePerRe      = regexp.MustCompile(`Planets per sector: ([\d,]+), Traders on a Corp: ([\d,]+)`)
	gameDockRe     = regexp.MustCompile(`The StarDock is located in sector ([\d,]+)`)
	gameRegRe      = regexp.MustCompile(`This is an? (registered|UNREGISTERED) copy`)
	gameDaysRe     = regexp.MustCompile(`This game has been running for ([\d,]+) days?`)
	gamePhotonRe   = regexp.MustCompile(`Photon Missile Wave duration is ([\d,]+) seconds?|Photon Missiles are (disabled)`)
)

// ParseGame returns the game's configuration and status in text, or nil
// when the text has none.
func ParseGame(text string) *events.Game {
	if !strings.Contains(text, gameMarker) {
		return nil
	}
	g := &events.Game{}
	g.Source = events.SourceText
	for _, l := range lines(text) {
		if m := gameInitialRe.FindStringSubmatch(l); m != nil {
			g.TurnsPerDay, g.InitialFighters = atoiPtr(m[1]), atoiPtr(m[2])
			g.InitialCredits, g.InitialHolds = atoiPtr(m[3]), atoiPtr(m[4])
		}
		if m := gameInactiveRe.FindStringSubmatch(l); m != nil {
			g.InactiveDays = atoiPtr(m[1])
		}
		if m := gameMaxRe.FindStringSubmatch(l); m != nil {
			g.MaxPlayers, g.Sectors = atoiPtr(m[1]), atoiPtr(m[2])
			g.Ports, g.Planets = atoiPtr(m[3]), atoiPtr(m[4])
		}
		if m := gamePerRe.FindStringSubmatch(l); m != nil {
			g.MaxPlanetsSector, g.MaxCorpMembers = atoiPtr(m[1]), atoiPtr(m[2])
		}
		if m := gameDockRe.FindStringSubmatch(l); m != nil {
			g.Stardock = atoiPtr(m[1])
		}
		if m := gameRegRe.FindStringSubmatch(l); m != nil {
			g.Registered = events.Ptr(m[1] == "registered")
		}
		if m := gameDaysRe.FindStringSubmatch(l); m != nil {
			g.DaysRunning = atoiPtr(m[1])
		}
		if m := gamePhotonRe.FindStringSubmatch(l); m != nil {
			g.PhotonWave = events.Ptr(0)
			if m[2] == "" {
				g.PhotonWave = atoiPtr(m[1])
			}
		}
	}
	return g
}
