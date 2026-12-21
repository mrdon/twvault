package scriptai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// A small client for the Messages API, by hand: the Go SDK is one huge
// package, and compiling it got the production build OOM-killed on the
// small Dokku host. This sends what the SDK (v2.19) sent, header for
// header and field for field, for the slice of the API used here.

const (
	defaultBaseURL = "https://api.anthropic.com"
	// apiVersion is the version the SDK sent; it sends API keys as a
	// bearer token, as below.
	apiVersion = "2026-10-21"
	// fallbackBeta enables the fallbacks field (server-side fallback on
	// a policy decline).
	fallbackBeta = "server-side-fallback-2026-07-01"
	// requestTimeout is each attempt's limit, as the SDK's default for
	// a non-streaming request.
	requestTimeout = 10 * time.Minute
	// maxRetries is how many times a failed call is tried again (as
	// the SDK), after backoff: 0.5s, then 1s, ... up to maxBackoff.
	maxRetries = 2
	maxBackoff = 8 * time.Second
	maxBody    = 8 << 20
)

// An Option changes a client; for tests.
type Option func(*client)

// WithBaseURL sends requests to url instead of the API (a fake in tests).
func WithBaseURL(url string) Option {
	return func(c *client) { c.baseURL = strings.TrimRight(url, "/") }
}

// client calls the Messages API with one player's key.
type client struct {
	key, baseURL string
	hc           *http.Client
}

func newClient(key string, opts []Option) *client {
	c := &client{key: key, baseURL: defaultBaseURL, hc: &http.Client{Timeout: requestTimeout}}
	for _, o := range opts {
		o(c)
	}
	return c
}

// request is a Messages API request body.
type request struct {
	// CacheControl caches the whole prompt, up to the last message, so
	// each tool round and follow-up reads the one before from the cache.
	CacheControl *cacheControl `json:"cache_control,omitempty"`
	MaxTokens    int           `json:"max_tokens"`
	Messages     []message     `json:"messages"`
	Model        string        `json:"model"`
	Fallbacks    string        `json:"fallbacks,omitempty"`
	OutputConfig *outputConfig `json:"output_config,omitempty"`
	System       []textBlock   `json:"system,omitempty"`
	ToolChoice   *toolChoice   `json:"tool_choice,omitempty"`
	Tools        []tool        `json:"tools,omitempty"`
	// betas go in the anthropic-beta header.
	betas []string
}

type message struct {
	Role    string `json:"role"`
	Content []any  `json:"content"` // textBlock, toolResult, or a reply's json.RawMessage
}

type textBlock struct {
	Text         string        `json:"text"`
	Type         string        `json:"type"`
	CacheControl *cacheControl `json:"cache_control,omitempty"`
}

type cacheControl struct {
	Type string `json:"type"`
}

var ephemeral = &cacheControl{Type: "ephemeral"}

type toolResult struct {
	ToolUseID string      `json:"tool_use_id"`
	IsError   bool        `json:"is_error"`
	Content   []textBlock `json:"content"`
	Type      string      `json:"type"`
}

type tool struct {
	InputSchema inputSchema `json:"input_schema"`
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
}

type inputSchema struct {
	Properties map[string]any `json:"properties"`
	Required   []string       `json:"required,omitempty"`
	Type       string         `json:"type"`
}

type toolChoice struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"` // with Type "tool": the one to call
}

type outputConfig struct {
	Effort string `json:"effort,omitempty"`
}

func newText(s string) textBlock { return textBlock{Text: s, Type: "text"} }

func userText(s string) message { return message{Role: "user", Content: []any{newText(s)}} }

func toolResultBlock(id, out string, isErr bool) toolResult {
	return toolResult{ToolUseID: id, IsError: isErr, Content: []textBlock{newText(out)}, Type: "tool_result"}
}

// response is a Messages API reply. Content stays raw, so the reply
// can go back in the next request unchanged (thinking blocks and
// their signatures, fallback blocks, anything newer than this code).
type response struct {
	Content    []json.RawMessage `json:"content"`
	StopReason string            `json:"stop_reason"`
	Usage      struct {
		InputTokens              int `json:"input_tokens"`
		OutputTokens             int `json:"output_tokens"`
		CacheReadInputTokens     int `json:"cache_read_input_tokens"`
		CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	} `json:"usage"`
}

// contentBlock is the parts of a content block read here; other types (thinking,
// fallback) are only passed back.
type contentBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

func (r *response) blocks() []contentBlock {
	out := make([]contentBlock, 0, len(r.Content))
	for _, raw := range r.Content {
		var b contentBlock
		if json.Unmarshal(raw, &b) == nil {
			out = append(out, b)
		}
	}
	return out
}

// text is the reply's text blocks, joined.
func (r *response) text() string {
	var b strings.Builder
	for _, bl := range r.blocks() {
		if bl.Type == "text" {
			b.WriteString(bl.Text)
		}
	}
	return b.String()
}

