package brain

import (
	"time"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"
)

// Spoiling (bots.md, "Ambition fit and spoilers"): every win is equally
// valid, and a rival that can no longer win its own should make the
// leader's harder, as a veteran out of the race does. From
// knobs.K.SpoilFrom percent of the game, a rival whose best share of a
// win it can work is under knobs.K.SpoilShare percent of the experience
// leader's share turns spoiler for the day: it lists the rankings, and
// the goals that hunt the leader (goals/leader.go: its ship, the bust
// ring it busts planets in, digging it out of its citadel and raiding
// its treasury) take it up, picked by the Strategist's leader term as
// for any spoiler. Nothing new hunts; only who hunts changes.
//
// The experience leader is the only one the rival is shown: the
// rankings list every trader's experience, while others' realms and
// citadels are seen a sector or a landing at a time (fog of war).
//
// Persona identity holds: only a rival that is neither a trader at
// heart, a builder nor already a hunter spoils (a warlord, a thief), so
// a merchant never turns pirate and a baron keeps building.

// canSpoil says whether a persona may turn spoiler at all.
func canSpoil(p agent.Persona) bool {
	return knobs.K.SpoilShare > 0 && !p.Hunts() && !goals.Builder(p) && (p.Evil() || p.Trade < traderFrom) &&
		!goals.HuntsLeaders(p)
}

// spoilDay is the game's day (1 first) from which a rival may spoil,
// and day today's, 0 when the game's wins aren't known.
func spoilDay(r *agent.Rival) (from, day int) {
	t := targets(r.W.Wins)
	if !t.known() || t.Experience <= 0 {
		return 0, 0
	}
	days := t.Days
	if days <= 0 {
		days = 30
	}
	return (days*knobs.K.SpoilFrom + 99) / 100, r.W.Age(t.Began.Format(time.DateOnly)) + 1
}

// maySpoil says whether the rival should list the rankings at login:
// it may spoil, from the day before it may, so a trend (a surge, planet
// busts) shows on the first day it may.
func maySpoil(r *agent.Rival) bool {
	from, day := spoilDay(r)
	return canSpoil(r.P) && from > 0 && day >= from-1
}

// spoil turns the rival spoiler for the day when its own wins are
// hopeless against the experience leader's progress.
func spoil(r *agent.Rival) {
	from, day := spoilDay(r)
	if !canSpoil(r.P) || from == 0 || day < from {
		return
	}
	w, t := r.W, targets(r.W.Wins)
	// Only a contender (world.Contender: close to the target, surging
	// or busting planets) is worth spoiling for, and the only one the
	// leader goals hunt.
	leader, exp := w.Leader()
	if leader == "" || !w.Contender(leader) {
		return
	}
	lead := float64(exp) / float64(t.Experience)
	own, best := 0.0, ""
	for _, a := range agent.Ambitions {
		if a == agent.NoAmbition || !t.on(a) || !fits(r.P, a) {
			continue
		}
		if s := t.share(w, a); s > own || best == "" {
			own, best = s, string(a)
		}
	}
	if own*100 >= lead*float64(knobs.K.SpoilShare) {
		return
	}
	r.P.Trait = agent.Spoiler
	r.P.Raid = max(r.P.Raid, knobs.K.PlanetRaidFrom)
	r.Logf("spoiler: %s leads experience at %.0f%% of target, own best %s %.0f%%: turning on the leader",
		leader, lead*100, best, own*100)
}
