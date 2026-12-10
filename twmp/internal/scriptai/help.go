package scriptai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mrdon/twvault/archives/guides"
	"github.com/mrdon/twvault/twmp/internal/assist"
)

// The help mode ("Ask about the game"): the model answers a question
// about playing 1.03d, briefly, from the period guides, which it
// searches and reads with two tools in a capped loop. In a game it may
// also read the player's own trader data (trader_tools.go: fog of war,
// only what the player was shown); with none (the scripts page) it
// knows nothing of their game. Its sources are links built here, only
// to sections the tools showed it, never URLs the model writes.

// ErrNotGame is a question that isn't about playing 1.03d.
var ErrNotGame = errors.New("Ask about the game only answers questions about playing 1.03d")

const (
	// MaxQuestion is the longest question sent to the model.
	MaxQuestion = 500
	searchHits  = 5    // sections a search returns
	maxRead     = 6000 // bytes of a section read_section returns
	maxSources  = 3
	maxLines    = 6
)

// Answerer answers game questions with one player's key: it implements
// assist.Answerer.
type Answerer struct {
	client *client
	model  ModelChoice
	ix     *guides.Index
	used   func(tokens int)
}

// NewAnswerer is an Answerer on a player's key and chosen model (as
// New), searching ix. used, if not nil, is told each call's tokens.
func NewAnswerer(apiKey, model string, ix *guides.Index, used func(tokens int), opts ...Option) *Answerer {
	m, ok := Choice(model)
	if !ok {
		m, _ = Choice("")
	}
	if used == nil {
		used = func(int) {}
	}
	return &Answerer{client: newClient(apiKey, opts), model: m, ix: ix, used: used}
}

// Answer answers q: up to MaxToolRounds rounds of tool calls, then the
// model's terse answer and the sections it cites. view, if not nil, is
// the player's own data in a game.
func (a *Answerer) Answer(ctx context.Context, q string, view assist.TraderView) (assist.GameAnswer, error) {
	q = strings.TrimSpace(q)
	if q == "" || len(q) > MaxQuestion {
		return assist.GameAnswer{}, fmt.Errorf("keep it under %d characters", MaxQuestion)
	}
	msgs := []message{userText(questionMsg(q))}
	shown := map[string]bool{} // "guide/section" the tools returned
	t := turnReq{system: helpSystem(view != nil), tools: helpTools, effort: answerEffort, rounds: MaxToolRounds,
		run: func(c contentBlock) (string, bool) {
			if isTraderTool(c.Name) && view != nil {
				return runTrader(ctx, view, c)
			}
			return a.run(c, shown)
		}}
	if view != nil {
		t.tools = append(slices.Clone(helpTools), traderTools...)
	}
	resp, err := converse(ctx, a.client, a.model, t, &msgs, a.used)
	if err != nil {
		return assist.GameAnswer{}, err
	}
	switch resp.StopReason {
	case "refusal":
		return assist.GameAnswer{}, errors.New("Claude declined to answer")
	case "max_tokens":
		return assist.GameAnswer{}, errors.New("the answer ran too long")
	}
	return a.answer(resp.text(), shown)
}

// run runs one guide tool call: its result, and whether it is an error.
func (a *Answerer) run(c contentBlock, shown map[string]bool) (string, bool) {
	var in struct{ Query, Guide, Section string }
	if err := json.Unmarshal(c.Input, &in); err != nil {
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
