// Package scriptai is the helper's Claude, on the player's own API
// key: it drafts helper scripts (Writer, assist.Writer) and answers
// questions about the game from the period guides (Answerer, help.go).
//
// The model is told the scripts' API (assist.ScriptAPI) and the
// player's goal; in a game it may also read the player's own trader
// data (trader_tools.go, fog of war). Never game text, which another
// player could have written to steer it. Its script must parse
// and lint clean (assist.Lint; up to two repairs are asked for), and the helper shows it to the
// player before it can run. A script's conversation (the player's asks
// and each version, never game text) goes with each follow-up, so the
// model changes the script instead of starting over.
package scriptai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Model drafts the scripts unless the player chose another of Models.
const Model = "claude-sonnet-5-5"

// A ModelChoice is a model a player may choose to draft their scripts.
type ModelChoice struct {
	ID, Name string
	// fallback: a policy decline is re-run on another model in the same
	// call. Haiku has no server-side fallback (a fallbacks list 400s).
	fallback bool
}

// Models are the choices, cheapest first. Each runs with the API's
// default thinking (adaptive) and effort: none of them accepts thinking
// turned off, so the request sets neither.
var Models = []ModelChoice{
	{ID: "claude-haiku-5-5", Name: "Haiku 5.5 (cheapest)"},
	{ID: "claude-sonnet-5-5", Name: "Sonnet 5.5 (default)", fallback: true},
	{ID: "claude-opus-5-5", Name: "Opus 5.5 (most capable)", fallback: true},
}

// Choice is the model with id, and whether it's one of Models; "" is
// the default.
func Choice(id string) (ModelChoice, bool) {
	if id == "" {
		id = Model
	}
	for _, m := range Models {
		if m.ID == id {
			return m, true
		}
	}
	return ModelChoice{}, false
}

// MaxTokens caps each reply: room for adaptive thinking and a script
// the player can read, not for long essays.
const MaxTokens = 8192

// MaxAsk is the longest goal or change sent to the model.
const MaxAsk = 2000

// ErrNotScript is a request that isn't for a script, or a reply that
// isn't one.
var ErrNotScript = errors.New("Ask only writes scripts")

// chat is a conversation with the model: prime starts it with turns
// already had, and say adds the player's side, runs the model's tool
// calls (write_script through write) and returns its closing text.
type chat interface {
	prime(turns []turn)
	say(ctx context.Context, text string, write func(input json.RawMessage) (string, bool)) (string, error)
}

// turn is one earlier exchange, as the model sees it: what the player
// said and what it replied.
type turn struct{ user, model string }

// Writer drafts scripts with one player's key.
type Writer struct {
	// newChat starts a conversation; view, if not nil, is the player's
	// own data in a game, for the first reply's tool phase.
	newChat func(ctx context.Context, view assist.TraderView) chat
}

// New is a Writer on a player's key, drafting with the model they
// chose; one not in Models (or "") is the default. used, if not nil,
// is told the tokens each call took (input, cached and output), for
// the daily limits. opts are for tests.
func New(apiKey, model string, used func(tokens int), opts ...Option) *Writer {
	m, ok := Choice(model)
	if !ok {
		m, _ = Choice("")
	}
	if used == nil {
		used = func(int) {}
	}
	c := newClient(apiKey, opts)
	return &Writer{newChat: func(ctx context.Context, view assist.TraderView) chat {
		// Rounds for the trader tools, then a write_script and its
		// repairs.
		cl := &claude{client: c, model: m, used: used, system: systemBlocks(view != nil),
			tools: []tool{writeTool}, rounds: maxRepairs + 1}
		if view != nil {
			cl.tools, cl.rounds = append(slices.Clone(traderTools), writeTool), MaxToolRounds+maxRepairs+1
			cl.trader = func(c contentBlock) (string, bool) { return runTrader(ctx, view, c) }
		}
		return cl
	}}
}

