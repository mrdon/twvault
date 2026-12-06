package goals

import (
	"context"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/knobs"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/world"
)

// 1.03d taxes a good trader 10% of the credits aboard at login, from
// 50,000 up; the Galactic Bank at the StarDock holds up to 100,000
// untaxed. So a rival banks its savings before the day ends and draws
// on them to buy a ship or gear.
const (
	taxedFrom = 50000
	bankLimit = 100000
	// knobs.K.BankTurns is the turns kept for the trip to the bank, above the
	// moves to get there (taken as up to 3 turns each).
	turnsPerMove = 3
)

// BankRoom is how much more the bank takes.
func BankRoom(w *world.World) int64 { return max(0, bankLimit-w.Bank) }

// toBank is what to deposit now: what is aboard above working capital,
// as far as the bank takes it.
func toBank(w *world.World) int64 {
	return min(w.Credits()-working(w), BankRoom(w))
}

// Working capital, the one rule for the credits a rival keeps aboard
// rather than in the bank or a treasury, and draws back when it spends:
//
//   - load is the least that fills the holds with goods: 60 a hold and
//     1,000 over. Shopping spends down to it, since holds pay best (a
//     new trader starts with 300 credits; a pod buys its holds back one
//     at a time).
//   - working is load, and never less than knobs.K.KeepAboard: the float
//     banking, the treasury and every purchase at the StarDock leave
//     aboard, for dearer goods and the next shop.
func load(w *world.World) int64 { return int64(w.Holds())*60 + 1000 }

func working(w *world.World) int64 {
	return max(int64(knobs.K.KeepAboard), load(w)+TollReserve(w))
}

// TollReserve is the credits a trader keeps aboard for the tolls on the
// ways it works, which trading must not spend: with its money in the
// bank or a treasury and the rest in cargo, a merchant inside a
// warlord's realm had a few hundred aboard and could neither pay the
// realm's tolls nor fight them; seasons had one walled in for days with
// 250,000 in treasuries it could not reach. A veteran keeps the tolls
// of its loaded leg (the dearer way between its pair's ports) and of
// the way home (the dearer of the StarDock and its planets), as last
// seen, at most knobs.K.TollReserve thousandths of all it has.
func TollReserve(w *world.World) int64 {
	turn := w.TurnWorth
	if turn <= 0 {
		turn = knobs.K.TollTurn
	}
	n := 0
	if p := w.LastPair; p != nil && p.Buy != p.Sell {
		n = max(w.Routes(p.Buy, turn, 100)[p.Sell].Tolls, w.Routes(p.Sell, turn, 100)[p.Buy].Tolls)
	}
	home := 0
	if w.Here != 0 {
		ways := w.Routes(w.Here, turn, 100)
		home = ways[w.StarDock()].Tolls
		for _, pl := range w.Estate.Planets {
			home = max(home, ways[pl.Sector].Tolls)
		}
	}
	most := (w.Wealth() + w.Treasuries()) * int64(knobs.K.TollReserve) / 1000
	return min(int64(n+home), most)
}

// WantBank says whether to go and bank now: the rival would log in taxed
// tomorrow, and the day's turns are nearly down to the trip there.
func WantBank(w *world.World) bool {
	dock := w.StarDock()
	if dock != 0 && w.Bank > 0 && w.Status.Credits != nil && w.Credits() < working(w)/4 {
		return true // too little aboard to buy a load: draw on savings
	}
	if dock == 0 || w.Credits() < taxedFrom || toBank(w) <= 0 {
		return false
	}
	return w.Turns() >= 0 && w.Turns() <= turnsTo(w, dock)+knobs.K.BankTurns
}

// turnsTo is the turns a trip to sector s is taken to cost, for an
// errand that must end the day there (the bank, the treasury, the
// night's citadel): turnsPerMove a move, and a way the rival doesn't
// know counted as 15 moves (the autopilot may know one).
func turnsTo(w *world.World, s int) int {
	if s == w.Here {
		return 0
	}
	if p := w.Path(func(n int) bool { return n == s }); p != nil {
		return len(p) * turnsPerMove
	}
	return 15 * turnsPerMove
}

// Bank goes to the StarDock and deposits what toBank says.
type Bank struct{}

func (*Bank) Name() string { return "bank" }

func (*Bank) Step(ctx context.Context, r *agent.Rival) (agent.Status, error) {
	w := r.W
	if here, st, err := goShop(ctx, r, "bank", w.StarDock()); !here {
		return st, err
	}
	if w.Credits() < working(w)/4 {
		return agent.Done, withdraw(ctx, r, 0)
	}
	n := toBank(w)
	if n <= 0 {
		return agent.Done, nil
	}
	_, err := r.Do(ctx, "bank", map[string]any{"deposit": n})
	r.Logf("bank: deposited %d, balance %d", n, w.Bank)
	return agent.Done, err
}

// withdraw draws from the bank what a purchase of cost needs beyond the
// credits aboard, and working capital to leave with: a rival that
// spends its last credits on gear can't buy goods to trade. The rival
// must be at the StarDock.
func withdraw(ctx context.Context, r *agent.Rival, cost int64) error {
	w := r.W
	need := min(cost+working(w)-w.Credits(), w.Bank)
	if need <= 0 {
		return nil
	}
	d, err := r.Do(ctx, "bank", map[string]any{"withdraw": need})
	if d != nil && !d.OK && d.Reason == events.ReasonRefused {
		w.Bank = 0 // the game knows better: nothing to draw
	}
	return err
}
