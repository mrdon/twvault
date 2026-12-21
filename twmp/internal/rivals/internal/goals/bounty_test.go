package goals

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
)

// A thief ready to steal, or a hunter staying evil, buys its way down
// in the Underground: past its line by a margin, as far as the money
// above its reserve goes, and only while the door lets it in.
func TestWantContract(t *testing.T) {
	thief, pirate := agent.Presets["thief"], agent.Presets["pirate"]
	ready := StealExp(thief)
	// 50 down to -120, and 10 more: 180 points at 250.
	if got := WantContract(evilWorld(ready, 50, 1_000_000), thief); got != 45_000 {
		t.Errorf("thief at 50: offers %d, want 45,000", got)
	}
	if got := WantContract(evilWorld(ready, 250, 1_000_000), thief); got != 0 {
		t.Errorf("thief at 250 (the door turns it away): offers %d", got)
	}
	if got := WantContract(evilWorld(ready/2, 50, 1_000_000), thief); got != 0 {
		t.Errorf("thief short of experience: offers %d", got)
	}
	if got := WantContract(evilWorld(ready, -130, 1_000_000), thief); got != 0 {
		t.Errorf("thief already evil: offers %d", got)
	}
	// Short of money: what it can spare above its reserve, if worth it.
	reserve := int64(agent.Scale(knobs.K.BustReserve, thief.Hoard))
	if got := WantContract(evilWorld(ready, 50, reserve+20_000), thief); got != 20_000 {
		t.Errorf("thief with 20,000 to spare: offers %d", got)
	}
	if got := WantContract(evilWorld(ready, 50, reserve+1_000), thief); got != 0 {
		t.Errorf("thief with 1,000 to spare: offers %d", got)
	}
	// A pirate (an outlaw, outlaw.go) only to below its own line: 50
	// down to -30, and 10.
	if got := WantContract(evilWorld(100, 50, 1_000_000), pirate); got != 22_500 {
		t.Errorf("pirate at 50: offers %d, want 22,500", got)
	}
	for _, name := range []string{"merchant", "baron"} {
		if got := WantContract(evilWorld(ready, 50, 1_000_000), agent.Presets[name]); got != 0 {
			t.Errorf("%s offers %d in the Underground", name, got)
		}
	}
	defer func(k knobs.Knobs) { knobs.K = k }(knobs.K)
	knobs.K.Bounties = 0
	if got := WantContract(evilWorld(ready, 50, 1_000_000), thief); got != 0 {
		t.Errorf("bounties off: offers %d", got)
	}
}

// A builder after the commission posts police rewards for the points it
// lacks, when it can pay for them on top of what the commission is for.
func TestWantReward(t *testing.T) {
	baron := agent.Presets["baron"]
	w := evilWorld(500, 300, 1_000_000)
	if got := WantReward(w, baron); got != 210_000 { // 300 up to 510 at 1,000
		t.Errorf("baron at 300: posts %d, want 210,000", got)
	}
	if got := WantReward(evilWorld(500, 300, 400_000), baron); got != 0 {
		t.Errorf("baron without the StarShip's spare: posts %d", got)
	}
	if got := WantReward(evilWorld(500, 600, 1_000_000), baron); got != 0 {
		t.Errorf("baron good enough already: posts %d", got)
	}
	w.Estate.Commissioned = true
	if got := WantReward(w, baron); got != 0 {
		t.Errorf("commissioned baron: posts %d", got)
	}
	for _, name := range []string{"merchant", "thief", "pirate"} {
		if got := WantReward(evilWorld(500, 300, 5_000_000), agent.Presets[name]); got != 0 {
			t.Errorf("%s posts %d with the police", name, got)
		}
	}
}

// ranks is a rankings event: name, alignment pairs.
func ranks(pairs ...any) map[string]any {
	var ts []map[string]any
	for i := 0; i < len(pairs); i += 2 {
		ts = append(ts, map[string]any{"rank": i/2 + 1, "name": pairs[i], "experience": 100, "alignment": pairs[i+1]})
	}
	return map[string]any{"type": events.TypeRankings, "traders": ts}
}

// bountyGame is a rival at the StarDock (sector 500) with this
// alignment and 1,000,000 aboard, answering the bounty actions with
// answer and every other action ok.
func bountyGame(t *testing.T, p string, align int, answer func(string, map[string]any) map[string]any) (*shopGame, *agent.Rival, *int) {
	w := evilWorld(StealExp(agent.Presets[p]), align, 1_000_000)
	w.Here, w.Status.Sector, w.Status.Trader = 500, events.Ptr(500), "Test"
	now := align
	g, r := newShopGame(t, w, func(action string, args map[string]any) ([]map[string]any, map[string]any) {
		switch action {
		case "rankings":
			return []map[string]any{ranks("Test", align, "Saint", 900, "Ann", 150, "Crook", -400, "Worse", -800)}, nil
		case "info":
			return []map[string]any{status(map[string]any{"alignment": now})}, nil
		}
		done := answer(action, args)
		if n, ok := done["alignment"].(int); ok {
			now += n
		}
		return nil, done
	})
	r.P = agent.Presets[p]
	return g, r, &now
}

