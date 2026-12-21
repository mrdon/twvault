package goals

import (
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// Alignment bought at the StarDock, the quick way either side
// (measured on the emulator, registered 1.03d, December 2026; the
// engine's underground_password, underground_bounty and police_bounty):
//
//   - The Underground (U at the StarDock, off its menu) places a hit
//     contract on any trader by name: alignment down a point for each
//     250 credits, whoever the target. Its door wants the password,
//     which the Tavern's grimy trader sells (about 2,000 credits for
//     his talk and the password); a wrong one is threatened, then
//     beaten, then killed. Traders of alignment 200 or more are turned
//     away at the door. The doorman asks for a new password: the action
//     says no, which keeps it for everyone.
//   - The police post a reward on a trader on the Ten Most Wanted List
//     (evil traders the Federation wants): alignment up a point for
//     each 1,000 credits. From 500 the police grant the commission
//     (commission.go), which sets alignment to 1,000.
//
// So a thief ready to steal buys its way below -100 for 250 credits a
// point rather than busting planets at 1,000 (40,000 for 40), and a
// builder short of the commission's 500 posts rewards on evil traders
// instead of waiting on the login tax's point per 1,500 credits.
const (
	contractRate = 250
	rewardRate   = 1000
	// barredFrom is the alignment the Underground's door turns away.
	barredFrom = 200
	// contractMin is the fewest points a trip is worth.
	contractMin = 10
	// contractMargin is how far past its line a rival goes: the day's
	// point of drift and the tax push it back up.
	contractMargin = 20
)

// Underground says whether the Underground is the rival's way down:
// the knob allows it and the door lets it in.
func Underground(w *world.World) bool {
	return knobs.K.Bounties > 0 && w.Status.Alignment != nil && w.Alignment() < barredFrom
}

// contractLine is the alignment a rival buys its way down to: below
// the thieves' -100 for an Evil persona, below an outlaw's line for a
// hunter staying evil (outlaw.go); 0 when it wants none.
func contractLine(w *world.World, p agent.Persona) (int, bool) {
	switch {
	case p.Evil() && w.Experience() >= StealExp(p) && w.Holds() >= knobs.K.StealHolds:
		// Evil when ready to steal, as the jettison (evil.go): the
		// veterans' advice, since FedSpace no longer covers it.
		return world.EvilAlignment - contractMargin, true
	case Outlaw(p):
		return outlawLine - contractMargin, true
	}
	return 0, false
}

// WantContract is the credits to offer in the Underground today, 0 for
// none: the rival wants its alignment lower than it is, the door lets
// it in, and the money above its reserve buys at least contractMin
// points (all it needs, or what it can spare).
func WantContract(w *world.World, p agent.Persona) int {
	line, ok := contractLine(w, p)
	if !ok || !Underground(w) || w.Alignment() <= line || w.StarDock() == 0 || w.InPod() {
		return 0
	}
	spare := w.Wealth() - int64(agent.Scale(knobs.K.BustReserve, p.Hoard))
	offer := min(int64(w.Alignment()-line+contractMargin/2)*contractRate, spare)
	if offer < contractMin*contractRate {
		return 0
	}
	return int(offer)
}

// WantReward is the credits to post with the police today, 0 for none:
// a rival after the commission (WantCommission's) short of its
// alignment, with the money for the points it needs on top of what the
// commission is for.
func WantReward(w *world.World, p agent.Persona) int {
	a := w.Status.Alignment
	if knobs.K.Bounties == 0 || !Builder(p) || w.Estate.Commissioned || a == nil || *a >= commissionAt ||
		w.StarDock() == 0 || w.InPod() {
		return 0
	}
	cost := int64(commissionAt-*a+contractMargin/2) * rewardRate
	keep := int64(knobs.K.StarShipSpare)
	if !starShipStage(p) {
		keep += starShipPrice(w)
	}
	if w.Wealth() < cost+keep {
		return 0
	}
	return int(cost)
}

// targets is who a bounty may name, from today's rankings: other
// traders, best first by want (want reports whether one would do, and
// better sorts first). The rankings are fetched when there are none:
// they cost no turns.
func targets(ctx context.Context, r *agent.Rival, want func(a int) bool, better func(a, b int) int) []string {
	w := r.W
	if len(w.Ranks) == 0 {
		if _, err := r.Do(ctx, "rankings", nil); err != nil {
			r.Logf("rankings: %v", err)
		}
	}
	type cand struct {
		name string
		a    int
	}
	var cs []cand
	for name, t := range w.Ranks {
		if name == "" || name == w.Status.Trader || name == r.Name || t.Alignment == nil || !want(*t.Alignment) {
			continue
		}
		cs = append(cs, cand{name, *t.Alignment})
	}
	slices.SortFunc(cs, func(x, y cand) int { return cmp.Or(better(x.a, y.a), cmp.Compare(x.name, y.name)) })
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.name
	}
	return out
}

