// Package scriptai drafts helper scripts with Claude, on the player's
// own API key: it implements assist.Writer.
//
// The model is told the scripts' API (assist.ScriptAPI) and the
// player's goal, nothing else: no game state and no game text, which
// another player could have written to steer it. Its script must parse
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

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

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

const maxTokens = 16000

const system = `You write helper scripts for a player of TW Kelvin, a turn-based TradeWars 2002 (v1.03d) game.
Write one complete script in Starlark that does what the player asks, using only the API below.
Reply with the script alone in a single ` + "```starlark" + ` code block, no other text.
Keep it short and readable: the player reads it before it runs. Comment anything not obvious.
Check each action's .ok and stop() with a clear note when something goes wrong.
Do what was asked and no more: automations remove tedium, they never choose strategy for the player.
Set meta "when" to where the script must start (at_command unless it needs a port, the StarDock or a planet).
Use asks for numbers the player may want to change (counts, sectors). Ask for a sector with "kind": "sector".
If the goal needs something the API can't do, write the nearest script that is safe and say what is missing in a comment.

`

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
	newChat func() chat
}

// New is a Writer on a player's key, drafting with the model they
// chose; one not in Models (or "") is the default. opts are for tests.
func New(apiKey, model string, opts ...option.RequestOption) *Writer {
	m, ok := Choice(model)
	if !ok {
		m, _ = Choice("")
	}
	opts = append([]option.RequestOption{option.WithAPIKey(apiKey), option.WithMaxRetries(1)}, opts...)
	c := anthropic.NewClient(opts...)
	return &Writer{newChat: func() chat { return &claude{client: c, model: m} }}
}

// maxRepairs is how many times a draft with problems goes back.
const maxRepairs = 2

const wholeScript = "\nReply with the whole script in one ```starlark block."

// Write writes a script: a new one for ask, or with history, the last
// script in it changed as ask says. A script Lint finds problems in
// goes back with them, up to maxRepairs times; one that still doesn't
// load is an error, other problems left are the exchange's Warnings.
func (w *Writer) Write(ctx context.Context, history []assist.Exchange, ask string) (assist.Exchange, error) {
	c := w.newChat()
	c.prime(turns(history))
	msg := "Goal: " + ask
	if len(history) > 0 {
		msg = "Change the script: " + ask + wholeScript
	}
	reply, err := c.say(ctx, msg)
	if err != nil {
		return assist.Exchange{}, err
	}
	src := extract(reply)
	problems := assist.Lint(src)
	for i := 0; i < maxRepairs && len(problems) > 0; i++ {
		// The model sees only its own script's problems.
		if reply, err = c.say(ctx, "That script has problems:\n- "+strings.Join(problems, "\n- ")+wholeScript); err != nil {
			return assist.Exchange{}, err
		}
		src = extract(reply)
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
		user := "Change the script: " + ex.Ask
		switch {
		case ex.Ask == "":
			user = "This is the script as it stands now (I may have edited it)."
		case i == 0:
			user = "Goal: " + ex.Ask
		}
		out = append(out, turn{user, "```starlark\n" + ex.Source + "```"})
	}
	return out
}

// extract is the code block of a reply, or the reply.
func extract(reply string) string {
	if _, rest, ok := strings.Cut(reply, "```"); ok {
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[nl+1:] // past the fence's language
		}
		code, _, _ := strings.Cut(rest, "```")
		return strings.TrimRight(code, " \n") + "\n"
	}
	return strings.TrimSpace(reply) + "\n"
}

// claude is a chat with the Messages API.
type claude struct {
	client anthropic.Client
	model  ModelChoice
	msgs   []anthropic.BetaMessageParam
}

func (c *claude) prime(turns []turn) {
	for _, t := range turns {
		c.msgs = append(c.msgs, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(t.user)),
			anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{
				Content: []anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(t.model)}}})
	}
}

func (c *claude) say(ctx context.Context, text string) (string, error) {
	c.msgs = append(c.msgs, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(text)))
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(c.model.ID),
		MaxTokens: maxTokens,
		System:    []anthropic.BetaTextBlockParam{{Text: system + assist.ScriptAPI}},
		Messages:  c.msgs,
	}
	if c.model.fallback {
		// A policy decline is re-run on a fallback model in the same call.
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}
	resp, err := c.client.Beta.Messages.New(ctx, params)
	if err != nil {
		return "", apiError(err)
	}
	if resp.StopReason == anthropic.BetaStopReasonRefusal {
		return "", errors.New("Claude declined to write it")
	}
	if resp.StopReason == anthropic.BetaStopReasonMaxTokens {
		return "", errors.New("the script ran too long")
	}
	// Kept whole (thinking blocks too) for a repair turn.
	c.msgs = append(c.msgs, resp.ToParam())
	var b strings.Builder
	for _, block := range resp.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String(), nil
}

// apiError says what went wrong in the player's words; never the key.
func apiError(err error) error {
	var apierr *anthropic.Error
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