func run(t *testing.T, g agent.Goal, r *agent.Rival) {
	t.Helper()
	for range 10 {
		st, err := g.Step(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		if st == agent.Done {
			return
		}
	}
	t.Fatal("the goal never finished")
}

// The first trip buys the password from the grimy trader and
// remembers it, then puts a hit on the best-aligned other trader.
func TestContractTrip(t *testing.T) {
	g, r, now := bountyGame(t, "thief", 50, func(action string, args map[string]any) map[string]any {
		switch action {
		case "underground_password":
			return map[string]any{"ok": true, "password": "BEWARE THE JAWS THAT BITE!"}
		case "underground_bounty":
			n := int(args["credits"].(float64))
			return map[string]any{"ok": true, "alignment": -n / contractRate}
		}
		return nil
	})
	run(t, &Contract{}, r)
	if r.W.Estate.Underground != "BEWARE THE JAWS THAT BITE!" {
		t.Errorf("password remembered: %q", r.W.Estate.Underground)
	}
	want := `underground_bounty {"credits":45000,"password":"BEWARE THE JAWS THAT BITE!","who":"Saint"}`
	if !slices.Contains(g.sent, want) {
		t.Errorf("sent %v, want %s", g.sent, want)
	}
	if *now != -130 || !Evil(r.W) {
		t.Errorf("alignment %d (%d known), want -130", *now, r.W.Alignment())
	}

	// The next trip knows the password: straight to the Underground.
	g, r, _ = bountyGame(t, "thief", 50, func(action string, args map[string]any) map[string]any {
		if action == "underground_password" {
			t.Error("asked the grimy trader again")
		}
		return map[string]any{"ok": true, "alignment": -180}
	})
	r.W.Estate.Underground = "OLD"
	run(t, &Contract{}, r)
	if !strings.Contains(strings.Join(g.sent, "\n"), `"password":"OLD"`) {
		t.Errorf("sent %v", g.sent)
	}
}

// A password the door refuses was changed: forgotten, never tried
// again (the doorman beats, then kills, a repeat). A name the game
// doesn't know moves on to the next trader.
func TestContractRefused(t *testing.T) {
	g, r, _ := bountyGame(t, "thief", 50, func(action string, args map[string]any) map[string]any {
		return map[string]any{"ok": false, "reason": events.ReasonRefused, "error": "wrong password"}
	})
	r.W.Estate.Underground = "OLD"
	run(t, &Contract{}, r)
	if r.W.Estate.Underground != "" {
		t.Errorf("kept a refused password")
	}
	if n := strings.Count(strings.Join(g.sent, "\n"), "underground_bounty"); n != 1 {
		t.Errorf("tried the door %d times", n)
	}

	g, r, _ = bountyGame(t, "thief", 50, func(action string, args map[string]any) map[string]any {
		if args["who"] == "Saint" {
			return map[string]any{"ok": false, "reason": events.ReasonNoTarget, "error": "no trader named Saint"}
		}
		return map[string]any{"ok": true, "alignment": -180}
	})
	r.W.Estate.Underground = "OLD"
	run(t, &Contract{}, r)
	if !strings.Contains(strings.Join(g.sent, "\n"), `"who":"Ann"`) {
		t.Errorf("sent %v, want a hit on Ann next", g.sent)
	}
}

// A baron short of the commission posts a reward on the most evil
// trader it knows, the next when that one isn't wanted, and then can
// take the commission.
func TestRewardTrip(t *testing.T) {
	g, r, now := bountyGame(t, "baron", 300, func(action string, args map[string]any) map[string]any {
		if action != "police_bounty" {
			return nil
		}
		if args["who"] == "Worse" {
			return map[string]any{"ok": false, "reason": events.ReasonNoTarget, "error": "Worse is not on the Ten Most Wanted List"}
		}
		return map[string]any{"ok": true, "alignment": int(args["credits"].(float64)) / rewardRate}
	})
	run(t, &Reward{}, r)
	want := `police_bounty {"credits":210000,"who":"Crook"}`
	if !slices.Contains(g.sent, want) {
		t.Errorf("sent %v, want %s", g.sent, want)
	}
	if *now != 510 || !WantCommission(r.W, r.P) {
		t.Errorf("alignment %d: want 510 and the commission next", *now)
	}
}

// No evil trader known: no trip at all.
func TestRewardNobodyWanted(t *testing.T) {
	w := evilWorld(500, 300, 1_000_000)
	w.Here = 5
	g, r := newShopGame(t, w, func(action string, args map[string]any) ([]map[string]any, map[string]any) {
		if action == "rankings" {
			return []map[string]any{ranks("Saint", 900)}, nil
		}
		return nil, nil
	})
	r.P = agent.Presets["baron"]
	run(t, &Reward{}, r)
	if len(g.sent) != 1 {
		t.Errorf("sent %v, want only the rankings", g.sent)
	}
}
