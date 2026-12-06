package goals

import (
	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Photon missiles and cloaks, from the Hardware Emporium (1.03d
// registered; probed in the rival lab):
//
//   - A photon missile (40,000; Missile Frigates carry 10, Imperial
//     StarShips 5) fired into the sector next door puts its guards
//     and mines out of action for the game's photon wave, so a hunter
//     walks past any number of guards. The ship's own fighters and
//     shields still fight. Photons are off unless the sysop sets a
//     wave (1.03d's default is off).
//   - A cloak (25,000, one night each) engaged on quitting hides the
//     ship completely in 1.03d: no trader in the sector display, the
//     holo scan or the density reading (10,000 with 2,000 guards
//     cloaked, 10,040 uncloaked), and a photon does not uncover it:
//     a hunter who fired one and went in found nothing to attack.
//     So it is the answer to photons and hunters, at a price a night,
//     and worth it with enough credits aboard (cloak.go). A ship
//     carries five.
//
// Their prices are in prices.go.

// photonWar is war, with a hunter's weight on photon missiles when the
// game has them and guards have kept it from ships (PhotonWalled
// times): a photon ship (the Missile Frigate) has no long range
// scanner, so until guards are the problem a scanner ship hunts better.
func photonWar(w *world.World, s events.ShipSpec) int {
	v := war(s)
	if w.PhotonsOn() && s.PhotonMissiles && w.Walled >= knobs.K.PhotonWalled {
		v = v * knobs.K.PhotonWar / 10
	}
	return v
}

// CarriesPhotons says whether the rival's ship can fire photons in this
// game.
func CarriesPhotons(w *world.World) bool {
	c, ok := CurrentShip(w)
	return ok && c.PhotonMissiles && w.PhotonsOn() && !w.InPod()
}

// stealthGear adds a hunter's photons and a rich rival's cloaks
// (cloak.go) to what it buys at the Emporium, from the credits left.
func stealthGear(w *world.World, p agent.Persona, out map[string]int, left int64) {
	if n := knobs.K.PhotonsKept - w.Photons; p.Hunts() && CarriesPhotons(w) && n > 0 {
		price := Price(w, "photon_missiles")
		if afford := int(left / price); afford > 0 {
			out["photon_missiles"] = min(n, afford)
			left -= int64(out["photon_missiles"]) * price
		}
	}
	if n := cloaksToBuy(w, p, left); n > 0 {
		out["cloaks"] = n
		left -= int64(n) * Price(w, "cloaks")
	}
	if wantsPlanetScanner(w, p) && left >= Price(w, "planet_scanner") {
		out["planet_scanner"] = 1
	}
}

// wantsPlanetScanner says whether the rival should carry a planet
// scanner (30,000): it raids planets or digs leaders out of them, and
// its ship takes one. It shows a planet's citadel, fighters and the
// cannon's landing level from inside the sector, before landing
// (plunder.go): "Many a Trader have saved their hide by scanning a
// planet before trying to land on it", as the Emporium says.
func wantsPlanetScanner(w *world.World, p agent.Persona) bool {
	g, lim := w.Status.Gear, w.Status.ShipLimits
	return (RaidsPlanets(p) || HuntsLeaders(p)) && g != nil && lim != nil && lim.PlanetScanner && !g.PlanetScanner
}
