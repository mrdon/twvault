package bridge

import (
	"context"
	_ "embed"
	"encoding/json"
	"strings"

	"github.com/mrdon/twvault/internal/log"
	"github.com/mrdon/twvault/twmp/internal/scriptai"
)

// The session answerer: the classifier only sorts an utterance; a
// question goes here with the session's history (what was said, how it
// was read, plans drafted, how runs ended), the way a plan goes to the
// script writer. A question about the game's rules or universe rather
// than this session is handed back (Defer) for Kelvin's own answerer,
// which reads the guides and the player's notebook.

// Limits on what the browser sends.
const (
	MaxLog      = 40   // lines of the session's history
	maxLogW     = 600  // characters in one of them
	maxState    = 1500 // characters of the ship's state
	maxQuestion = 500
	maxAnswerW  = 1200 // characters of the answer
	maxAnswerTk = 700
)

// Asking is a question and what the answerer may read (the request).
type Asking struct {
	Question string   `json:"question"`
	Log      []string `json:"log"`
	State    string   `json:"state"`
}

// Reply is the answer, or Defer for Kelvin's answerer (the response).
type Reply struct {
	Answer string `json:"answer,omitempty"`
	Defer  bool   `json:"defer,omitempty"`
}

//go:embed prompts/system_answer.md
var answerSystem string

var answerTool = scriptai.ToolSpec{
	Name:        "reply",
	Description: "Answer the player's question, or hand it on.",
	Properties: map[string]any{
		"defer": map[string]any{"type": "boolean",
			"description": "true when the question is about the game's rules, how to play, or the universe (ports, sectors, prices) rather than this session: the game's own answerer takes it."},
		"answer": map[string]any{"type": "string",
			"description": "when not deferring: the answer, plain words, at most four short sentences."},
	},
	Required: []string{"defer"},
}

// Answer answers a on the player's key. It never fails: a problem is
// an answer saying so.
func (hr *Hearer) Answer(ctx context.Context, a Asking) Reply {
	a.Question = cut(strings.Join(strings.Fields(a.Question), " "), maxQuestion)
	if a.Question == "" {
		return Reply{Answer: "I didn't catch a question."}
	}
	if len(a.Log) > MaxLog {
		a.Log = a.Log[len(a.Log)-MaxLog:]
	}
	for i, l := range a.Log {
		a.Log[i] = cut(l, maxLogW)
	}
	a.State = cut(a.State, maxState)
	raw, err := scriptai.CallTool(ctx, hr.key, Model, answerSystem, askingMessage(a), answerTool, maxAnswerTk, hr.used, hr.opts...)
	if err != nil {
		log.Warn("twmp: bridge answer", "err", err)
		return Reply{Answer: "I couldn't answer that: " + err.Error()}
	}
	var r Reply
	if err := json.Unmarshal(raw, &r); err != nil {
		return Reply{Answer: "I couldn't answer that."}
	}
	if r.Defer {
		return Reply{Defer: true}
	}
	r.Answer = cut(r.Answer, maxAnswerW)
	if r.Answer == "" {
		return Reply{Defer: true}
	}
	return r
}

// askingMessage is the history, state and question as data in tags:
// the history holds game text other players wrote.
func askingMessage(a Asking) string {
	var b strings.Builder
	b.WriteString("<session>\n")
	for _, l := range a.Log {
		b.WriteString(strings.NewReplacer("<", "‹", ">", "›").Replace(l))
		b.WriteString("\n")
	}
	b.WriteString("</session>\n<ship>\n")
	b.WriteString(strings.NewReplacer("<", "‹", ">", "›").Replace(a.State))
	b.WriteString("\n</ship>\n<question>\n")
	b.WriteString(strings.NewReplacer("<", "‹", ">", "›").Replace(a.Question))
	b.WriteString("\n</question>")
	return b.String()
}
