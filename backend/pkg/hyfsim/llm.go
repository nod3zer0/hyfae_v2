package hyfsim

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

// LLMRunConfig is the run-level LLM wiring: when present in the run
// config, personas without a Script get an LLM brain (ticket 02).
// Base URL defaults to the CERIT OpenAI-compatible endpoint; tests
// point it at an httptest server.
type LLMRunConfig struct {
	// BaseURL is the OpenAI-compatible API root (without
	// /chat/completions), e.g. "https://llm.ai.e-infra.cz/v1".
	BaseURL string `yaml:"baseUrl" json:"baseUrl"`

	// Model is the model alias, e.g. "mini" (gpt-oss-120b on CERIT).
	Model string `yaml:"model" json:"model"`

	// Temperature and Seed are explicit sampling inputs. Zero temperature is
	// sent rather than omitted; zero seed leaves provider selection unset and
	// is recorded as such. Provider-returned model identity is logged.
	Temperature float64 `yaml:"temperature" json:"temperature"`
	Seed        *int64  `yaml:"seed,omitempty" json:"seed,omitempty"`

	// APIKeyEnv names the environment variable holding the bearer
	// token (default E_INFRA_API_TOKEN). Empty value = no
	// Authorization header (mock servers in tests do not check).
	APIKeyEnv string `yaml:"apiKeyEnv" json:"apiKeyEnv"`

	// Timeout is one request's budget. Zero means 60s.
	Timeout time.Duration `yaml:"timeout" json:"timeout"`

	// MaxConcurrent caps in-flight requests. Zero means 4 — CERIT's
	// documented per-account limit, a hard design input.
	MaxConcurrent int `yaml:"maxConcurrent" json:"maxConcurrent"`
}

// defaults for the unset fields.
func (c *LLMRunConfig) fill() {
	if c.BaseURL == "" {
		c.BaseURL = "https://llm.ai.e-infra.cz/v1"
	}
	if c.Model == "" {
		c.Model = "mini"
	}
	if c.APIKeyEnv == "" {
		c.APIKeyEnv = "E_INFRA_API_TOKEN"
	}
	if c.Timeout <= 0 {
		c.Timeout = 60 * time.Second
	}
	if c.MaxConcurrent <= 0 {
		c.MaxConcurrent = 4
	}
}

// Message is one chat-completions turn.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Usage is the token accounting the API reports back — recorded per
// call in the event log so the overnight run's real cost is auditable.
type Usage struct {
	PromptTokens     int `json:"promptTokens"`
	CompletionTokens int `json:"completionTokens"`
}

// LLMClient is a minimal OpenAI-compatible chat client: bearer auth,
// a semaphore capping in-flight requests, and retry-on-5xx/429 with
// backoff. It knows nothing about personas or the engine.
type LLMClient struct {
	cfg LLMRunConfig
	hc  *http.Client
	sem chan struct{}

	modelMu       sync.RWMutex
	resolvedModel string
}

// NewLLMClient builds a client from the run config (defaults filled).
//
// The transport deliberately does NOT negotiate HTTP/2: on
// 2026-10-27 the CERIT endpoint's h2 streams wedged mid-run — two
// requests sat in http2ClientConn.roundTrip awaiting response frames
// that never came, and the client's 60 s timeout did not surface, so
// both semaphore slots stayed held forever and the whole run stalled
// for 25+ minutes with zero turn events (goroutine dump in
// relay100-sl-run2-wedge.log). Over h1 the same stall is bounded twice
// over: the response-header/read paths honor the client timeout, and a
// timed-out request tears its connection down instead of parking a
// stream on a live one.
func NewLLMClient(cfg LLMRunConfig) *LLMClient {
	cfg.fill()
	return &LLMClient{
		cfg: cfg,
		hc: &http.Client{
			Timeout: cfg.Timeout,
			Transport: &http.Transport{
				Proxy:               http.ProxyFromEnvironment,
				MaxIdleConnsPerHost: 4,
				// A non-nil, empty TLSNextProto disables the
				// automatic http2 upgrade: ALPN then lands on
				// http/1.1.
				TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{},
			},
		},
		sem: make(chan struct{}, cfg.MaxConcurrent),
	}
}

