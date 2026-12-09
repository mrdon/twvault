package scriptai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"github.com/mrdon/twvault/archives/guides"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// The help mode ("Ask about the game"): the model answers a question
// about playing 1.03d, briefly, from the period guides, which it
// searches and reads with two tools in a capped loop. It gets the
// question and nothing else: no game state (fog of war), so answers
// are general knowledge. Its sources are links built here, only to
// sections the tools showed it, never URLs the model writes.

// ErrNotGame is a question that isn't about playing 1.03d.
var ErrNotGame = errors.New("Ask about the game only answers questions about playing 1.03d")

const (
	// MaxQuestion is the longest question sent to the model.
	MaxQuestion = 500
	// MaxToolRounds is how many times one question's model may call
	// tools; the call after the last round must answer.
	MaxToolRounds = 3
	maxToolCalls  = 4    // a round's calls past this are refused
	searchHits    = 5    // sections a search returns
	maxRead       = 6000 // bytes of a section read_section returns
	maxSources    = 3
	maxLines      = 6
)

// Answerer answers game questions with one player's key: it implements
// assist.Answerer.
type Answerer struct {
	client anthropic.Client
	model  ModelChoice
	ix     *guides.Index
	used   func(tokens int)
}

// NewAnswerer is an Answerer on a player's key and chosen model (as
// New), searching ix. used, if not nil, is told each call's tokens.
func NewAnswerer(apiKey, model string, ix *guides.Index, used func(tokens int), opts ...option.RequestOption) *Answerer {
	m, ok := Choice(model)
	if !ok {
		m, _ = Choice("")
	}
	if used == nil {
		used = func(int) {}
	}
	opts = append([]option.RequestOption{option.WithAPIKey(apiKey), option.WithMaxRetries(1)}, opts...)
	return &Answerer{client: anthropic.NewClient(opts...), model: m, ix: ix, used: used}
}

// Answer answers q: up to MaxToolRounds rounds of tool calls, then the
// model's terse answer and the sections it cites.
func (a *Answerer) Answer(ctx context.Context, q string) (assist.GameAnswer, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > MaxQuestion {
		return assist.GameAnswer{}, fmt.Errorf("keep it under %d characters", MaxQuestion)
	}
	msgs := []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(questionMsg(q)))}
	shown := map[string]bool{} // "guide/section" the tools returned
	for round := 0; ; round++ {
		p := a.model.params(helpSystem(), msgs)
		p.Tools = helpTools
		p.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortMedium}
		last := round == MaxToolRounds
		if last {
			// Rounds used up: tools stay declared (the history uses
			// them) but the model must answer now.
			p.ToolChoice = anthropic.BetaToolChoiceUnionParam{OfNone: &anthropic.BetaToolChoiceNoneParam{}}
		}
		resp, err := a.client.Beta.Messages.New(ctx, p)
		if err != nil {
			return assist.GameAnswer{}, apiError(err)
		}
		a.used(tokens(resp))
		switch resp.StopReason {
		case anthropic.BetaStopReasonRefusal:
			return assist.GameAnswer{}, errors.New("Claude declined to answer")
		case anthropic.BetaStopReasonMaxTokens:
			return assist.GameAnswer{}, errors.New("the answer ran too long")
		}
		var text strings.Builder
		var calls []anthropic.BetaToolUseBlock
		for _, b := range resp.Content {
			switch b := b.AsAny().(type) {
			case anthropic.BetaTextBlock:
				text.WriteString(b.Text)
			case anthropic.BetaToolUseBlock:
				calls = append(calls, b)
			}
		}
		if resp.StopReason != anthropic.BetaStopReasonToolUse || len(calls) == 0 {
			return a.answer(text.String(), shown)
		}
		if last {
			return assist.GameAnswer{}, errors.New("Claude didn't answer")
		}
		// Kept whole (thinking blocks too), then every result in one
		// message.
		msgs = append(msgs, resp.ToParam())
		var results []anthropic.BetaContentBlockParamUnion
		for i, c := range calls {
			out, isErr := "Too many calls at once; make fewer.", true
			if i < maxToolCalls {
				out, isErr = a.run(c, shown)
			}
			results = append(results, anthropic.NewBetaToolResultBlock(c.ID, out, isErr))
		}
		msgs = append(msgs, anthropic.NewBetaUserMessage(results...))
	}
}

// run runs one tool call: its result, and whether it is an error.
func (a *Answerer) run(c anthropic.BetaToolUseBlock, shown map[string]bool) (string, bool) {
	raw, err := json.Marshal(c.Input)
	var in struct{ Query, Guide, Section string }
	if err == nil {
		err = json.Unmarshal(raw, &in)
	}
	if err != nil {
		return "Bad input.", true
	}
	switch c.Name {
	case toolSearch:
		if strings.TrimSpace(in.Query) == "" {
			return "Give a query.", true
		}
		hits := a.ix.Search(in.Query, searchHits)
		if len(hits) == 0 {
			return "No sections match.", false
		}
		var b strings.Builder
		b.WriteString("<search_results>\n")
		for _, h := range hits {
			shown[h.Guide+"/"+h.Section] = true
			fmt.Fprintf(&b, "guide=%s section=%s title=%q (%s): %s\n", h.Guide, h.Section, h.Title, h.GuideTitle, h.Snippet)
		}
		b.WriteString("</search_results>")
		return b.String(), false
	case toolRead:
		s, ok := a.ix.Section(in.Guide, in.Section)
		if !ok {
			return "No such section; use IDs search_guides returned.", true
		}
		shown[s.Guide+"/"+s.ID] = true
		text := s.Text
		if len(text) > maxRead {
			text = strings.ToValidUTF8(text[:maxRead], "") + "\n[cut]"
		}
		return fmt.Sprintf("<guide_text guide=%s section=%s title=%q>\n%s\n</guide_text>", s.Guide, s.ID, s.Title, text), false
	}
	return "No such tool.", true
}

// answer is the model's reply as the player sees it: its lines, and
// links for the sources it names that the tools showed it.
func (a *Answerer) answer(reply string, shown map[string]bool) (assist.GameAnswer, error) {
	if strings.Contains(reply, notGame) {
		return assist.GameAnswer{}, ErrNotGame
	}
	var ans assist.GameAnswer
	for _, line := range strings.Split(reply, "\n") {
		line = strings.TrimSpace(line)
		if rest, ok := cutPrefixFold(line, "Sources:"); ok {
			ans.Sources = a.sources(rest, shown)
			continue
		}
		if line != "" && len(ans.Lines) < maxLines {
			ans.Lines = append(ans.Lines, line)
		}
	}
	if len(ans.Lines) == 0 {
		return assist.GameAnswer{}, errors.New("Claude gave no answer")
	}
	return ans, nil
}

// sources are links for "guide/section" IDs, each once, only ones the
// tools returned this question.
func (a *Answerer) sources(list string, shown map[string]bool) []assist.SourceLink {
	var out []assist.SourceLink
	seen := map[string]bool{}
	for _, ref := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		ref = strings.Trim(ref, ".`'\"")
		if seen[ref] || !shown[ref] || len(out) == maxSources {
			continue
		}
		seen[ref] = true
		guide, id, _ := strings.Cut(ref, "/")
		s, ok := a.ix.Section(guide, id)
		if !ok {
			continue
		}
		out = append(out, assist.SourceLink{Label: a.ix.GuideTitle(guide) + ", " + s.Title, URL: s.URL()})
	}
	return out
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}
	return "", false
}
