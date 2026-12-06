package goals

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/agent"
	"github.com/mrdon/twvault/twmp/internal/rivals/internal/driver"
	"github.com/mrdon/twvault/twmp/internal/rivals/knobs"
	"github.com/mrdon/twvault/twmp/internal/rivals/world"
)

// shopGame is a scripted game for the shopping errands: each command
// is answered by answer (the events before its done, and the done's
// fields), and logged as "action {args}" for the test to check.
type shopGame struct {
	pw     *io.PipeWriter
	sent   []string
	answer func(action string, args map[string]any) (evs []map[string]any, done map[string]any)
}

func newShopGame(t *testing.T, w *world.World, answer func(string, map[string]any) ([]map[string]any, map[string]any)) (*shopGame, *agent.Rival) {
	pr, pw := io.Pipe()
	g := &shopGame{pw: pw, answer: answer}
	t.Cleanup(func() { pw.Close() })
	d := driver.New(pr, g.command, w.Apply)
	go g.emit(map[string]any{"type": events.TypeStart})
	var log []string
	r := &agent.Rival{Name: "Test", Ship: "Hull", P: agent.Presets["merchant"], D: d, W: w,
		Logf: func(f string, a ...any) { log = append(log, fmt.Sprintf(f, a...)) }}
	return g, r
}

func (g *shopGame) emit(ev map[string]any) {
	b, _ := json.Marshal(ev)
	g.pw.Write(append(b, '\n'))
}

func (g *shopGame) command(line []byte) {
	var cmd map[string]any
	json.Unmarshal(line, &cmd)
	action, id := cmd["action"].(string), cmd["id"].(string)
	for _, k := range []string{"type", "id", "action", "timeout_ms", "elsewhere"} {
		delete(cmd, k)
	}
	args, _ := json.Marshal(cmd)
	g.sent = append(g.sent, action+" "+string(args))
	evs, done := g.answer(action, cmd)
	if done == nil {
		done = map[string]any{"ok": true}
	}
	done["type"], done["id"], done["action"] = events.TypeDone, id, action
	go func() { // the reader takes them after the command returns
		for _, ev := range evs {
			g.emit(ev)
		}
		g.emit(done)
	}()
}

func status(fields map[string]any) map[string]any {
	fields["type"] = events.TypeStatus
	return fields
}

// shopWorld is a rival in sector 5 with the StarDock in 7, 50,000
// aboard and 80,000 banked, flying a full Merchant Freighter.
func shopWorld() *world.World {
	w := world.New()
	w.Here, w.Dock, w.Bank = 5, 7, 80000
	credits, holds, sector := int64(50000), 60, 5
	w.Status.Credits, w.Status.Holds, w.Status.Sector = &credits, &holds, &sector
	w.Status.ShipLimits = &events.ShipLimits{Holds: 60, Fighters: 300, Shields: 500, GenesisTorpedoes: 2}
	w.Status.Gear = &events.Gear{}
	return w
}

// A shopping errand goes to the StarDock a step at a time, then draws
// what the purchase costs and working capital from the bank, buys, and
// refreshes the ship: the drive here.
func TestAcquireAtStarDock(t *testing.T) {
	w := shopWorld()
	credits := int64(50000)
	g, r := newShopGame(t, w, func(action string, args map[string]any) ([]map[string]any, map[string]any) {
		switch action {
		case "move":
			return []map[string]any{status(map[string]any{"sector": 7})}, nil
		case "bank":
			credits += int64(args["withdraw"].(float64))
			return []map[string]any{status(map[string]any{"credits": credits})}, nil
		case "buy":
			credits -= 50000
			return []map[string]any{status(map[string]any{"credits": credits})},
				map[string]any{"ok": true, "bought": []map[string]any{{"item": "transwarp", "count": 1, "price": 50000}}}
		}
		return nil, nil
	})
	ctx := context.Background()
	st, err := (&Drive{}).Step(ctx, r)
	if st != agent.Running || err != nil || w.Here != 7 {
		t.Fatalf("first step: %v %v, in %d; want running, at the StarDock", st, err, w.Here)
	}
	if st, err := (&Drive{}).Step(ctx, r); st != agent.Done || err != nil {
		t.Fatalf("second step: %v %v, want done", st, err)
	}
	// 50,000 for the drive and 10,000 working capital, less the 50,000
	// aboard.
	want := []string{`move {"sector":7}`, `bank {"withdraw":10000}`, `buy {"items":{"transwarp":1}}`, `info {}`}
	if !slices.Equal(g.sent, want) {
		t.Errorf("sent %q, want %q", g.sent, want)
	}
}

