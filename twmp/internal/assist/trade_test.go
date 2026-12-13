package assist_test

import (
	"strings"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

// item finds an item of the View's section by ID.
func item(v assist.View, section, id string) (assist.Item, bool) {
	s, _ := textui.Section(v, section)
	for _, it := range s.Items {
		if it.ID == id {
			return it, true
		}
	}
	return assist.Item{}, false
}

// at goes to a sector and waits there, ready, with nothing sent since.
func at(t *testing.T, c *call, s int) assist.View {
	t.Helper()
	c.g.reveal(2, 3)
	c.run(t, "G", "2")
	if s != 2 {
		c.run(t, "G", "3")
	}
	c.g.forget()
	return c.v.until(t, "ready there", func(v assist.View) bool { return v.Ready && v.Sector == s })
}

// F14: at a port, "Trade here" fills the holds with what the
// pair partner next door buys, and says what it traded.
func TestTradeHere(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.exp = 2 })
	if _, ok := item(c.ready(t), assist.SectionHere, "trade"); ok {
		t.Fatal("trade offered at Sol, which has no trading port")
	}
	v := at(t, c, 2)
	it, ok := item(v, assist.SectionHere, "trade")
	if !ok || it.Label != "Trade here" || it.Detail != "buy Fuel Ore" {
		t.Fatalf("trade at 2: %+v\n%s", it, textui.Menu(v))
	}
	if a := it.Asks[0]; a.Default != "Fuel Ore" || strings.Join(a.Choices, ",") != "Fuel Ore,Nothing" {
		t.Fatalf("buy ask: %+v", a)
	}
	// The pair's own item keeps the first key.
	if first, _ := textui.Pick(v, "1"); !strings.HasPrefix(first.ID, "pair:") {
		t.Fatalf("key 1 is %q", first.Label)
	}
	if v := c.runID(t, "trade"); v.Note != "Bought 20 Fuel Ore for 400, +2 exp." || v.NoteKind != assist.NoteDone {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	wantCommands(t, c.g, `trade {"buy":{"fuel_ore":"max"},"haggle":"exact"}`)

	// Holds full of what 2 doesn't buy: the item stays and says why,
	// and running it says so without docking (no turn).
	v = c.v.until(t, "loaded", func(v assist.View) bool {
		return v.Ready && v.Ship != nil && v.Ship.Cargo != nil && v.Ship.Cargo.FuelOre == 20
	})
	why := "holds full: Fuel Ore not bought; 3 buys, 1 hop"
	if it, ok := item(v, assist.SectionHere, "trade"); !ok || it.Detail != why || len(it.Asks) != 0 {
		t.Fatalf("trade with full holds and nothing to sell: %+v\n%s", it, textui.Menu(v))
	}
	c.g.forget()
	if v := c.runID(t, "trade"); v.Note != "Nothing to trade: "+why+"." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
}

// F14: sell only, by answering Nothing; a product the port doesn't sell
// is refused with nothing sent.
func TestTradeHereSellOnly(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.cargo["fuel_ore"] = 20 })
	v := at(t, c, 3)
	if it, _ := item(v, assist.SectionHere, "trade"); it.Detail != "sell Fuel Ore, buy Equipment" {
		t.Fatalf("trade at 3: %+v", it)
	}
	if v := c.runID(t, "trade", "Fuel Ore"); !strings.HasPrefix(v.Note, "Buy what?") {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
	if v := c.runID(t, "trade", "nothing"); v.Note != "Sold 20 Fuel Ore for 800." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `trade {"haggle":"exact","sell":{"fuel_ore":"all"}}`)
}

