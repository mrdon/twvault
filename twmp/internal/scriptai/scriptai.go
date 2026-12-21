// Package scriptai is the helper's Claude, on the player's own API
// key: it drafts helper scripts (Writer, assist.Writer) and answers
// questions about the game from the period guides (Answerer, help.go).
//
// The model is told the scripts' API (assist.ScriptAPI) and the
// player's goal; in a game it may also read the player's own trader
// data (trader_tools.go, fog of war). Never game text, which another
// player could have written to steer it. Its script must parse
// and lint clean (assist.Lint; up to two repairs are asked for), and the helper shows it to the
// player before it can run. A follow-up carries the script's
// conversation (the player's asks and the model's replies, never game
// text) and the script as it stands, so the model changes it instead
// of starting over.
package scriptai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mrdon/twvault/internal/log"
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

// MaxTokens caps each reply: room for adaptive thinking and a whole
// script (a cut-off reply is wasted, so not tight); the rules keep the
// rest short.
const MaxTokens = 16000

// writeEffort and answerEffort are the thinking each takes. Not low
// for answers: tried live, low skipped the guides and answered from
// the background facts alone.
const (
	writeEffort  = "medium"
	answerEffort = "medium"
)

// MaxAsk is the longest goal or change sent to the model.
const MaxAsk = 2000

// ErrNotScript is a request that isn't for a script, or a reply that
// isn't one.
var ErrNotScript = errors.New("Ask only writes scripts")

// CantError is a script the model can't write with the API: Why says
// what can't be automated, in its words, shown to the player.
type CantError struct{ Why string }

func (e CantError) Error() string { return e.Why }

// cantSay is what a CANT_SCRIPT reply says, if reply is one: only the
// text after the marker, as prose, so nothing else the model wrote
// reaches the player.
func cantSay(reply string) (string, bool) {
	s := strings.TrimSpace(strings.Trim(strings.TrimSpace(reply), "`"))
	rest, ok := strings.CutPrefix(s, cantScript)
	if !ok {
		return "", false
	}
	why := prose(rest)
	return why, why != ""
}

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
			cl.tools, cl.rounds = append(slices.Clone(traderTools), runsTool, writeTool), MaxToolRounds+maxRepairs+1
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
// prose) is ErrNotScript. The call's summary is the Reply; once a
// script is shown the model isn't called again to sign off.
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
		msg = current(history[len(history)-1].Source) + "\n\n" + change(ask)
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
		if why, ok := cantSay(reply); ok {
			return assist.Exchange{}, CantError{why}
		}
		return assist.Exchange{}, ErrNotScript
	}
	said := d.summary
	if said == "" {
		said = reply
	}
	log.Debug("twmp: script written", "ask", ask, "reply", prose(said), "warnings", d.problems, "source", d.src)
	return assist.Exchange{Ask: ask, Reply: prose(said), Source: d.src, Warnings: d.problems, At: time.Now()}, nil
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// turns is a script's conversation as the model's: each ask, then what
// it said. Scripts aren't replayed (the current one goes with the next
// ask, as data: current), nor are the player's own edits, which the
// model never said.
func turns(history []assist.Exchange) []turn {
	var out []turn
	for _, ex := range history {
		if ex.Ask == "" {
			continue
		}
		user := change(ex.Ask)
		if len(out) == 0 {
			user = goal(ex.Ask)
		}
		said := ex.Reply
		if said == "" {
			said = "Written."
		}
		out = append(out, turn{user, said})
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

// claude is a chat with the Messages API. The next say may run up to
// rounds rounds of tool calls (write_script, and a game's trader tools)
// before its reply; later says have none left. A say ends when
// write_script is answered without an error: the script was shown.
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
	shown := false
	run := func(b contentBlock) (string, bool) {
		if b.Name == toolWrite {
			out, isErr := write(b.Input)
			shown = shown || !isErr
			return out, isErr
		}
		if c.trader == nil {
			return "No such tool.", true
		}
		assist.Progress(ctx, traderNote(b.Name))
		return c.trader(b)
	}
	t := turnReq{system: c.system, tools: c.tools, effort: writeEffort, rounds: c.rounds, run: run,
		done: func() bool { return shown }}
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
	if !shown {
		c.msgs = append(c.msgs, resp.param())
	}
	return resp.text(), nil
}

// params is a request to the model with the given system blocks.
func (m ModelChoice) params(system []textBlock, msgs []message) *request {
	p := &request{
		Model:        m.ID,
		MaxTokens:    MaxTokens,
		System:       system,
		Messages:     msgs,
		CacheControl: ephemeral,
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
		log.Warn("twmp: Claude API error", "status", apierr.StatusCode, "type", apierr.Type,
			"request_id", apierr.RequestID, "message", apierr.Message)
		switch apierr.StatusCode {
		case 401, 403:
			return errors.New("Claude refused the API key; check it on your account page")
		case 429:
			return errors.New("Claude is rate limiting your key; try again in a minute")
		case 400:
			// Its message says why (a key's spend limit, a model the
			// key can't use); it never holds the key.
			if apierr.Message != "" {
				return fmt.Errorf("Claude rejected the request: %s", apierr.Message)
			}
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