// No way to the shop, a shop where a ship died, or a buy the game
// turns down: each ends the errand for today without an error, so the
// brain doesn't count a failure and step it again.
func TestShopTripGivesUp(t *testing.T) {
	ctx := context.Background()
	w := shopWorld()
	w.Danger = map[int]bool{7: true}
	g, r := newShopGame(t, w, func(string, map[string]any) ([]map[string]any, map[string]any) { return nil, nil })
	if st, err := (&Commission{}).Step(ctx, r); st != agent.Done || err != nil || len(g.sent) != 0 {
		t.Errorf("unsafe StarDock: %v %v, sent %q; want done, nothing sent", st, err, g.sent)
	}

	w = shopWorld()
	g, r = newShopGame(t, w, func(string, map[string]any) ([]map[string]any, map[string]any) {
		return nil, map[string]any{"ok": false, "reason": events.ReasonNoRoute}
	})
	if st, err := (&Genesis{}).buy(ctx, r); st != agent.Done || err != nil {
		t.Errorf("no route: %v %v; want done", st, err)
	}

	w = shopWorld()
	w.Here = 7
	g, r = newShopGame(t, w, func(action string, _ map[string]any) ([]map[string]any, map[string]any) {
		if action == "buy" {
			return nil, map[string]any{"ok": false, "reason": events.ReasonRefused, "error": "not sold here"}
		}
		return nil, nil
	})
	if st, err := (&Genesis{}).buy(ctx, r); st != agent.Done || err != nil {
		t.Errorf("refused: %v %v; want done", st, err)
	}
	if last := g.sent[len(g.sent)-1]; last != "info {}" {
		t.Errorf("after a refused buy sent %q last, want info", last)
	}
}

// A purchase buys no more than the credits aboard cover once the bank
// is drawn on: here two busts' gear with 60,000 aboard and none banked.
func TestAcquireFits(t *testing.T) {
	w := shopWorld()
	w.Here, w.Bank = 7, 0
	c := int64(60000)
	w.Status.Credits = &c
	g, r := newShopGame(t, w, func(string, map[string]any) ([]map[string]any, map[string]any) { return nil, nil })
	if _, err := acquire(context.Background(), r, "test", map[string]int{"genesis_torpedoes": 2, "atomic_detonators": 2}); err != nil {
		t.Fatal(err)
	}
	if want := `buy {"items":{"atomic_detonators":1,"genesis_torpedoes":1}}`; !slices.Contains(g.sent, want) {
		t.Errorf("sent %q, want %s", g.sent, want)
	}
}

// Prices: what the rival paid last, else the list; the Imperial
// StarShip's from the catalogue, found by class number whatever the
// game calls it.
func TestPrices(t *testing.T) {
	w := world.New()
	if got := Price(w, "cloaks"); got != 25000 {
		t.Errorf("cloaks before buying any: %d, want the list's 25,000", got)
	}
	w.Prices = map[string]int{"cloaks": 30000}
	if got := Price(w, "cloaks"); got != 30000 {
		t.Errorf("cloaks after paying 30,000: %d", got)
	}
	if got := starShipPrice(w); got != 128600 {
		t.Errorf("ISS price, catalogue unread: %d, want stock 128,600", got)
	}
	w.Ships = map[int]events.ShipSpec{9: {Number: 9, Class: "Dreadnought", Cost: 192900}}
	if got := starShipPrice(w); got != 192900 {
		t.Errorf("ISS price from a renamed, dearer catalogue entry: %d", got)
	}
}

// A planet bust buys as many sets as the ship has room for Genesis
// torpedoes (its class's limit, not a stock five).
func TestBustLoopsShipRoom(t *testing.T) {
	w := shopWorld()
	c, align, exp := int64(5_000_000), 900, 0
	w.Status.Credits, w.Status.Alignment, w.Status.Experience = &c, &align, &exp
	p := agent.Presets["thief"]
	if got := bustLoops(w, p); got != 2 {
		t.Errorf("Freighter (2 torpedoes): %d busts, want 2", got)
	}
	w.Status.ShipLimits.GenesisTorpedoes = 10
	if got := bustLoops(w, p); got <= 5 {
		t.Errorf("room for 10: %d busts, want more than a stock 5", got)
	}
	// Torpedoes left from a trip cut short: only detonators to buy.
	w.Status.Gear.GenesisTorpedoes = 3
	if got := bustGear(w, 3); len(got) != 1 || got["atomic_detonators"] != 3 {
		t.Errorf("3 torpedoes aboard, 3 busts: buys %v, want 3 detonators", got)
	}
}

