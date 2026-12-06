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

// cannonHit is the damage the rival expects pr's cannon to do it,
// entering and landing: from its display (fuel ore and levels), at
// least the most one shot took from it, and CannonGuess for a level 3
// planet whose cannon it hasn't seen.
func cannonHit(pr *world.Prize) int {
	hit := 0
	if pr.Cannon && pr.Fuel > 0 {
		enter := pr.Fuel * pr.SectLvl / 300
		left := pr.Fuel - pr.Fuel*pr.SectLvl/100
		hit = enter + left*pr.Atmos/100
	}
	hit = max(hit, pr.Blast)
	if pr.Deadly || hit == 0 && (pr.Cannon || pr.Citadel >= cannonLevel) {
		hit = max(hit, knobs.K.CannonGuess)
	}
	return hit
}

// reactHit is the damage pr's military reaction is expected to do as
// the rival lands: its share of the planet's fighters, ReactLoss tenths
// each.
func reactHit(pr *world.Prize) int {
	return pr.Fighters * pr.Military / 100 * knobs.K.ReactLoss / 10
}

// strikeHit is what hits the rival before it may fight: the cannon and
// the reaction, unless a photon silences them.
func strikeHit(w *world.World, pr *world.Prize) int {
	if photonReady(w) {
		return 0
	}
	return cannonHit(pr) + reactHit(pr)
}

// survives says whether the rival's fighters and shields outlast the
// strike, PlanetMargin over: a ship hit for more is destroyed.
func survives(w *world.World, pr *world.Prize) bool {
	h := strikeHit(w, pr)
	return h == 0 || (w.Fighters()+w.Shields())*10 > h*knobs.K.PlanetMargin
}
