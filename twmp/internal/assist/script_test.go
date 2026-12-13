package assist_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mrdon/twvault/internal/events"
	"github.com/mrdon/twvault/twmp/internal/assist"
	"github.com/mrdon/twvault/twmp/internal/assist/textui"
)

// scriptStore is a player's scripts, in memory.
type scriptStore struct {
	mu    sync.Mutex
	list  []assist.StoredScript
	saved []string
	gate  chan struct{} // non-nil: Save waits for it
	// sessions are the conversations kept with scripts, by ID.
	sessions map[string][]assist.Exchange
}

func (s *scriptStore) Session(_ context.Context, id string) ([]assist.Exchange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.sessions[id]), nil
}

func (s *scriptStore) List(context.Context) ([]assist.StoredScript, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.list), nil
}

func (s *scriptStore) Save(_ context.Context, sc *assist.Script, id string, session []assist.Exchange) (string, error) {
	if s.gate != nil {
		<-s.gate
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessions == nil {
		s.sessions = map[string][]assist.Exchange{}
	}
	s.saved = append(s.saved, sc.Name)
	if i := slices.IndexFunc(s.list, func(x assist.StoredScript) bool { return x.ID == id }); i >= 0 {
		s.list[i].Source = sc.Source
		s.sessions[id] = session
		return id, nil
	}
	id = fmt.Sprintf("s%d", len(s.list)+1)
	s.list = append(s.list, assist.StoredScript{ID: id, Source: sc.Source})
	s.sessions[id] = session
	return id, nil
}

func scripts(src ...string) *scriptStore {
	s := &scriptStore{}
	for i, x := range src {
		s.list = append(s.list, assist.StoredScript{ID: fmt.Sprint(i + 1), Source: x})
	}
	return s
}

// playWith starts a call with options, ready in sector 1.
func playWith(t *testing.T, opts assist.Options, setup ...func(*fakeGame)) *call {
	return playStore(t, &memStore{}, opts, setup...)
}

// playStore is playWith keeping the notebook in store.
func playStore(t *testing.T, store *memStore, opts assist.Options, setup ...func(*fakeGame)) *call {
	g, link := newFakeGame(t)
	for _, f := range setup {
		f(g)
	}
	c := &call{g: g, v: &views{ch: make(chan struct{}, 1)}, in: make(chan assist.Input, 4), ended: make(chan error, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	t.Cleanup(cancel)
	go func() { c.ended <- assist.RunWith(ctx, link, store, c.v.show, c.in, opts) }()
	g.start()
	c.ready(t)
	c.quiet()
	g.forget() // the helper's I at the first prompt, as in play
	return c
}

func scriptItem(v assist.View, label string) (assist.Item, bool) {
	s, _ := textui.Section(v, assist.SectionScripts)
	for _, it := range s.Items {
		if it.Label == label {
			return it, true
		}
	}
	return assist.Item{}, false
}

const haul = `
meta = {"name": "Haul fuel", "asks": [{"id": "to", "prompt": "Sell at", "default": 3}]}

def main(answers):
    move(2)
    b = trade(buy = "fuel_ore")
    if not b.ok:
        stop("no buy: " + b.reason)
    status("bought %d" % b.trades[0].quantity)
    r = move(answers["to"])
    s = trade(sell = {"fuel_ore": "all"})
    return "Sold %d in %d, %d cr." % (s.trades[0].quantity, r.sector, credits())
`

// A script moves and trades through the helper's steps, with its asks'
// answers, and ends with the note main returns.
func TestScriptMovesAndTrades(t *testing.T) {
	c := playWith(t, assist.Options{Scripts: scripts(haul)})
	it, ok := scriptItem(c.ready(t), "Haul fuel")
	if !ok || len(it.Asks) != 2 || it.Asks[0].Default != "3" || it.Key == "" {
		t.Fatalf("item %+v:\n%s", it, textui.Menu(c.ready(t)))
	}
	v := c.runID(t, it.ID, "", "0")
	if v.Note != "Sold 20 in 3, 10400 cr." || v.NoteKind != assist.NoteDone {
		t.Fatalf("note %q (%s)", v.Note, v.NoteKind)
	}
	want := []string{`move {"sector":2}`, `trade {"buy":{"fuel_ore":"max"},"haggle":"exact","sell":{}}`,
		`move {"sector":3}`, `trade {"buy":{},"haggle":"exact","sell":{"fuel_ore":"all"}}`}
	if got := c.g.commands(); !slices.Equal(got, want) {
		t.Fatalf("sent %q", got)
	}
}

// A library call runs the built-in errand and returns how it ended.
func TestScriptLibraryCall(t *testing.T) {
	src := `
meta = {"name": "Go far"}
def main(a):
    r = goto(4)
    return "%s %s %d" % (r.ok, r.note, here())
`
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	v := c.runID(t, "script:1", "0")
	if v.Note != "True Arrived at 4. 4" {
		t.Fatalf("note %q", v.Note)
	}
}

// Esc ends a script at the next builtin, after the action under way.
func TestScriptStops(t *testing.T) {
	src := `
meta = {"name": "Pace"}
def main(a):
    while True:
        move(2)
        move(1)
`
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	gate := c.gate()
	c.in <- assist.Input{Run: "script:1", Answers: []string{"0"}}
	c.v.until(t, "running", func(v assist.View) bool { return v.Running != nil })
	c.in <- assist.Input{Stop: true}
	c.v.until(t, "stopping", func(v assist.View) bool { return v.Running != nil && v.Running.Stopping })
	close(gate)
	end := c.v.until(t, "stopped", func(v assist.View) bool { return v.Ready && v.Note != "" })
	if end.NoteKind != assist.NoteStopped || !strings.HasPrefix(end.Note, "Stopped Pace.") {
		t.Fatalf("note %q (%s)", end.Note, end.NoteKind)
	}
	if got := c.g.commands(); len(got) != 1 {
		t.Fatalf("sent after stopping: %q", got)
	}
}

// A script that only computes ends at its step budget.
func TestScriptStepBudget(t *testing.T) {
	src := `
meta = {"name": "Spin"}
def main(a):
    n = 0
    while True:
        n += 1
`
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	v := c.runID(t, "script:1", "0")
	if v.NoteKind != assist.NoteFailed || !strings.Contains(v.Note, "ran too long") {
		t.Fatalf("note %q", v.Note)
	}
}

// A script's error says the line.
func TestScriptError(t *testing.T) {
	src := "meta = {\"name\": \"Oops\"}\ndef main(a):\n    move(\"two\")\n"
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	v := c.runID(t, "script:1", "0")
	if v.Note != "Oops: line 3: move: for parameter n: got string, want int" {
		t.Fatalf("note %q", v.Note)
	}
}

// An at_port script shows only in a sector with a port; nothing
// travels there for it.
func TestScriptCondition(t *testing.T) {
	src := `
meta = {"name": "Sell here", "when": "at_port"}
def main(a):
    trade(sell = ["fuel_ore"])
`
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	if _, ok := scriptItem(c.ready(t), "Sell here"); ok {
		t.Fatal("offered at sector 1, which has no port")
	}
	if v := c.runID(t, "script:1", "0"); !strings.Contains(v.Note, "runs at a port") {
		t.Fatalf("note %q", v.Note)
	}
	c.run(t, "G", "2", "0")
	if _, ok := scriptItem(c.ready(t), "Sell here"); !ok {
		t.Fatalf("not offered at a port:\n%s", textui.Menu(c.ready(t)))
	}
}

// A script can land on the player's planet; there only on_planet
// scripts are offered, and one runs from the planet's prompt.
func TestScriptOnPlanet(t *testing.T) {
	lander := `
meta = {"name": "Land at Home"}
def main(a):
    goto(4)
    r = land()
    return "landed %s" % landed().name
`
	drop := `
meta = {"name": "Drop colonists", "when": "on_planet"}
def main(a):
    r = planet(leave = {"colonists": {"organics": "all"}})
    liftoff()
    return "left %d" % r.moved[0].count
`
	c := playWith(t, assist.Options{Scripts: scripts(lander, drop)}, func(g *fakeGame) { g.aboard = 7 })
	if _, ok := scriptItem(c.ready(t), "Drop colonists"); ok {
		t.Fatal("planet script offered in space")
	}
	n := c.quiet()
	c.in <- assist.Input{Run: "script:1", Answers: []string{"0"}}
	v := c.v.after(t, n, "landed", func(v assist.View) bool { return v.Note != "" && v.Running == nil })
	if v.Note != "landed Home" || !v.Ready {
		t.Fatalf("note %q ready %v", v.Note, v.Ready)
	}
	it, ok := scriptItem(v, "Drop colonists")
	if !ok || len(section(t, v, assist.SectionCommands)) != 0 {
		t.Fatalf("on the planet:\n%s", textui.Menu(v))
	}
	if v := c.runID(t, it.ID, "0"); v.Note != "left 7" {
		t.Fatalf("note %q", v.Note)
	}
}

// fakeWriter is the model, faked: no API calls in tests.
type fakeWriter struct{ src string }

func (w fakeWriter) Write(_ context.Context, _ []assist.Exchange, goal string, _ assist.TraderView) (assist.Exchange, error) {
	if goal == "fail" {
		return assist.Exchange{}, errors.New("the model said no")
	}
	return assist.Exchange{Ask: goal, Source: w.src}, nil
}

// Ask shows only with a writer (the player's key); its draft is shown
// before it can run, and can be run and saved.
func TestAskWritesADraft(t *testing.T) {
	c := playWith(t, assist.Options{Scripts: scripts()})
	if _, ok := textui.Pick(c.ready(t), "Y"); ok {
		t.Fatal("Ask offered without a key")
	}
	store := scripts()
	draft := "meta = {\"name\": \"Hop\"}\ndef main(a):\n    move(2)\n    return \"hopped\"\n"
	c = playWith(t, assist.Options{Scripts: store, Writer: fakeWriter{draft}})
	ask, ok := textui.Pick(c.ready(t), "Y")
	if !ok || ask.ID != "ask" {
		t.Fatalf("no Ask:\n%s", textui.Menu(c.ready(t)))
	}
	n := c.quiet()
	c.in <- assist.Input{Run: "ask", Answers: []string{"go to 2"}}
	v := c.v.after(t, n, "draft", func(v assist.View) bool { return v.Report != nil && v.Report.Title != "New script" })
	if !strings.HasPrefix(v.Report.Title, "Draft: Hop") || !slices.Contains(v.Report.Rows, "    move(2)") {
		t.Fatalf("report %+v", v.Report)
	}
	if len(c.g.commands()) != 0 {
		t.Fatal("a draft ran unseen")
	}
	if v := c.runID(t, "draft:run", "0"); v.Note != "hopped" {
		t.Fatalf("run: %q", v.Note)
	}
	if v := c.runID(t, "draft:save"); v.Note != "Saved Hop." {
		t.Fatalf("save: %q", v.Note)
	}
	if !slices.Equal(store.saved, []string{"Hop"}) {
		t.Fatalf("saved %q", store.saved)
	}
	if _, ok := scriptItem(c.ready(t), "Hop"); !ok {
		t.Fatal("the saved script is not listed")
	}
}

// Save pressed twice while the first save is under way keeps one copy.
func TestDraftSavedOnce(t *testing.T) {
	store := &scriptStore{gate: make(chan struct{})}
	draft := "meta = {\"name\": \"Hop\"}\ndef main(a):\n    move(2)\n"
	c := playWith(t, assist.Options{Scripts: store, Writer: fakeWriter{draft}})
	n := c.quiet()
	c.in <- assist.Input{Run: "ask", Answers: []string{"go to 2"}}
	c.v.after(t, n, "draft", func(v assist.View) bool { return v.Report != nil })
	n = c.quiet()
	c.in <- assist.Input{Run: "draft:save"}
	c.in <- assist.Input{Run: "draft:save"}
	c.v.after(t, n, "refused", func(v assist.View) bool { return v.Note == "Already saving it." })
	n = c.quiet()
	close(store.gate)
	c.v.after(t, n, "saved", func(v assist.View) bool { return v.Note == "Saved Hop." })
	if !slices.Equal(store.saved, []string{"Hop"}) {
		t.Fatalf("saved %q", store.saved)
	}
}

func TestParseScript(t *testing.T) {
	sc, err := assist.ParseScript(haul)
	if err != nil || sc.Name != "Haul fuel" || sc.When != assist.WhenCommand || len(sc.Asks) != 1 || !sc.Asks[0].Number || len(sc.Hash) != 64 {
		t.Fatalf("%+v %v", sc, err)
	}
	for src, want := range map[string]string{
		"def main(a):\n    pass\n":                                          "meta",
		"meta = {\"name\": \"x\"}\n":                                        "main",
		"meta = {\"name\": \"x\", \"when\": \"soon\"}\ndef main(a): pass\n": "when",
		"meta = {\"name\": \"x\" * 3}\ndef main(a): pass\n":                 "nothing computed",
		"meta = {\"name\": here()}\ndef main(a): pass\n":                    "nothing computed",
		"meta = {\"name\": \"x\"}\ndef main(a): mvoe(2)\n":                  "undefined: mvoe",
		"meta = {\"name\": \"x\"\n":                                         "Script error",
		"meta = {\"name\": \"x\"}\nfor i in []: pass\n":                     "Script error",
	} {
		if _, err := assist.ParseScript(src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", src, err, want)
		}
	}
}

// Reading a script runs none of it: a top level that would take all
// the server's memory reads in no time.
func TestParseScriptRunsNothing(t *testing.T) {
	src := "meta = {\"name\": \"Bomb\"}\nx = [0] * (1 << 40)\ndef main(a): pass\n"
	if sc, err := assist.ParseScript(src); err != nil || sc.Name != "Bomb" {
		t.Fatalf("%+v %v", sc, err)
	}
}

// Any script can be read, before or after it runs, here or not.
func TestReadAScript(t *testing.T) {
	src := "meta = {\"name\": \"Docked\", \"when\": \"at_stardock\"}\ndef main(a):\n    trade(sell = \"organics\")\n"
	c := playWith(t, assist.Options{Scripts: scripts(src)})
	s, _ := textui.Section(c.ready(t), assist.SectionReports)
	i := slices.IndexFunc(s.Items, func(it assist.Item) bool { return it.ID == "scriptsrc" })
	if i < 0 {
		t.Fatalf("no Scripts report: %+v", s.Items)
	}
	it := s.Items[i]
	if it.Label != "Scripts" || it.Key != "S" || len(it.Asks) != 1 || it.Asks[0].Choices[0] != "Docked" {
		t.Fatalf("item %+v", it)
	}
	v := c.runID(t, "scriptsrc", "docked")
	if v.Report == nil || v.Report.Title != "Script: Docked" || !slices.Contains(v.Report.Rows, `    trade(sell = "organics")`) {
		t.Fatalf("report %+v", v.Report)
	}
}

// New script sends the game nothing, so it is offered and runs away
// from the command prompt too, where errands don't.
func TestNewScriptAnywhere(t *testing.T) {
	draft := "meta = {\"name\": \"Hop\"}\ndef main(a):\n    move(2)\n"
	c := playWith(t, assist.Options{Scripts: scripts(), Writer: fakeWriter{draft}})
	c.ready(t)
	g := c.g
	g.mu.Lock()
	g.seq++
	seq := g.seq
	g.mu.Unlock()
	g.emit(map[string]any{"type": events.TypeTurn, "seq": seq, "prompt": map[string]any{"kind": events.PromptPortHaggle}})
	g.emit(map[string]any{"type": events.TypeTurnEnd, "seq": seq})
	v := c.v.until(t, "not ready", func(v assist.View) bool { return !v.Ready })
	ask, ok := scriptItem(v, "New script")
	if !ok || !ask.Anytime {
		t.Fatalf("no New script away from the command prompt: %+v", v.Sections)
	}
	if it, ok := textui.Pick(v, "X"); ok && it.Anytime {
		t.Fatal("Explore marked anytime")
	}
	n := c.quiet()
	c.in <- assist.Input{Run: "ask", Answers: []string{"go to 2"}}
	v = c.v.after(t, n, "draft", func(v assist.View) bool { return v.Report != nil && v.Report.Title != "New script" })
	if !strings.HasPrefix(v.Report.Title, "Draft: Hop") {
		t.Fatalf("report %+v", v.Report)
	}
	if len(g.commands()) != 0 {
		t.Fatal("writing a script sent the game something")
	}
}

// Reading one's own script offers Change, starting from it, and shows
// what was asked when it was written.
func TestReadOwnScriptOffersChange(t *testing.T) {
	src := "meta = {\"name\": \"Hop\"}\ndef main(a):\n    move(2)\n"
	store := scripts(src)
	store.sessions = map[string][]assist.Exchange{"1": {{Ask: "go to 2", Source: src}}}
	c := playWith(t, assist.Options{Scripts: store, Writer: fakeWriter{src}})
	c.ready(t)
	n := c.quiet()
	c.in <- assist.Input{Run: "scriptsrc", Answers: []string{"Hop"}}
	v := c.v.after(t, n, "asks read", func(v assist.View) bool {
		return v.Report != nil && len(v.Report.Rows) > 0 && v.Report.Rows[0] == "1. go to 2"
	})
	if !v.Report.Code || !slices.Equal(v.Report.Items, []string{"change"}) {
		t.Fatalf("report %+v", v.Report)
	}
	it, ok := itemByID(v, "change")
	if !ok || it.Asks[0].Default != "Hop" || !strings.Contains(it.More, "go to 2") {
		t.Fatalf("change %+v", it)
	}
}

// runsWriter is a writer that reads how the draft ran, as the model's
// last_runs does.
type runsWriter struct {
	src  string
	runs chan assist.KnownRuns
}

func (w runsWriter) Write(ctx context.Context, _ []assist.Exchange, goal string, v assist.TraderView) (assist.Exchange, error) {
	if r, err := v.LastRuns(ctx); err == nil {
		w.runs <- r
	}
	return assist.Exchange{Ask: goal, Source: w.src}, nil
}

// A draft's run ends back in its chat, with how it ended; asked for a
// change, the writer can read what the run did.
func TestDraftRunIsLogged(t *testing.T) {
	src := "meta = {\"name\": \"Hop\"}\ndef main(a):\n    status(\"going\")\n    move(2)\n    r = pair(9, 8)\n    return \"hop: \" + r.kind\n"
	w := runsWriter{src: src, runs: make(chan assist.KnownRuns, 2)}
	c := playWith(t, assist.Options{Scripts: scripts(), Writer: w})
	n := c.quiet()
	c.in <- assist.Input{Run: "ask", Answers: []string{"go to 2"}}
	c.v.after(t, n, "draft", func(v assist.View) bool { return v.Report != nil && strings.HasPrefix(v.Report.Title, "Draft:") })
	if r := <-w.runs; len(r.Runs) != 0 {
		t.Fatalf("runs before any: %+v", r)
	}
	v := c.runID(t, "draft:run", "0")
	if v.Note != "hop: failed" || v.Report == nil || !strings.HasPrefix(v.Report.Title, "Draft: Hop") {
		t.Fatalf("note %q, report %+v", v.Note, v.Report)
	}
	if last := v.Report.Chat[len(v.Report.Chat)-1]; last.From != "run" || last.Text != "hop: failed" {
		t.Fatalf("last chat line %+v", last)
	}
	n = c.quiet()
	c.in <- assist.Input{Run: "draft:change", Answers: []string{"it failed"}}
	r := <-w.runs
	if len(r.Runs) != 1 {
		t.Fatalf("runs %+v", r)
	}
	run := r.Runs[0]
	if run.Version != "latest" || run.Actions != 1 || len(run.Steps) != 2 || len(run.Status) != 1 ||
		run.Steps[0].Call != "move(2)" || !run.Steps[0].OK || run.Steps[1].Call != "pair(9, 8)" || run.Steps[1].OK {
		t.Fatalf("run %+v", run)
	}
	c.v.after(t, n, "changed", func(v assist.View) bool { return v.Report != nil && strings.HasPrefix(v.Report.Title, "Draft:") })
}
