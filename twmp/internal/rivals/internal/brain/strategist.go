package brain

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/goals"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// The Strategist (bot-architecture.md, "Strategist"): once a day, at
// login, it reconsiders the rival's ambition, scores each focus as a
// flavor (or dial) times considerations read from the World, tilts the
// scores toward the ambition, and picks the day's focus with a seeded
// weighted roll among the best few. The focus picks the day's planner.

// Planners maps a focus to its day's planner. A focus without one is
// scored and logged, but can't be chosen: its goals don't exist yet.
// Every planner runs the same errands (merchant.go), so a rival banks,
// shops and parks for safety whatever the day is about.
var Planners = map[agent.Focus]func(*today) Planner{
	agent.Trade: merchant,
	// The same errands as trading; the trade goal explores further and
	// settles for less before it does (goals/persona.go).
	agent.Explore: merchant,
	// Hunting first, then trading (raider.go).
	agent.Raid: raider,
	// A trading day that ends parked with the ship's fighters on guard
	// even with no threat in sight (goals/park.go). A threatened
	// cautious rival parks on any day; this is for the days its
	// Defend chose caution for an old grudge or the credits aboard.
	agent.Defend: merchant,
	// Colonists and citadel products first, then trading (builder.go).
	agent.Build: merchant,
	// The evil path's stage for the day, then trading (thief.go).
	agent.Steal: thief,
}

// Strategist is the day's planner: at its first call, after login so
// the World holds today's status, it settles the ambition and the
// focus, then hands every call to that focus's planner.
//
// A later slice of the same game day keeps the focus chosen in the
// first and carries on its day (today.go); Day keeps it at the slice's
// end.
func Strategist() Planner {
	var day Planner
	return func(r *agent.Rival) agent.Goal {
		if day == nil {
			t := resume(r)
			if t.Focus == "" || Planners[t.Focus] == nil {
				Reconsider(r)
				t = &today{Focus: ChooseFocus(r)}
			} else {
				r.Logf("focus %s: today's, carried on", t.Focus)
			}
			r.Focus, r.Today = t.Focus, t
			day = Planners[r.Focus](t)
		}
		return day(r)
	}
}

// ChooseFocus scores the foci, logs why, and picks one. Trade when
// nothing can be chosen, as a rival always can trade.
func ChooseFocus(r *agent.Rival) agent.Focus {
	opts := FocusScores(r.P, r.W)
	o := agent.Pick(opts, planRand(r))
	if o.Name == "" {
		o = agent.Option{Name: string(agent.Trade), Why: "nothing else can be chosen"}
	}
	r.Logf("focus %s: %s; all: %s", o.Name, o.Why, agent.Brief(opts))
	return agent.Focus(o.Name)
}

// term is one consideration: a named fact about the World, scored.
type term struct {
	name string
	v    int
}

