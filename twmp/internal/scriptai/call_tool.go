package scriptai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// CallTool is for callers outside this package that need one quick,
// structured answer from the model (internal/bridge's classifier), so
// they share this client (its retries, headers and error wording)
// instead of a second one.

// ToolSpec is the one tool a CallTool must answer with: its input
// schema's properties and required fields, as JSON Schema.
type ToolSpec struct {
	Name, Description string
	Properties        map[string]any
	Required          []string
}

// CallTool sends system and user to model (one of Models) on apiKey
// and returns the input of its call to t. The tool is forced, so the
// model answers at once without thinking first: that suits Haiku and
// a small decision; Sonnet 5.5 and Opus 5.5 refuse a forced tool. One
// request, no history, effort low, replies capped at maxTokens. used,
// if not nil, is told its tokens. Errors are in the player's words,
// as Write's.
func CallTool(ctx context.Context, apiKey, model, system, user string, t ToolSpec, maxTokens int,
	used func(tokens int), opts ...Option) (json.RawMessage, error) {
	m, ok := Choice(model)
	if !ok {
		return nil, fmt.Errorf("no such model %q", model)
	}
	// The system prompt is the same on every call, so it is cached: the
	// classifier runs on everything said, and a cached prefix is read,
	// not processed again.
	p := m.params([]textBlock{{Text: system, Type: "text", CacheControl: ephemeral}}, []message{userText(user)})
	p.MaxTokens = maxTokens
	p.OutputConfig = &outputConfig{Effort: "low"}
	p.Tools = []tool{{Name: t.Name, Description: t.Description,
		InputSchema: inputSchema{Type: "object", Properties: t.Properties, Required: t.Required}}}
	p.ToolChoice = &toolChoice{Type: "tool", Name: t.Name}
	resp, err := newClient(apiKey, opts).create(ctx, p)
	if err != nil {
		return nil, apiError(err)
	}
	if used != nil {
		used(resp.tokens())
	}
	if resp.StopReason == "refusal" {
		return nil, errors.New("Claude declined to answer")
	}
	for _, b := range resp.blocks() {
		if b.Type == "tool_use" && b.Name == t.Name {
			return b.Input, nil
		}
	}
	return nil, errors.New("Claude didn't answer")
}