// F14: "Trade here, then at 3": buys what 3 buys, sails, sells it and
// fills the holds there.
func TestTradeThenNextDoor(t *testing.T) {
	c := play(t, &memStore{})
	v := at(t, c, 2)
	it, ok := item(v, assist.SectionHere, "tradeto:3")
	if !ok || it.Label != "Trade → 3" {
		t.Fatalf("no trip from 2:\n%s", textui.Menu(v))
	}
	want := "At 2: bought 20 Fuel Ore for 400. At 3: sold 20 Fuel Ore for 800; bought 20 Equipment for 800."
	if v := c.runID(t, "tradeto:3"); v.Note != want {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `trade {"buy":{"fuel_ore":"max"},"haggle":"exact"}`, `move {"sector":3}`,
		`trade {"buy":{"equipment":"max"},"haggle":"exact","sell":{"fuel_ore":"all"}}`)
}

// F14: in a sector the helper keeps out of, the item says so and
// trades nothing.
func TestTradeNotInHazard(t *testing.T) {
	c := play(t, &memStore{})
	at(t, c, 2)
	c.g.wait([]map[string]any{{"type": events.TypeAvoids, "sectors": []int{2}}}, nil)
	v := c.v.until(t, "2 avoided", func(v assist.View) bool {
		it, ok := item(v, assist.SectionHere, "trade")
		return v.Ready && ok && it.Detail == "hazard"
	})
	c.g.forget()
	if v := c.runID(t, "trade"); !strings.HasPrefix(v.Note, "Not going to 2") {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g)
	if _, ok := item(v, assist.SectionHere, "tradeto:3"); ok {
		t.Fatalf("trip offered from a hazard:\n%s", textui.Menu(v))
	}
}

// F15: trading by hand, at the port's question, the helper offers only
// Auto-haggle (and what sends nothing), which finishes that trade.
func TestAutoHaggle(t *testing.T) {
	c := play(t, &memStore{})
	at(t, c, 2)
	c.g.ask(map[string]any{"step": events.TradeQuantity, "product": "fuel_ore", "side": "buy", "sector": 2,
		"available": 2000, "on_board": 0, "default": 20})
	v := c.v.until(t, "asked", func(v assist.View) bool { return v.Ready && len(section(t, v, assist.SectionHere)) == 1 })
	it, _ := textui.Pick(v, "1")
	if it.ID != "autohaggle" || it.Label != "Auto-haggle" || it.Detail != "buy 20 Fuel Ore" {
		t.Fatalf("at the quantity question: %+v", it)
	}
	for _, s := range []string{assist.SectionPairs, assist.SectionCommands} {
		if _, ok := textui.Section(v, s); ok {
			t.Fatalf("section %s offered mid-trade:\n%s", s, textui.Menu(v))
		}
	}
	// Anything else that needs the command prompt is refused.
	if v := c.runID(t, "goto", "4"); v.Note != "Finish trading first." {
		t.Fatalf("goto mid-trade: %q", v.Note)
	}
	if v := c.runID(t, "autohaggle"); v.Note != "Bought 20 Fuel Ore for 400." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `haggle {"haggle":"exact"}`)

	// At an offer: the port's price in the detail.
	c.run(t, "G", "3")
	c.g.forget()
	c.g.ask(map[string]any{"step": events.TradeOffer, "product": "fuel_ore", "side": "sell", "sector": 3,
		"quantity": 20, "price": 1234})
	v = c.v.until(t, "offer", func(v assist.View) bool { it, _ := textui.Pick(v, "1"); return it.ID == "autohaggle" })
	if it, _ := textui.Pick(v, "1"); it.Detail != "sell 20 Fuel Ore, offers 1,234" {
		t.Fatalf("at the offer: %+v", it)
	}
	if v := c.runID(t, "autohaggle"); v.Note != "Sold 20 Fuel Ore for 800." {
		t.Fatalf("note %q", v.Note)
	}
	// Back at the command prompt: the usual menu, no Auto-haggle.
	v = c.ready(t)
	if _, ok := item(v, assist.SectionHere, "autohaggle"); ok {
		t.Fatalf("auto-haggle offered at the command prompt:\n%s", textui.Menu(v))
	}
	if _, ok := textui.Section(v, assist.SectionCommands); !ok {
		t.Fatalf("no commands back at the command prompt:\n%s", textui.Menu(v))
	}
}

