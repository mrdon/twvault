package goals

import (
	"context"
	"errors"
	"fmt"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// One way to go shopping. Every errand that goes somewhere to spend
// money or see an official (the Shipyards, the Hardware Emporium, the
// bank and the police at the StarDock, a class 0 port's holds and
// fighters, Sol's fighters for a beacon) is built on goShop and
// acquire, so they agree on:
//
//   - where: no shop known, or one where a ship died (Unsafe), ends the
//     errand for today;
//   - the way: travel, by TransWarp when a jump pays; a move with no
//     route, or one refused as unsafe, ends the errand for today, with
//     the reason in the log; any other failure is the brain's
//     (reflexes);
//   - money: at the StarDock, withdraw draws on the bank for what the
//     purchase costs at Price, and for working capital to leave with;
//     anywhere, it buys no more than the credits aboard then cover;
//   - the buy: what was asked and what was bought go to the log; a buy
//     the game turned down (not sold here, too few credits) ends the
//     errand without an error (declined); and info refreshes the ship's
//     credits, gear and limits after it, whatever happened.
//
// Before this each errand had its own copy, and they had drifted: some
// never checked the dock was safe, some returned a refusal to the brain
// as a failure, one bought without logging or refreshing.

// goShop takes the rival toward the shop in sector s for an errand
// (who, for the log). here: it is there, and the step can buy. Else the
// step ends with st and err: Running while on the way, Done when there
// is no going today.
func goShop(ctx context.Context, r *agent.Rival, who string, s int) (here bool, st agent.Status, err error) {
	w := r.W
	switch {
	case s == 0:
		return false, agent.Done, nil
	case w.Unsafe(s):
		r.Logf("%s: %d is unsafe", who, s)
		return false, agent.Done, nil
	case w.Here == s:
		return true, agent.Running, nil
	}
	// A step does one thing: the buy waits for the next, after the
	// brain's reflexes have seen where the trip ended.
	if _, err := travel(ctx, r, s); err != nil {
		if agent.NoRoute(err) || unsafe(err) {
			r.Logf("%s: %v", who, err)
			return false, agent.Done, nil // no way there today
		}
		return false, agent.Running, err
	}
	return false, agent.Running, nil
}

// acquire buys items at the shop the rival is at, by the rules above,
// and says how many it got in all.
func acquire(ctx context.Context, r *agent.Rival, who string, items map[string]int) (int, error) {
	w := r.W
	cost := costOf(w, items)
	if w.Here == w.StarDock() {
		if err := withdraw(ctx, r, cost); err != nil {
			return 0, err
		}
	}
	items = fit(w, items, cost)
	if len(items) == 0 {
		r.Logf("%s: %d credits aboard, too few for %d", who, w.Credits(), cost)
		return 0, nil
	}
	args := map[string]any{}
	for _, k := range sortedItems(items) {
		args[k] = items[k]
	}
	d, err := r.Do(ctx, "buy", map[string]any{"items": args})
	n := 0
	if d != nil {
		r.Logf("%s: asked %v, bought %v", who, asked(items), bought(d.Bought))
		for _, b := range d.Bought {
			n += b.Count
		}
	}
	return n, refresh(ctx, r, declined(r, who, err))
}

// fit scales items down to what the credits aboard cover, by the share
// of cost they cover; items with none left are dropped.
func fit(w *world.World, items map[string]int, cost int64) map[string]int {
	have := w.Credits()
	if w.Status.Credits == nil || have >= cost || cost <= 0 {
		return items
	}
	out := map[string]int{}
	for _, k := range sortedItems(items) {
		if n := int(int64(items[k]) * have / cost); n > 0 {
			out[k] = n
		}
	}
	return out
}

// refresh asks for the ship's state after a purchase (credits, gear,
// limits), keeping err, the purchase's, ahead of its own.
func refresh(ctx context.Context, r *agent.Rival, err error) error {
	if _, ierr := r.Do(ctx, "info", nil); ierr != nil && err == nil {
		err = ierr
	}
	return err
}

// asked lists a purchase for the log, in order.
func asked(items map[string]int) []string {
	var out []string
	for _, k := range sortedItems(items) {
		out = append(out, fmt.Sprintf("%s %d", k, items[k]))
	}
	return out
}

// bought lists what a buy got, with the prices paid, for the log.
func bought(bs []events.BuyResult) []string {
	var out []string
	for _, b := range bs {
		s := fmt.Sprintf("%s %d", b.Item, b.Count)
		if b.Price != nil {
			s += fmt.Sprintf(" for %d", *b.Price)
		}
		out = append(out, s)
	}
	return out
}

// declined turns a buy the game turned down (not sold here, or short of
// credits) into a finished errand: the game is back at the command
// prompt, and an error would have the brain step the goal again, buying
// the same refused item until the day's failures run out.
func declined(r *agent.Rival, goal string, err error) error {
	var f *agent.Failed
	if errors.As(err, &f) && (f.Done.Reason == events.ReasonRefused || f.Done.Reason == events.ReasonCredits) {
		r.Logf("%s: %v", goal, err)
		return nil
	}
	return err
}
