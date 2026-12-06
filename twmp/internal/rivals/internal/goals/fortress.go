package goals

import (
	"context"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// Fortresses: a level 3 citadel's quasar cannon and a level 5 one's
// shields, measured in scenarios (docs/events.md, "Defences": a lander
// against a planet set up in the game's files, many times). The cannon
// fires before the planet's fighters are met: on a ship landing it does
// the planet's fuel ore × the atmospheric level / 100 damage (spending
// half that in fuel ore), and on one entering the sector fuel ore × the
// sector level / 300 (spending three times that). Shields then fighters
// take it, and more than both destroys the ship: a full 10,000 fuel ore
// at 100% destroys any ship landing with fewer fighters and shields,
// and costs a stronger one 10,000 fighters (about 2M credits) before
// the planet's own fighters, at about 3 each. A photon missile fired
// into the sector first silences the cannon and the military reaction
// for its wave.
//
// So a rival whose planet holds what is worth taking (its treasuries;
// a builder's bases) builds it to level 3, keeps the fuel ore its
// colonists make (never sold), and sets the cannon: the atmospheric level high,
// to punish landers; the sector level low, and only from fuel ore to
// spare, as it fires at every ship entering, a third as hard for three
// times the fuel ore; the military reaction 0, as fighters left to
// defend cost a lander 3 each where those sent cost it 2 and are gone
// (2,000 sent: 4,274 damage; 2,000 defending: about 6,000 fighters),
// and the cannon already punishes the weak. Level 5's shields cost a
// lander 16-19 fighters each, ten ship shields apiece: less per credit
// than fighters left on the planet, so only the richest builder goes
// on to them (knobs.K.ShieldAt).

// cannonLevel is the citadel level with the quasar cannon; shieldLevel
// the one with planetary shields.
const (
	cannonLevel = 3
	shieldLevel = 5
)

// fortressMinded says whether a non-builder takes its planet on to the
// cannon: its treasuries reach knobs.K.FortressAt, or a third of it
// when it knows of a hunter or raider (hunted). Level 3 takes 2,000,000
// colonists (900,000 more than level 2: a dozen trips in a large ship)
// and 500/250/500 products, a day or two of the estate's turns, so a
// few hundred thousand credits would not repay it. Builders build to it
// anyway (topLevel).
func fortressMinded(w *world.World, p agent.Persona) bool {
	at := int64(knobs.K.FortressAt)
	if at <= 0 || Builder(p) || !hasEstate(w) {
		return false
	}
	t := w.Treasuries()
	return t >= at || hunted(w, p) && t >= at/3
}

// shieldMinded says whether a builder goes on to level 5's shields.
func shieldMinded(w *world.World, p agent.Persona) bool {
	return knobs.K.ShieldAt > 0 && Builder(p) && w.Treasuries() >= int64(knobs.K.ShieldAt)
}

// fortified says whether one of the rival's planets has its cannon, or
// is building it.
func fortified(w *world.World, pl *world.Planet) bool {
	n := w.Now(pl)
	return n.Citadel >= cannonLevel || n.Citadel == cannonLevel-1 && n.BuildDays > 0
}

// cannonKeep is the fuel ore a planet keeps for its cannon: not sold
// (sell.go), nor drawn below half for the ship's fuel (transwarp.go).
// Not hauled: in seasons hauling it up to CannonFuel cost a merchant
// about 500 turns of trading a season; the planet's colonists make it
// (fortressShare).
func cannonKeep(w *world.World, pl *world.Planet) int {
	if fortified(w, pl) {
		return knobs.K.CannonFuel
	}
	return 0
}

// sectorLevel is the cannon's sector level for planet n: knobs'
// while the fuel ore is at CannonFuel, else 0, so passers-by don't
// burn what the landing shot needs.
func sectorLevel(n world.Planet) int {
	if n.Amount[0] >= knobs.K.CannonFuel {
		return knobs.K.CannonSector
	}
	return 0
}

// arm sets the defences of the planet the rival is landed on, pl, as
// above: no turns, so on every landing that finds them otherwise; and
// at level 5 leaves the ship's shields above ShieldFloor in the shield
// system.
func arm(ctx context.Context, r *agent.Rival, pl *world.Planet) error {
	w := r.W
	n := w.Now(pl)
	args := map[string]any{}
	if n.Citadel >= 2 && pl.Military != knobs.K.Military {
		args["military"] = knobs.K.Military
	}
	if n.Citadel >= cannonLevel && (!pl.Armed || pl.Atmos != knobs.K.CannonAtmos || pl.SectLvl != sectorLevel(n)) {
		args["atmos"], args["sector"] = knobs.K.CannonAtmos, sectorLevel(n)
	}
	if len(args) > 0 {
		d, err := r.Do(ctx, "planet_defense", args)
		if d != nil {
			r.Logf("fortress: %s defences %v: ok %v %s (fuel ore %d)", pl.Name, args, d.OK, d.Error, n.Amount[0])
		}
		if err = ignoreFailed(err); err != nil {
			return err
		}
	}
	if n.Citadel >= shieldLevel && knobs.K.ShieldAt > 0 {
		if k := (w.Shields() - knobs.K.ShieldFloor) / 10; k >= knobs.K.MinBuy {
			d, err := r.Do(ctx, "planet_shields", map[string]any{"leave": k})
			if d != nil {
				r.Logf("fortress: %d planetary shields left on %s: ok %v %s", k, pl.Name, d.OK, d.Error)
			}
			return ignoreFailed(err)
		}
	}
	return nil
}

// The raider's side: what a planet's cannon and reaction cost it.

// photonReady says whether the rival can silence a cannon first: it
// carries a photon missile (they are off unless the sysop allows them).
func photonReady(w *world.World) bool { return CarriesPhotons(w) && w.Photons > 0 }

// l3Days is the fewest days a citadel shown at level 0, 1 or 2 takes
// to finish level 3: levels 1 and 2 take 4 days, level 3 five
// (docs/events.md).
var l3Days = [cannonLevel + 1]int{13, 9, 5, 0}

// mayCannon says whether pr may have a quasar cannon by now: unless its
// citadel was last shown (landed on, or a planet scanner's list) below
// level 3, too lately for level 3 to be finished since. A planet never
// looked at may have one: in seasons, raiders that took an unseen
// planet for "citadel 0" lost 8,116 fighters and two ships to cannons.
func mayCannon(w *world.World, pr *world.Prize) bool {
	if pr.Cannon || pr.Citadel >= cannonLevel || pr.Looked == "" {
		return true
	}
	need := l3Days[pr.Citadel]
	if pr.BuildDays > 0 {
		need = pr.BuildDays + l3Days[pr.Citadel+1]
	}
	return w.Age(pr.Looked) >= need
}

// cannonFuel is the fuel ore pr's cannon fires from: as its display
// showed it, else CannonGuess.
func cannonFuel(pr *world.Prize) int {
	if pr.Fuel > 0 {
		return pr.Fuel
	}
	return knobs.K.CannonGuess
}

// enterHit is the damage the rival expects pr's cannon to do it as it
// enters the sector: fuel ore × the sector level / 300, the sector
// level as displayed, else the one rivals set (CannonSector).
func enterHit(w *world.World, pr *world.Prize) int {
	if !mayCannon(w, pr) {
		return 0
	}
	lvl := knobs.K.CannonSector
	if pr.Fuel > 0 {
		lvl = pr.SectLvl
	}
	return cannonFuel(pr) * lvl / 300
}

// landHit is the damage it expects as it lands: the fuel ore left
// after the sector's shot × the atmospheric level / 100, the level as
// displayed or scanned, else 100. At least the most one shot took from
// it, and CannonGuess once one destroyed its ship.
func landHit(w *world.World, pr *world.Prize) int {
	if !mayCannon(w, pr) {
		return 0
	}
	fuel, atmos := cannonFuel(pr), 100
	if pr.Fuel > 0 {
		fuel -= fuel * pr.SectLvl / 100
	}
	if pr.Looked != "" && (pr.Cannon || pr.Citadel >= cannonLevel) {
		atmos = pr.Atmos
	}
	hit := max(fuel*atmos/100, pr.Blast)
	if pr.Deadly {
		hit = max(hit, knobs.K.CannonGuess)
	}
	return hit
}

// cannonHit is the damage the rival expects pr's cannon to do it,
// entering and landing.
func cannonHit(w *world.World, pr *world.Prize) int {
	return enterHit(w, pr) + landHit(w, pr)
}

// reactHit is the damage pr's military reaction is expected to do as
// the rival lands: its share of the planet's fighters, ReactLoss tenths
// each.
func reactHit(pr *world.Prize) int {
	return pr.Fighters * pr.Military / 100 * knobs.K.ReactLoss / 10
}

// strikeHit is what hits the rival before it may fight: the cannon and
// the reaction, unless a photon silences them. in: it is in the
// sector already, past the sector's shot.
func strikeHit(w *world.World, pr *world.Prize, in bool) int {
	if photonReady(w) {
		return 0
	}
	hit := landHit(w, pr) + reactHit(pr)
	if !in {
		hit += enterHit(w, pr)
	}
	return hit
}

// outlasts says whether the rival's fighters and shields outlast hit,
// PlanetMargin over: a ship hit for more is destroyed.
func outlasts(w *world.World, hit int) bool {
	return hit == 0 || (w.Fighters()+w.Shields())*10 > hit*knobs.K.PlanetMargin
}

// survives says whether the rival outlasts pr's strike from outside
// its sector.
func survives(w *world.World, pr *world.Prize) bool {
	return outlasts(w, strikeHit(w, pr, false))
}