// Model returns the provider-returned model identity after the first
// successful response, or the configured alias before then.
func (c *LLMClient) Model() string {
	c.modelMu.RLock()
	defer c.modelMu.RUnlock()
	if c.resolvedModel != "" {
		return c.resolvedModel
	}
	return c.cfg.Model
}

// llmAttempts is the per-request retry budget: one try plus retries
// for transient failures (5xx, 429, network).
const llmAttempts = 3

// Complete sends the conversation and returns the assistant message.
// Retries transient failures (5xx, 429, network errors) with quadratic
// backoff (2 s, then 8 s); non-transient failures (4xx other than 429)
// fail fast. The wait must exceed a typical rate-limiter window: the
// first overnight run showed a 0.5 s/1 s linear ladder failing ~70 % of
// retries because the throttle was still in effect on wake-up.
func (c *LLMClient) Complete(ctx context.Context, msgs []Message) (string, Usage, error) {
	var total Usage
	bodyMap := map[string]any{
		"model":       c.cfg.Model,
		"messages":    msgs,
		"temperature": c.cfg.Temperature,
	}
	if c.cfg.Seed != nil {
		bodyMap["seed"] = *c.cfg.Seed
	}
	body, err := json.Marshal(bodyMap)
	if err != nil {
		return "", total, fmt.Errorf("hyfsim: encode llm request: %w", err)
	}

	for attempt := 1; attempt <= llmAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return "", total, err
		}
		text, usage, err := c.attempt(ctx, body)
		total.PromptTokens += usage.PromptTokens
		total.CompletionTokens += usage.CompletionTokens
		if err == nil {
			return text, total, nil
		}
		if !retryable(err) || attempt == llmAttempts {
			return "", total, err
		}
		select {
		case <-ctx.Done():
			return "", total, ctx.Err()
		case <-time.After(time.Duration(attempt*attempt) * 2 * time.Second):
		}
	}
	// Unreachable: every loop path returns. The sentinel exists for
	// the compiler, not for callers.
	return "", total, fmt.Errorf("hyfsim: llm retry loop exited")
}

// retryable reports whether an attempt failure is worth a retry.
func retryable(err error) bool {
	_, ok := err.(transientError)
	return ok
}

// transientError marks 5xx/429/network failures as retryable.
type transientError struct{ err error }

func (t transientError) Error() string { return t.err.Error() }

// attempt performs one HTTP round trip under the concurrency
// semaphore.
func (c *LLMClient) attempt(ctx context.Context, body []byte) (string, Usage, error) {
	// The semaphore is the hard 4-concurrent-request input: every
	// in-flight HTTP call holds one slot.
	select {
	case c.sem <- struct{}{}:
		defer func() { <-c.sem }()
	case <-ctx.Done():
		return "", Usage{}, ctx.Err()
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.cfg.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", Usage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.cfg.APIKeyEnv != "" {
		if key := os.Getenv(c.cfg.APIKeyEnv); key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
	}

	resp, err := c.hc.Do(req)
	if err != nil {
		return "", Usage{}, transientError{err}
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return "", Usage{}, transientError{fmt.Errorf("hyfsim: llm api status %d", resp.StatusCode)}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", Usage{}, fmt.Errorf("hyfsim: llm api status %d: %s", resp.StatusCode, b)
	}

	var out struct {
		Model   string `json:"model"`
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", Usage{}, fmt.Errorf("hyfsim: decode llm response: %w", err)
	}
	if len(out.Choices) == 0 {
		return "", Usage{}, fmt.Errorf("hyfsim: llm response has no choices")
	}
	if out.Model != "" {
		c.modelMu.Lock()
		c.resolvedModel = out.Model
		c.modelMu.Unlock()
	}
	return out.Choices[0].Message.Content, Usage{
		PromptTokens:     out.Usage.PromptTokens,
		CompletionTokens: out.Usage.CompletionTokens,
	}, nil
}