// What the Strategist saves for is what the Shipyards errand would buy
// once the money is there: never a class it may not buy (the Imperial
// StarShip uncommissioned), and nothing once NextShip finds one today.
func TestUpgradeCostAgreesWithNextShip(t *testing.T) {
	w := world.New()
	w.Ships = map[int]events.ShipSpec{
		1: {Number: 1, Class: "Merchant Cruiser", Cost: 26300, MaxHolds: 75, MovesPerDay: 250},
		8: {Number: 8, Class: "Merchant Freighter", Cost: 36200, MaxHolds: 60, MovesPerDay: 375},
		9: {Number: 9, Class: "Imperial StarShip", Cost: 128600, MaxHolds: 150, MovesPerDay: 208, TransWarp: true},
	}
	w.Status.ShipType = "Atomo Merchant Cruiser"
	c := int64(10000)
	w.Status.Credits = &c
	p := agent.Presets["merchant"]
	if got, want := UpgradeCost(w, p), int64(36200+20000); got != want {
		t.Errorf("saving for the Freighter: %d, want %d", got, want)
	}
	c = 60000
	if _, ok := NextShip(w, p); !ok || UpgradeCost(w, p) != 0 {
		t.Errorf("Freighter in reach: NextShip %v, UpgradeCost %d; want a ship and 0", ok, UpgradeCost(w, p))
	}
	// A builder values the ISS's holds, but uncommissioned it is no
	// saving goal: only the Freighter is.
	b := agent.Presets["baron"]
	c = 10000
	if upgrade(w, b, w.Ships[9], 0) {
		t.Error("the ISS is an upgrade for an uncommissioned baron")
	}
	w.Estate.Commissioned = true
	if knobs.K.StarShipStage == 0 && !upgrade(w, b, w.Ships[9], 0) {
		t.Error("the ISS is no upgrade for a commissioned baron")
	}
}

// Ship classes are known by number: a renamed game's pod and Imperial
// StarShip are still a pod and an ISS once the catalogue is read, and
// stock names still work before it.
func TestClassesByNumber(t *testing.T) {
	w := world.New()
	w.Status.ShipType = "*** Escape Pod ***"
	if !w.InPod() {
		t.Error("stock pod, no catalogue: not in a pod")
	}
	names := []string{"Clipper", "Scout", "Frigate", "Battler", "Flagship", "Colonial", "Tran",
		"Freighter", "Dreadnought", "GunStar", "Master", "Stellation", "Orion", "Sentinel", "Mule"}
	w.Ships = map[int]events.ShipSpec{}
	for i, n := range names {
		w.Ships[i+1] = events.ShipSpec{Number: i + 1, Class: n, Cost: 1000}
	}
	w.Status.ShipType = "Lifeboat"
	if !w.InPod() {
		t.Error("a type the full catalogue doesn't list: not a pod")
	}
	w.Status.ShipType = "Bitubo Dreadnought"
	if w.InPod() || !w.StarShip() {
		t.Errorf("renamed ISS: pod %v, StarShip %v", w.InPod(), w.StarShip())
	}
	if !starShip(w.Ships[9]) || starShip(w.Ships[8]) {
		t.Error("the catalogue's ISS is class 9, whatever its name")
	}
}

// A sector the game avoids is refused unless the rival dared it; a
// dared one is sent with avoided set, so the move answers the game's
// warning with yes instead of ending avoided.
func TestMoveIntoDaredAvoid(t *testing.T) {
	w := shopWorld()
	w.Avoids = map[int]bool{7: true}
	g, r := newShopGame(t, w, func(action string, args map[string]any) ([]map[string]any, map[string]any) {
		return []map[string]any{status(map[string]any{"sector": 7})}, nil
	})
	ctx := context.Background()
	if _, err := r.Do(ctx, "move", map[string]any{"sector": 7}); err == nil {
		t.Fatal("moved into an avoided sector not dared")
	}
	w.Dare(7)
	if _, err := r.Do(ctx, "move", map[string]any{"sector": 7}); err != nil {
		t.Fatal(err)
	}
	want := []string{`move {"avoided":true,"sector":7}`}
	if !slices.Equal(g.sent, want) {
		t.Errorf("sent %q, want %q", g.sent, want)
	}
}
