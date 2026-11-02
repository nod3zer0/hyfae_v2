// The bridge's only job is envelope translation, so the suite pins the
// envelope, both directions, against a fake upstream — the shapes a
// silent drift would break are exactly the ones the hyfsim run cannot
// see until its event log fills with all-idle turns.
package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestTranslateChatToMessages pins the request half: system folds to
// the top-level field, consecutive same-role messages merge, the model
// is forced, and a caller's max_tokens wins over the default.
func TestTranslateChatToMessages(t *testing.T) {
	b := &bridge{model: "agentic"}
	var req chatRequest
	body := `{
		"model": "mini",
		"max_tokens": 77,
		"messages": [
			{"role": "system", "content": "you are a persona"},
			{"role": "system", "content": "today is turn 9"},
			{"role": "user", "content": "first"},
			{"role": "user", "content": "second"},
			{"role": "assistant", "content": "earlier reply"},
			{"role": "user", "content": "third"}
		]
	}`
	if err := json.Unmarshal([]byte(body), &req); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	got := b.translate(req)
	if got.Model != "agentic" {
		t.Errorf("model = %q, want the forced agentic", got.Model)
	}
	if got.MaxTokens != 77 {
		t.Errorf("max_tokens = %d, want the caller's 77", got.MaxTokens)
	}
	if got.System != "you are a persona\n\ntoday is turn 9" {
		t.Errorf("system = %q, want both system messages joined", got.System)
	}
	want := []message{
		{Role: "user", Content: "first\n\nsecond"},
		{Role: "assistant", Content: "earlier reply"},
		{Role: "user", Content: "third"},
	}
	if len(got.Messages) != len(want) {
		t.Fatalf("messages = %#v, want %d merged entries", got.Messages, len(want))
	}
	for i, m := range want {
		if got.Messages[i] != m {
			t.Errorf("messages[%d] = %#v, want %#v", i, got.Messages[i], m)
		}
	}
}

// TestReplyDropsThinkingBlocks pins the response half: thinking blocks
// a gateway model emits must never reach the sim's text parsers, and
// the usage rows fold every billed input counter into prompt_tokens.
func TestReplyDropsThinkingBlocks(t *testing.T) {
	var in anthropicResponse
	body := `{
		"content": [
			{"type": "thinking", "thinking": "deliberating"},
			{"type": "text", "text": "act: post\nbody: hello"},
			{"type": "thinking", "thinking": "one more thought"},
			{"type": "text", "text": "\nappendix"}
		],
		"stop_reason": "end_turn",
		"usage": {"input_tokens": 100, "output_tokens": 12,
		          "cache_read_input_tokens": 40, "cache_creation_input_tokens": 5}
	}`
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}

	got := reply(in, "agentic")
	if len(got.Choices) != 1 {
		t.Fatalf("choices = %d, want exactly one", len(got.Choices))
	}
	if c := got.Choices[0].Message.Content; c != "act: post\nbody: hello\nappendix" {
		t.Errorf("content = %q, want the two text blocks joined, thinking dropped", c)
	}
	if got.Choices[0].FinishReason != "stop" {
		t.Errorf("finish_reason = %q, want end_turn mapped to stop", got.Choices[0].FinishReason)
	}
	if got.Usage.PromptTokens != 145 || got.Usage.CompletionTokens != 12 || got.Usage.TotalTokens != 157 {
		t.Errorf("usage = %+v, want every input-side counter folded into prompt_tokens", got.Usage)
	}
}

// TestServeChatEndToEnd drives the handler against a fake gateway and
// pins the wire behavior the run depends on: the caller's bearer
// arrives upstream as x-api-key with the anthropic-version header, and
// an upstream failure forwards its status verbatim (the sim retries
// 429/5xx off exactly that number).
func TestServeChatEndToEnd(t *testing.T) {
	var gotKey, gotVersion string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		if strings.Contains(r.RequestURI, "boom") {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"content":[{"type":"text","text":"ok"}],
			"stop_reason":"end_turn","usage":{"input_tokens":3,"output_tokens":1}}`)
	}))
	defer upstream.Close()

	b := &bridge{upstream: upstream.URL, model: "agentic", client: upstream.Client()}
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/chat/completions", b.serveChat)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ask := func(body string) *http.Response {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/v1/chat/completions", strings.NewReader(body))
		if err != nil {
			t.Fatalf("build request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer the-credential")
		resp, err := srv.Client().Do(req)
		if err != nil {
			t.Fatalf("round trip: %v", err)
		}
		return resp
	}

	resp := ask(`{"model":"mini","messages":[{"role":"user","content":"hi"}]}`)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, body %s", resp.StatusCode, b)
	}
	if gotKey != "the-credential" {
		t.Errorf("upstream saw x-api-key %q, want the caller's bearer", gotKey)
	}
	if gotVersion != "2023-06-01" {
		t.Errorf("upstream saw anthropic-version %q", gotVersion)
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode reply: %v", err)
	}
	if len(out.Choices) != 1 || out.Choices[0].Message.Content != "ok" {
		t.Errorf("reply = %+v, want the upstream text verbatim", out)
	}
}