// bountyTries is the traders a trip names at most before it gives up.
const bountyTries = 3

// Contract takes a rival's alignment down in the Underground: the
// password from the grimy trader the first time (remembered:
// Estate.Underground), then a hit on a good trader, the best first ("a
// bounty on good ships"), or on anyone else when nobody is good.
type Contract struct {
	asked bool // the password bought this trip
	tried int
}

func (*Contract) Name() string { return "contract" }

func (g *Contract) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if here, st, err := goShop(ctx, r, "contract", w.StarDock()); !here {
		return st, err
	}
	if w.Estate.Underground == "" {
		if g.asked {
			return agent.Done, nil
		}
		g.asked = true
		d, err := r.Do(ctx, "underground_password", nil)
		if d != nil && d.OK && d.Password != "" {
			w.Estate.Underground = d.Password
			r.Logf("contract: the grimy trader says the Underground's password is %q", d.Password)
			return agent.Running, refresh(ctx, r, nil)
		}
		return agent.Done, declined(r, "contract", err)
	}
	offer := WantContract(w, r.P)
	if offer == 0 {
		return agent.Done, nil
	}
	if err := withdraw(ctx, r, int64(offer)); err != nil {
		return agent.Done, declined(r, "contract", err)
	}
	if offer = min(offer, int(w.Credits())); offer < contractMin*contractRate {
		r.Logf("contract: %d credits aboard, too few", w.Credits())
		return agent.Done, nil
	}
	anyone := func(int) bool { return true }
	best := func(a, b int) int { return cmp.Compare(b, a) } // the best aligned first
	for _, who := range targets(ctx, r, anyone, best) {
		if g.tried >= bountyTries {
			break
		}
		g.tried++
		before := w.Alignment()
		d, err := r.Do(ctx, "underground_bounty", map[string]any{"who": who, "credits": offer, "password": w.Estate.Underground})
		if d != nil && d.OK {
			r.Logf("contract: a hit on %s for %d: alignment %d by %v", who, offer, before, deref(d.Alignment))
			return agent.Done, refresh(ctx, r, nil)
		}
		var f *agent.Failed
		if !errors.As(err, &f) {
			return agent.Done, err
		}
		switch f.Done.Reason {
		case events.ReasonNoTarget:
			continue // another name
		case events.ReasonRefused:
			// The door: below barredFrom it can only be the password,
			// changed since. Never try it again: the doorman's later
			// answers are a beating, then death.
			r.Logf("contract: %v; forgetting the password", err)
			w.Estate.Underground = ""
		default:
			r.Logf("contract: %v", err)
		}
		return agent.Done, refresh(ctx, r, declined(r, "contract", err))
	}
	r.Logf("contract: nobody in the rankings to put a hit on")
	return agent.Done, nil
}

// Reward takes a builder's alignment up to the commission's 500 by
// posting rewards at the police on the most wanted evil trader it
// knows; the commission comes next (estate errands, commission.go).
type Reward struct{ tried int }

func (*Reward) Name() string { return "reward" }

func (g *Reward) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	cost := WantReward(w, r.P)
	if cost == 0 {
		return agent.Done, nil
	}
	evil := func(a int) bool { return a < 0 }
	worst := func(a, b int) int { return cmp.Compare(a, b) } // the most evil, likeliest wanted
	who := targets(ctx, r, evil, worst)
	if len(who) == 0 {
		r.Logf("reward: no evil trader known for the police")
		return agent.Done, nil
	}
	if here, st, err := goShop(ctx, r, "reward", w.StarDock()); !here {
		return st, err
	}
	if err := withdraw(ctx, r, int64(cost)); err != nil {
		return agent.Done, declined(r, "reward", err)
	}
	if int64(cost) > w.Credits() {
		r.Logf("reward: %d credits aboard, too few for %d", w.Credits(), cost)
		return agent.Done, nil
	}
	for _, name := range who {
		if g.tried >= bountyTries {
			break
		}
		g.tried++
		before := w.Alignment()
		d, err := r.Do(ctx, "police_bounty", map[string]any{"who": name, "credits": cost})
		if d != nil && d.OK {
			r.Logf("reward: %d on %s: alignment %d by %v", cost, name, before, deref(d.Alignment))
			return agent.Done, refresh(ctx, r, nil)
		}
		var f *agent.Failed
		if !errors.As(err, &f) {
			return agent.Done, err
		}
		if f.Done.Reason != events.ReasonNoTarget {
			return agent.Done, refresh(ctx, r, declined(r, "reward", err))
		}
		r.Logf("reward: %v", err) // not wanted: the next
	}
	return agent.Done, nil
}