// F15: a turn at the port's prompt with no question in it (the player
// typing an answer) offers nothing: the helper never types into a half
// answer.
func TestAutoHaggleNotMidAnswer(t *testing.T) {
	c := play(t, &memStore{})
	at(t, c, 2)
	c.g.ask(map[string]any{"step": events.TradeQuantity, "product": "fuel_ore", "side": "buy", "default": 20})
	c.v.until(t, "asked", func(v assist.View) bool { _, ok := item(v, assist.SectionHere, "autohaggle"); return ok })
	c.quiet()
	c.g.wait(nil, nil) // a turn at the same prompt, no trade event
	c.v.until(t, "typing", func(v assist.View) bool { return !v.Ready })
	c.in <- assist.Input{Run: "autohaggle"}
	c.quiet()
	wantCommands(t, c.g)
}

// F8 for F14: the trade is held back by the turn reserve, and the trip
// sells here only when there are no turns to carry a load over.
func TestTradeHereReserve(t *testing.T) {
	c := play(t, &memStore{}, func(g *fakeGame) { g.cargo["organics"] = 20 })
	at(t, c, 2)
	if v := c.runID(t, "trade", "", "99"); v.Note != "Keep 99 turns; 99 left." || v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	wantCommands(t, c.g)
	if v := c.runID(t, "tradeto:3", "97"); v.Note != "Stopped: keep 97 turns, 98 left. At 2: sold 20 Organics for 1,200." {
		t.Fatalf("note %q", v.Note)
	}
	wantCommands(t, c.g, `trade {"haggle":"exact","sell":{"organics":"all"}}`)
}

// F15 (QA D2, D3): the player's first key at the port's question
// withdraws Auto-haggle at once (the server's Typed, ahead of the echo
// turn the stream holds back); clicking it then says why; mid-answer
// the View holds no errands; erasing the answer brings it back.
func TestAutoHaggleTyped(t *testing.T) {
	c := play(t, &memStore{})
	at(t, c, 2)
	q := "How many holds of Fuel Ore do you want to buy [20]?"
	c.g.mu.Lock()
	c.g.line = q
	c.g.mu.Unlock()
	c.g.ask(map[string]any{"step": events.TradeQuantity, "product": "fuel_ore", "side": "buy", "default": 20})
	c.v.until(t, "asked", func(v assist.View) bool { _, ok := item(v, assist.SectionHere, "autohaggle"); return ok })
	c.quiet()

	c.in <- assist.Input{Typed: true} // "4", its echo not in the stream yet
	v := c.v.until(t, "typing", func(v assist.View) bool { return !v.Ready })
	if _, ok := textui.Section(v, assist.SectionHere); ok {
		t.Fatalf("errands offered mid-answer:\n%s", textui.Menu(v))
	}
	if _, ok := textui.Section(v, assist.SectionCommands); ok {
		t.Fatalf("commands offered mid-answer:\n%s", textui.Menu(v))
	}
	c.in <- assist.Input{Run: "autohaggle"}
	v = c.v.until(t, "refused", func(v assist.View) bool { return strings.HasPrefix(v.Note, "Finish your answer") })
	if v.NoteKind != assist.NoteFailed {
		t.Fatalf("note %q", v.Note)
	}
	n := c.v.count()
	c.g.typed("4", q+" 4") // the echo turn, at last
	if v := c.v.after(t, n, "echo turn", func(assist.View) bool { return true }); v.Ready {
		t.Fatalf("ready with an answer part typed:\n%s", textui.Menu(v))
	}
	c.g.typed("\b", q+" ") // erased: the question is the player's again
	c.v.until(t, "erased", func(v assist.View) bool { _, ok := item(v, assist.SectionHere, "autohaggle"); return ok })
	wantCommands(t, c.g)
}
