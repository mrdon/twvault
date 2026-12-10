package scriptai

import (
	"context"
	"errors"
)

const (
	// MaxToolRounds is how many times one question's or draft's model
	// may call tools; the call after the last round must reply.
	MaxToolRounds = 4
	maxToolCalls  = 4 // a round's calls past this are refused
)

// turnReq is one model turn: the request's fixed parts, and how its
// tool calls run.
type turnReq struct {
	system []textBlock
	tools  []tool
	effort string
	// rounds is how many rounds of tool calls it may make; with none
	// left the tools stay declared (the history may use them) but the
	// model must reply.
	rounds int
	run    func(c contentBlock) (out string, isErr bool)
	// done, if not nil, ends the turn after a round of calls: that
	// round's response is returned, its results not sent.
	done func() bool
}

// converse sends msgs and runs the model's tool calls, a round at a
// time, until it replies without any (or t.done): that reply (not
// added to msgs; the rounds before it are). Each call's tokens go to
// used.
func converse(ctx context.Context, c *client, m ModelChoice, t turnReq, msgs *[]message, used func(int)) (*response, error) {
	for round := 0; ; round++ {
		p := m.params(t.system, *msgs)
		if t.effort != "" {
			p.OutputConfig = &outputConfig{Effort: t.effort}
		}
		last := round >= t.rounds
		if len(t.tools) > 0 {
			p.Tools = t.tools
			if last {
				p.ToolChoice = &toolChoice{Type: "none"}
			}
		}
		resp, err := c.create(ctx, p)
		if err != nil {
			return nil, apiError(err)
		}
		used(resp.tokens())
		var calls []contentBlock
		for _, b := range resp.blocks() {
			if b.Type == "tool_use" {
				calls = append(calls, b)
			}
		}
		if resp.StopReason != "tool_use" || len(calls) == 0 {
			return resp, nil
		}
		if last {
			return nil, errors.New("Claude didn't answer")
		}
		// Kept whole (thinking blocks too), then every result in one
		// message.
		*msgs = append(*msgs, resp.param())
		var results []any
		for i, call := range calls {
			out, isErr := "Too many calls at once; make fewer.", true
			if i < maxToolCalls {
				out, isErr = t.run(call)
			}
			results = append(results, toolResultBlock(call.ID, out, isErr))
		}
		if t.done != nil && t.done() {
			return resp, nil
		}
		*msgs = append(*msgs, message{Role: "user", Content: results})
	}
}