// Write writes a script: a new one for ask, or with history, the last
// script in it changed as ask says. The model hands it over with
// write_script (write_tool.go), fixing what the checks find; one that
// still doesn't load is an error, other problems left are the
// exchange's Warnings. No script handed over (the refusal marker, or
// prose) is ErrNotScript. What the model says with it is the Reply.
//
// view, if not nil, is the player's own data in a game: the model may
// read it with the trader tools first (to pick defaults); the script
// still reads live state when it runs. Each tool call is told to
// ctx's assist.WithProgress.
func (w *Writer) Write(ctx context.Context, history []assist.Exchange, ask string, view assist.TraderView) (assist.Exchange, error) {
	if len(ask) > MaxAsk {
		return assist.Exchange{}, fmt.Errorf("keep it under %d characters", MaxAsk)
	}
	c := w.newChat(ctx, view)
	c.prime(turns(history))
	msg := goal(ask)
	if len(history) > 0 {
		msg = change(ask)
	}
	assist.Progress(ctx, "Thinking…")
	var d drafting
	reply, err := c.say(ctx, msg, func(input json.RawMessage) (string, bool) {
		assist.Progress(ctx, "Writing the script…")
		out, isErr := d.write(input)
		if isErr && d.tries <= maxRepairs {
			assist.Progress(ctx, "Fixing "+plural(d.found, "problem")+"…")
		}
		return out, isErr
	})
	switch {
	case err != nil:
		return assist.Exchange{}, err
	case d.src == "" && d.loadErr != nil:
		return assist.Exchange{}, fmt.Errorf("the script it wrote doesn't load (%v)", d.loadErr)
	case d.src == "":
		return assist.Exchange{}, ErrNotScript
	}
	return assist.Exchange{Ask: ask, Reply: prose(reply), Source: d.src, Warnings: d.problems, At: time.Now()}, nil
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// turns is a script's conversation as the model's: each ask, then the
// script it led to.
func turns(history []assist.Exchange) []turn {
	var out []turn
	for i, ex := range history {
		user := change(ex.Ask)
		switch {
		case ex.Ask == "":
			user = "This is the script as it stands now (I may have edited it)."
		case i == 0:
			user = goal(ex.Ask)
		}
		// As text: what it said, then the script it handed over (the
		// history's write_script calls aren't replayed as calls).
		said := ""
		if ex.Reply != "" {
			said = ex.Reply + "\n\n"
		}
		out = append(out, turn{user, said + "(Handed over with write_script:)\n```starlark\n" + ex.Source + "```"})
	}
	return out
}

// maxProse caps what the model says to the player: the rules ask for a
// sentence or two, and the chat has no room for more.
const maxProse = 400

// prose is what a reply says, on one line, before any code it echoed,
// cut to maxProse.
func prose(reply string) string {
	before, _, _ := strings.Cut(reply, "```")
	s := strings.Join(strings.Fields(before), " ")
	if r := []rune(s); len(r) > maxProse {
		s = strings.TrimSpace(string(r[:maxProse])) + "…"
	}
	return s
}

// claude is a chat with the Messages API. With tools (a game's trader
// tools), the next say may run up to rounds rounds of tool calls
// before its reply; later says have none left.
type claude struct {
	client *client
	model  ModelChoice
	used   func(tokens int)
	msgs   []message
	system []textBlock
	tools  []tool
	rounds int
	trader func(contentBlock) (string, bool) // nil with no game
}

func (c *claude) prime(turns []turn) {
	for _, t := range turns {
		c.msgs = append(c.msgs, userText(t.user), message{Role: "assistant", Content: []any{newText(t.model)}})
	}
}

func (c *claude) say(ctx context.Context, text string, write func(json.RawMessage) (string, bool)) (string, error) {
	c.msgs = append(c.msgs, userText(text))
	run := func(b contentBlock) (string, bool) {
		if b.Name == toolWrite {
			return write(b.Input)
		}
		if c.trader == nil {
			return "No such tool.", true
		}
		assist.Progress(ctx, traderNote(b.Name))
		return c.trader(b)
	}
	t := turnReq{system: c.system, tools: c.tools, rounds: c.rounds, run: run}
	c.rounds = 0
	resp, err := converse(ctx, c.client, c.model, t, &c.msgs, c.used)
	if err != nil {
		return "", err
	}
	if resp.StopReason == "refusal" {
		return "", errors.New("Claude declined to write it")
	}
	if resp.StopReason == "max_tokens" {
		return "", errors.New("the script ran too long")
	}
	c.msgs = append(c.msgs, resp.param())
	return resp.text(), nil
}

// params is a request to the model with the given system blocks.
func (m ModelChoice) params(system []textBlock, msgs []message) *request {
	p := &request{
		Model:     m.ID,
		MaxTokens: MaxTokens,
		System:    system,
		Messages:  msgs,
	}
	if m.fallback {
		// A policy decline is re-run on a fallback model in the same
		// call; "default" routes by the decline's category.
		p.betas = []string{fallbackBeta}
		p.Fallbacks = "default"
	}
	return p
}

// apiError says what went wrong in the player's words; never the key.
func apiError(err error) error {
	var apierr *APIError
	if errors.As(err, &apierr) {
		switch apierr.StatusCode {
		case 401, 403:
			return errors.New("Claude refused the API key; check it on your account page")
		case 429:
			return errors.New("Claude is rate limiting your key; try again in a minute")
		case 400:
			return errors.New("Claude rejected the request")
		}
		if apierr.StatusCode >= 500 {
			return errors.New("Claude is unavailable; try again later")
		}
		return fmt.Errorf("Claude answered %d", apierr.StatusCode)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New("Claude took too long")
	}
	return errors.New("couldn't reach Claude")
}