// FocusScores scores every focus for a persona and its World: the
// focus's flavor (or dial) times the sum of its considerations, plus
// the ambition's tilt. Considerations are small, readable numbers
// (0-40), so a log line explains a choice.
func FocusScores(p agent.Persona, w *world.World) []agent.Option {
	f := facts(p, w)
	on := func(ok bool, v int) int {
		if ok {
			return v
		}
		return 0
	}
	// Only a rival that Hunts, and carries the fighters to, raids:
	// below RaidFrom, Raid only colours how it answers an attack, and
	// an unarmed hunter's raid day would be a trading day anyway.
	raider := 0
	if p.Hunts() && goals.Armed(w) {
		raider = p.Raid
	}
	// A contender for the experience win in the rankings: a hunter,
	// or a raider whose trait is to stop the leader, goes after it
	// (goals/leader.go).
	leader := goals.Armed(w) && goals.LeaderDue(w, p)
	if leader && raider == 0 {
		raider = agent.RaidFrom
	}
	// Only an Evil persona takes the evil path; the rest never score
	// it.
	villain := 0
	if p.Evil() {
		villain = p.Villainy
	}
	type focus struct {
		flavor string
		by     int
		terms  []term
	}
	table := map[agent.Focus]focus{
		agent.Trade: {"Trade", p.Trade, []term{{"living", 20},
			{"upgrade", on(f.upgrade > 0, 15)}, {"pairs", on(f.pairs >= knobs.K.PairsWanted, 10)}}},
		agent.Explore: {"Explore", p.Explore, []term{{"base", 5},
			{"no pairs", on(f.pairs < knobs.K.PairsWanted, 20)}, {"unmapped", f.unmapped}}},
		agent.Raid: {"Raid", raider, []term{{"prey", min(30, 10*f.prey)},
			{"armed", on(goals.Armed(w), 10)}, {"leader", on(leader, 30)}}},
		agent.Revenge: {"Boldness", p.Boldness, []term{{"grudge", min(40, 10*f.grudge)}}},
		agent.Defend: {"Defend", p.Defend, []term{{"threat", f.threat},
			{"wronged", on(f.grudge > 0, 15)}, {"credits aboard", on(w.Credits() >= 100000, 5)}}},
		agent.Build: {"Build", p.Build, []term{{"base", 5},
			{"funds", on(len(w.Estate.Planets) == 0 && w.Wealth() >= int64(knobs.K.GenesisAt), 15)},
			// A planet short of colonists, whatever the holds carry at
			// login: seasons scored it 0 on most days with a load
			// aboard, and a baron traded 29 days of 30.
			// Not while Terra runs dry most days: the colonists aren't there
			// to be had (goals.TerraScarce).
			{"colonists", on(goals.ShortColonists(w, p) != nil && !goals.TerraScarce(w), 20)},
			{"bases", on(goals.Racing(w, p), 25)},
			{"products", on(goals.WantHaul(w, p), 10)},
			{"waiting", on(knobs.K.RestTurns > 0 && goals.Waiting(w, p), 15)}}},
		agent.Steal: {"Villainy", villain, []term{{"base", 10}, {"evil", on(goals.Evil(w), 15)},
			{"next stage", on(goals.WantPlanetBust(w, p) || goals.WantJettison(w, p), 15)}}},
	}
	ambition := agent.Ambition(w.Ambition)
	var out []agent.Option
	for _, name := range agent.Foci {
		fc := table[name]
		sum := 0
		var parts []string
		for _, t := range fc.terms {
			if t.v != 0 {
				sum += t.v
				parts = append(parts, fmt.Sprintf("%s %d", t.name, t.v))
			}
		}
		o := agent.Option{Name: string(name), Score: fc.by * sum, Off: Planners[name] == nil}
		o.Why = fmt.Sprintf("%s %d × %d (%s) = %d", fc.flavor, fc.by, sum, strings.Join(parts, ", "), o.Score)
		if name == agent.Defend && p.Trait == agent.Turtle && o.Score > 0 {
			o.Score = o.Score * 3 / 2
			o.Why += fmt.Sprintf(", turtle +50%% = %d", o.Score)
		}
		if name == agent.Raid && leader && (p.Trait == agent.Spoiler || p.Trait == agent.Opportunist) && o.Score > 0 {
			o.Score = o.Score * 3 / 2
			o.Why += fmt.Sprintf(", %s +50%% = %d", p.Trait, o.Score)
		}
		if ambition.Leans(name) && o.Score > 0 {
			o.Score = o.Score * (100 + knobs.K.AmbitionTilt) / 100
			o.Why += fmt.Sprintf(", ambition %s +%d%% = %d", ambition, knobs.K.AmbitionTilt, o.Score)
		}
		out = append(out, o)
	}
	return out
}

// worldFacts are the World's facts the considerations read.
type worldFacts struct {
	upgrade  int64 // the next ship's cost, while out of reach
	pairs    int   // good pairs known
	unmapped int   // 0-15: how little of the map the rival has seen
	prey     int   // traders seen lately with fewer fighters than the rival
	grudge   int   // weight of grudges still held
	threat   int   // 0-20: armed traders seen lately, against its own fighters
}

// easyPrey is the fighters a Merchant Freighter carries at most: what
// most traders fly while they grow.
const easyPrey = 300

func facts(p agent.Persona, w *world.World) worldFacts {
	f := worldFacts{upgrade: goals.UpgradeCost(w, p), pairs: goals.GoodPairs(w)}
	if top := w.MaxSector(); top > 0 {
		f.unmapped = 15 * (top - min(top, len(w.Sectors))) / top
	} else {
		f.unmapped = 15
	}
	// Prey is a trader seen lately that the rival out-guns, or that
	// carries no more fighters than a Merchant Freighter holds: a
	// raider can arm up for that one (bot-playbook.md).
	mine := w.Fighters()
	for _, name := range w.OthersByName() {
		if s := w.Others[name]; w.Age(s.Date) <= knobs.K.ThreatDays && (s.Fighters < mine || s.Fighters <= easyPrey) {
			f.prey++
		}
	}
	// A forgiving rival lets a grudge go sooner: Forgiveness 5 keeps
	// the knob's days, 0 half again as long, 10 half as long.
	days := agent.Scale(knobs.K.GrudgeDays, 10-p.Forgiveness)
	for _, name := range sortedGrudges(w) {
		if g := w.Grudges[name]; w.Age(g.Date) <= days {
			f.grudge += g.Weight
		}
	}
	switch t := w.Threat(); {
	case t > max(mine, 1):
		f.threat = 20
	case t > 0:
		f.threat = 10
	}
	return f
}

func sortedGrudges(w *world.World) []string {
	var out []string
	for name := range w.Grudges {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}