// tokens is what a call used, as the daily limit counts it: input,
// cache writes and output in full, cache reads at a tenth (they cost
// about that), so a long chat's re-read history doesn't eat the limit.
func (r *response) tokens() int {
	u := r.Usage
	return u.InputTokens + u.CacheCreationInputTokens + u.CacheReadInputTokens/10 + u.OutputTokens
}

// param is the reply as the assistant turn of the next request: each
// block as it came, less its null fields (as the SDK sent it back).
func (r *response) param() message {
	m := message{Role: "assistant"}
	for _, raw := range r.Content {
		var fields map[string]json.RawMessage
		if json.Unmarshal(raw, &fields) != nil {
			m.Content = append(m.Content, raw)
			continue
		}
		for k, v := range fields {
			if string(v) == "null" {
				delete(fields, k)
			}
		}
		b, _ := json.Marshal(fields)
		m.Content = append(m.Content, json.RawMessage(b))
	}
	return m
}

// APIError is a non-2xx answer from the API: its status and the error
// it gave. It never holds the key.
type APIError struct {
	StatusCode    int
	Type, Message string
	RequestID     string // the API's request-id, for its support
}

func (e *APIError) Error() string {
	if e.Type == "" {
		return fmt.Sprintf("Claude API: %d", e.StatusCode)
	}
	return fmt.Sprintf("Claude API: %d %s: %s", e.StatusCode, e.Type, e.Message)
}

// create sends req, trying again (maxRetries times) on a failure that
// may pass.
func (c *client) create(ctx context.Context, req *request) (*response, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	for attempt := 0; ; attempt++ {
		resp, retry, asked, err := c.send(ctx, req.betas, body)
		if err == nil || !retry || attempt == maxRetries {
			return resp, err
		}
		t := time.NewTimer(backoff(attempt, asked))
		select {
		case <-ctx.Done():
			t.Stop()
			return nil, ctx.Err()
		case <-t.C:
		}
	}
}

// send makes one attempt: the reply, or the error, whether to try
// again, and the wait the server asked for (0 if none).
func (c *client) send(ctx context.Context, betas []string, body []byte) (*response, bool, time.Duration, error) {
	hr, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, false, 0, err
	}
	hr.Header.Set("Content-Type", "application/json")
	hr.Header.Set("Accept", "application/json")
	hr.Header.Set("User-Agent", "twmp")
	hr.Header.Set("Anthropic-Version", apiVersion)
	hr.Header.Set("Authorization", "Bearer "+c.key)
	if len(betas) > 0 {
		hr.Header.Set("Anthropic-Beta", strings.Join(betas, ","))
	}
	res, err := c.hc.Do(hr)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, 0, ctx.Err()
		}
		// http.Client's own timeout says DeadlineExceeded, as the SDK's did.
		var ne interface{ Timeout() bool }
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, true, 0, fmt.Errorf("Claude API: %w", context.DeadlineExceeded)
		}
		return nil, true, 0, errors.New("Claude API: connection failed")
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return nil, true, 0, errors.New("Claude API: reading the reply failed")
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		e := &APIError{StatusCode: res.StatusCode, RequestID: res.Header.Get("Request-Id")}
		var eb struct {
			Error struct{ Type, Message string } `json:"error"`
		}
		if json.Unmarshal(data, &eb) == nil {
			e.Type, e.Message = eb.Error.Type, eb.Error.Message
		}
		return nil, shouldRetry(res), retryAfter(res.Header), e
	}
	var out response
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, false, 0, errors.New("Claude API: unreadable reply")
	}
	return &out, false, 0, nil
}

// shouldRetry is the SDK's rule: the server's x-should-retry if it
// says, else timeouts, conflicts, rate limits and server errors.
func shouldRetry(res *http.Response) bool {
	switch res.Header.Get("X-Should-Retry") {
	case "true":
		return true
	case "false":
		return false
	}
	s := res.StatusCode
	return s == 408 || s == 409 || s == 429 || s >= 500
}

// retryAfter is the wait the server asked for, if short, else 0.
func retryAfter(h http.Header) time.Duration {
	if ms, err := strconv.ParseFloat(h.Get("Retry-After-Ms"), 64); err == nil && ms > 0 && ms <= 60000 {
		return time.Duration(ms * float64(time.Millisecond))
	}
	if s, err := strconv.ParseFloat(h.Get("Retry-After"), 64); err == nil && s > 0 && s <= 60 {
		return time.Duration(s * float64(time.Second))
	}
	return 0
}

// backoff is the wait before retry attempt+1: what the server asked
// for, else 0.5s doubling each time up to maxBackoff, less up to a
// quarter at random so many players' retries don't land together.
func backoff(attempt int, asked time.Duration) time.Duration {
	if asked > 0 {
		return asked
	}
	d := min(500*time.Millisecond<<attempt, maxBackoff)
	return d - time.Duration(rand.Int64N(int64(d/4)+1))
}
