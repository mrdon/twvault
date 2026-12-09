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
	"errors"
	"fmt"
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
// already had, and each say adds the player's side and returns the
// model's text.
type chat interface {
	prime(turns []turn)
	say(ctx context.Context, text string) (string, error)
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
		cl := &claude{client: c, model: m, used: used, system: systemBlocks(view != nil)}
		if view != nil {
			// Only the first reply may call tools (rounds); repairs
			// keep them declared, as the history uses them.
			cl.tools, cl.rounds = traderTools, MaxToolRounds
			cl.run = func(c contentBlock) (string, bool) { return runTrader(ctx, view, c) }
		}
		return cl
	}}
}

// maxRepairs is how many times a draft with problems goes back.
const maxRepairs = 2

const wholeScript = "\nReply with the whole script in one ```starlark block."

// Write writes a script: a new one for ask, or with history, the last
// script in it changed as ask says. A script Lint finds problems in
// goes back with them, up to maxRepairs times; one that still doesn't
// load is an error, other problems left are the exchange's Warnings.
// A reply with no code block (the refusal marker, or prose) is
// ErrNotScript and isn't repaired or shown.
//
// view, if not nil, is the player's own data in a game: the model may
// read it with the trader tools before its first reply (to pick
// defaults); the script still reads live state when it runs.
func (w *Writer) Write(ctx context.Context, history []assist.Exchange, ask string, view assist.TraderView) (assist.Exchange, error) {
	if len(ask) > MaxAsk {
		return assist.Exchange{}, fmt.Errorf("keep it under %d characters", MaxAsk)
	}
	c := w.newChat(ctx, view)
	c.prime(turns(history))
	msg := goal(ask)
	if len(history) > 0 {
		msg = change(ask) + wholeScript
	}
	reply, err := c.say(ctx, msg)
	if err != nil {
		return assist.Exchange{}, err
	}
	src, ok := extract(reply)
	if !ok {
		return assist.Exchange{}, ErrNotScript
	}
	problems := assist.Lint(src)
	for i := 0; i < maxRepairs && len(problems) > 0; i++ {
		// The model sees only its own script's problems.
		if reply, err = c.say(ctx, "That script has problems:\n- "+strings.Join(problems, "\n- ")+wholeScript); err != nil {
			return assist.Exchange{}, err
		}
		if src, ok = extract(reply); !ok {
			return assist.Exchange{}, ErrNotScript
		}
		problems = assist.Lint(src)
	}
	if _, err := assist.ParseScript(src); err != nil {
		return assist.Exchange{}, fmt.Errorf("the script it wrote doesn't load (%v)", err)
	}
	return assist.Exchange{Ask: ask, Source: src, Warnings: problems, At: time.Now()}, nil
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
		out = append(out, turn{user, "```starlark\n" + ex.Source + "```"})
	}
	return out
}

// extract is the code block of a reply; false with none, or with the
// refusal marker in it.
func extract(reply string) (string, bool) {
	_, rest, ok := strings.Cut(reply, "```")
	if !ok {
		return "", false
	}
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[nl+1:] // past the fence's language
	}
	code, _, _ := strings.Cut(rest, "```")
	if strings.TrimSpace(code) == notScript {
		return "", false
	}
	return strings.TrimRight(code, " \n") + "\n", true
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
	run    func(contentBlock) (string, bool)
}

func (c *claude) prime(turns []turn) {
	for _, t := range turns {
		c.msgs = append(c.msgs, userText(t.user), message{Role: "assistant", Content: []any{newText(t.model)}})
	}
}

func (c *claude) say(ctx context.Context, text string) (string, error) {
	c.msgs = append(c.msgs, userText(text))
	t := turnReq{system: c.system, tools: c.tools, rounds: c.rounds, run: c.run}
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
	// Kept whole (thinking blocks too) for a repair turn.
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
