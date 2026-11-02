// llmbridge is a one-process translation layer that lets hyfsim's
// OpenAI-shaped LLM client (pkg/hyfsim/llm.go) ride an
// Anthropic-messages gateway: the sim POSTs chat.completions with an
// Authorization bearer, the bridge re-asks upstream over /v1/messages
// with the same credential as x-api-key.
//
// Why it exists (relays-as-trackers ticket 07, 2026-11-02): the only
// credential available for the milestone world run is
// ANTHROPIC_AUTH_TOKEN, and the gateway behind ANTHROPIC_BASE_URL
// proves (probed, not guessed) to serve TWO surfaces with asymmetric
// auth — /v1/messages honors the token, while /v1/chat/completions is
// a transparent bearer passthrough to an OpenAI-shaped upstream that
// rejects the same token with 401. Pointing the sim at the gateway
// directly therefore counterfeits as the all-idle code failure every
// token-less run does. The bridge owns the shape difference locally:
//
//   - system/developer messages fold into Anthropic's top-level
//     `system` field;
//   - consecutive same-role messages merge (Anthropic requires
//     user/assistant alternation);
//   - thinking blocks in the reply are dropped — only text blocks
//     reach the sim, matching what chat.completions callers expect;
//   - usage maps every input-side counter (fresh, cache-read and
//     cache-creation tokens all bill) into prompt_tokens so the run's
//     cost accounting stays whole.
//
// The requested chat model is REPLACED by -model (default "agentic")
// because the gateway routes by its own aliases — the sim's alias
// ("mini") means nothing upstream, and letting a caller believe its
// alias selected a model would be a lie. The override is logged at
// startup and on the first request.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8788", "listen address")
	upstream := flag.String("upstream", os.Getenv("ANTHROPIC_BASE_URL"), "Anthropic API root, e.g. http://127.0.0.1:8787 (env ANTHROPIC_BASE_URL by default)")
	model := flag.String("model", envOr("LLMBRIDGE_MODEL", "agentic"), "upstream model alias every request is forced to (env LLMBRIDGE_MODEL)")
	flag.Parse()

	if *upstream == "" {
		log.Fatal("llmbridge: -upstream (or ANTHROPIC_BASE_URL) is required")
	}
	b := &bridge{
		upstream: strings.TrimRight(*upstream, "/") + "/v1/messages",
		model:    *model,
		client:   &http.Client{Timeout: 180 * time.Second},
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", b.serveChat)
	log.Printf("llmbridge: listening on %s, upstream %s, forcing model %q (callers' aliases are replaced)", *addr, b.upstream, b.model)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

type bridge struct {
	upstream string
	model    string
	client   *http.Client
	seen     atomic.Int64
}

// chatRequest carries the OpenAI fields the sim can send — nothing more
// is honored (the sim's client sends only model+messages today; the
// extra scalars are mapped because ignoring a caller's token budget
// silently would be the same class of lie as the model alias).
type chatRequest struct {
	Model               string `json:"model"`
	MaxTokens           int    `json:"max_tokens"`
	MaxCompletionTokens int    `json:"max_completion_tokens"`
	Temperature         *float64
	TopP                *float64 `json:"top_p"`
	Stream              bool
	Messages            []struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"messages"`
}

// anthropicRequest is the messages-API shape the gateway validates.
type anthropicRequest struct {
	Model       string    `json:"model"`
	MaxTokens   int       `json:"max_tokens"`
	System      string    `json:"system,omitempty"`
	Temperature *float64  `json:"temperature,omitempty"`
	TopP        *float64  `json:"top_p,omitempty"`
	Messages    []message `json:"messages"`
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// anthropicResponse is what the gateway answers; content is a block
// list where thinking blocks ride beside the text the sim wants.
type anthropicResponse struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	} `json:"content"`
	StopReason string `json:"stop_reason"`
	Usage      struct {
		InputTokens         int `json:"input_tokens"`
		OutputTokens        int `json:"output_tokens"`
		CacheReadTokens     int `json:"cache_read_input_tokens"`
		CacheCreationTokens int `json:"cache_creation_input_tokens"`
	} `json:"usage"`
}

// translate builds the Anthropic request from the chat request. It is a
// pure function so the test pins the shape without a network.
func (b *bridge) translate(req chatRequest) anthropicRequest {
	out := anthropicRequest{
		Model:       b.model,
		MaxTokens:   4096,
		Temperature: req.Temperature,
		TopP:        req.TopP,
	}
	if req.MaxTokens > 0 {
		out.MaxTokens = req.MaxTokens
	}
	if req.MaxCompletionTokens > 0 {
		out.MaxTokens = req.MaxCompletionTokens
	}

	var system []string
	for _, m := range req.Messages {
		switch m.Role {
		case "system", "developer":
			if strings.TrimSpace(m.Content) != "" {
				system = append(system, m.Content)
			}
		case "user", "assistant":
			// Merge into the previous message of the same role:
			// Anthropic requires strict user/assistant alternation,
			// while chat-completions callers may repeat roles.
			if n := len(out.Messages); n > 0 && out.Messages[n-1].Role == m.Role {
				out.Messages[n-1].Content += "\n\n" + m.Content
			} else {
				out.Messages = append(out.Messages, message{Role: m.Role, Content: m.Content})
			}
		}
	}
	out.System = strings.Join(system, "\n\n")
	return out
}

// reply builds the chat-completions envelope from the messages
// response: text blocks only, in order, joined — the thinking blocks a
// thinking model emits must not leak into a consumer that parses plain
// text (the sim's schema parsers).
func reply(in anthropicResponse, model string) chatResponse {
	var text strings.Builder
	for _, blk := range in.Content {
		if blk.Type == "text" {
			text.WriteString(blk.Text)
		}
	}
	finish := in.StopReason
	switch finish {
	case "", "end_turn", "stop_sequence":
		finish = "stop"
	case "max_tokens":
		finish = "length"
	}
	prompt := in.Usage.InputTokens + in.Usage.CacheReadTokens + in.Usage.CacheCreationTokens
	return chatResponse{
		ID:     "llmbridge",
		Object: "chat.completion",
		Model:  model,
		Choices: []choice{{
			Index:        0,
			Message:      message{Role: "assistant", Content: text.String()},
			FinishReason: finish,
		}},
		Usage: usage{
			PromptTokens:     prompt,
			CompletionTokens: in.Usage.OutputTokens,
			TotalTokens:      prompt + in.Usage.OutputTokens,
		},
	}
}

type choice struct {
	Index        int     `json:"index"`
	Message      message `json:"message"`
	FinishReason string  `json:"finish_reason"`
}

type usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type chatResponse struct {
	ID      string   `json:"id"`
	Object  string   `json:"object"`
	Model   string   `json:"model"`
	Choices []choice `json:"choices"`
	Usage   usage    `json:"usage"`
}

func (b *bridge) serveChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		fail(w, http.StatusBadRequest, "llmbridge: read request: "+err.Error())
		return
	}
	var req chatRequest
	if err := json.Unmarshal(body, &req); err != nil {
		fail(w, http.StatusBadRequest, "llmbridge: decode request: "+err.Error())
		return
	}
	if req.Stream {
		fail(w, http.StatusBadRequest, "llmbridge: streaming is not implemented (the sim never streams)")
		return
	}
	if len(req.Messages) == 0 {
		fail(w, http.StatusBadRequest, "llmbridge: request carried no messages")
		return
	}
	if n := b.seen.Add(1); n == 1 && req.Model != b.model {
		log.Printf("llmbridge: caller asked for %q; forwarding as %q (forced, see startup log)", req.Model, b.model)
	}

	up, err := json.Marshal(b.translate(req))
	if err != nil {
		fail(w, http.StatusBadRequest, "llmbridge: encode upstream request: "+err.Error())
		return
	}
	hreq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, b.upstream, bytes.NewReader(up))
	if err != nil {
		fail(w, http.StatusBadGateway, "llmbridge: build upstream request: "+err.Error())
		return
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("anthropic-version", "2023-06-01")
	// The credential crosses unchanged, only the header shape moves:
	// the caller's bearer becomes the upstream's x-api-key. A caller
	// that already speaks x-api-key passes through untouched.
	if key := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")); key != "" {
		hreq.Header.Set("x-api-key", key)
	} else if key := r.Header.Get("x-api-key"); key != "" {
		hreq.Header.Set("x-api-key", key)
	}

	resp, err := b.client.Do(hreq)
	if err != nil {
		fail(w, http.StatusBadGateway, "llmbridge: upstream: "+err.Error())
		return
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		fail(w, http.StatusBadGateway, "llmbridge: read upstream: "+err.Error())
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// Forward the status faithfully — the sim retries on 429/5xx
		// and names 4xx bodies — wrapped in the chat error envelope so
		// the sim's log line carries the upstream's words.
		fail(w, resp.StatusCode, fmt.Sprintf("upstream status %d: %s", resp.StatusCode, string(respBody)))
		return
	}
	var anth anthropicResponse
	if err := json.Unmarshal(respBody, &anth); err != nil {
		fail(w, http.StatusBadGateway, "llmbridge: decode upstream reply: "+err.Error())
		return
	}

	out, err := json.Marshal(reply(anth, b.model))
	if err != nil {
		fail(w, http.StatusBadGateway, "llmbridge: encode reply: "+err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
}

// fail writes the chat-completions error envelope.
func fail(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{"message": msg, "type": "llmbridge_error"},
	})
}
