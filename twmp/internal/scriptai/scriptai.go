// Package scriptai drafts helper scripts with Claude, on the player's
// own API key: it implements assist.Writer.
//
// The model is told the scripts' API (assist.ScriptAPI) and the
// player's goal, nothing else: no game state and no game text, which
// another player could have written to steer it. Its script must parse
// (one repair is asked for if not), and the helper shows it to the
// player before it can run.
package scriptai

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/mrdon/twvault/twmp/internal/assist"
)

// Model drafts the scripts.
const Model = "claude-sonnet-5-5"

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

// chat is a conversation with the model: each say adds the player's
// side and returns the model's text.
type chat interface {
	say(ctx context.Context, text string) (string, error)
}

// Writer drafts scripts with one player's key.
type Writer struct {
	newChat func() chat
}

// New is a Writer on a player's key.
func New(apiKey string) *Writer {
	c := anthropic.NewClient(option.WithAPIKey(apiKey), option.WithMaxRetries(1))
	return &Writer{newChat: func() chat { return &claude{client: c} }}
}

// Write drafts a script for goal.
func (w *Writer) Write(ctx context.Context, goal string) (string, error) {
	c := w.newChat()
	reply, err := c.say(ctx, "Goal: "+goal)
	if err != nil {
		return "", err
	}
	src := extract(reply)
	if _, perr := assist.ParseScript(src); perr != nil {
		// One repair: the model sees only its own script's error.
		if reply, err = c.say(ctx, "That script doesn't load: "+perr.Error()+
			"\nReply with the whole corrected script in one ```starlark block."); err != nil {
			return "", err
		}
		src = extract(reply)
		if _, perr := assist.ParseScript(src); perr != nil {
			return "", fmt.Errorf("the script it wrote doesn't load (%v)", perr)
		}
	}
	return src, nil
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
	msgs   []anthropic.BetaMessageParam
}

func (c *claude) say(ctx context.Context, text string) (string, error) {
	c.msgs = append(c.msgs, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(text)))
	resp, err := c.client.Beta.Messages.New(ctx, anthropic.BetaMessageNewParams{
		Model:     Model,
		MaxTokens: maxTokens,
		System:    []anthropic.BetaTextBlockParam{{Text: system + assist.ScriptAPI}},
		Messages:  c.msgs,
		// A policy decline is re-run on a fallback model in the same call.
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
	})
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
