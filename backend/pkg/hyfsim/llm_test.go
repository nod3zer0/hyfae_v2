package hyfsim_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// mockLLMServer serves the given reply strings as chat-completions
// responses, cycling through the queue as calls arrive (so a canned
// reply can serve a whole run). The handler records every request
// body for prompt assertions.
func mockLLMServer(t *testing.T, replies ...string) (*httptest.Server, *[][]byte) {
	t.Helper()
	var mu sync.Mutex
	var bodies [][]byte
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, body)
		reply := "unused"
		if len(replies) > 0 {
			reply = replies[calls%len(replies)]
		}
		calls++
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":%s}}],"usage":{"prompt_tokens":10,"completion_tokens":5}}`,
			mustJSONString(reply))
	}))
	t.Cleanup(srv.Close)
	return srv, &bodies
}

func mustJSONString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// TestLLM_ClientContract covers the client's transport behavior:
// happy path, retry on 5xx, fail-fast on 4xx, token accounting.
func TestLLM_ClientContract(t *testing.T) {
	t.Run("happy path", func(t *testing.T) {
		srv, _ := mockLLMServer(t, `{"op":"idle"}`)
		c := hyfsim.NewLLMClient(hyfsim.LLMRunConfig{BaseURL: srv.URL, Model: "mock"})
		text, usage, err := c.Complete(context.Background(),
			[]hyfsim.Message{{Role: "user", Content: "hi"}})
		if err != nil {
			t.Fatalf("Complete: %v", err)
		}
		if text != `{"op":"idle"}` {
			t.Fatalf("text = %q", text)
		}
		if usage.PromptTokens != 10 || usage.CompletionTokens != 5 {
			t.Fatalf("usage = %+v", usage)
		}
	})

	t.Run("5xx retried then succeeds", func(t *testing.T) {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if calls == 1 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			fmt.Fprint(w, `{"choices":[{"message":{"content":"ok"}}]}`)
		}))
		defer srv.Close()
		c := hyfsim.NewLLMClient(hyfsim.LLMRunConfig{BaseURL: srv.URL, Model: "mock", Timeout: 5 * time.Second})
		text, _, err := c.Complete(context.Background(), nil)
		if err != nil || text != "ok" {
			t.Fatalf("Complete = %q, %v", text, err)
		}
		if calls != 2 {
			t.Fatalf("calls = %d, want 2 (one retry)", calls)
		}
	})

	t.Run("4xx fails fast, no retry", func(t *testing.T) {
		calls := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()
		c := hyfsim.NewLLMClient(hyfsim.LLMRunConfig{BaseURL: srv.URL, Model: "mock"})
		if _, _, err := c.Complete(context.Background(), nil); err == nil {
			t.Fatal("401 accepted")
		}
		if calls != 1 {
			t.Fatalf("calls = %d, want 1", calls)
		}
	})
}

// TestLLM_SemaphoreCap covers the concurrency contract: with
// MaxConcurrent 2 and a blocking server, exactly 2 requests are in
// flight at once no matter how many callers race — the rest wait
// inside the client. Barrier-based: the test waits until the cap is
// genuinely reached before releasing, so it cannot flake on slow
// starts.
func TestLLM_SemaphoreCap(t *testing.T) {
	const cap = 2
	var inFlight, maxInFlight int64
	arrived := make(chan struct{}, 16)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cur := atomic.AddInt64(&inFlight, 1)
		for {
			max := atomic.LoadInt64(&maxInFlight)
			if cur <= max || atomic.CompareAndSwapInt64(&maxInFlight, max, cur) {
				break
			}
		}
		arrived <- struct{}{}
		<-release
		atomic.AddInt64(&inFlight, -1)
		fmt.Fprint(w, `{"choices":[{"message":{"content":"x"}}]}`)
	}))
	defer srv.Close()

	c := hyfsim.NewLLMClient(hyfsim.LLMRunConfig{BaseURL: srv.URL, Model: "mock", MaxConcurrent: cap})
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, _, err := c.Complete(context.Background(), nil); err != nil {
				t.Errorf("Complete: %v", err)
			}
		}()
	}
	for i := 0; i < cap; i++ {
		select {
		case <-arrived:
		case <-time.After(5 * time.Second):
			// Unblock the in-flight goroutines and the server close
			// before failing, or the deferred Close would hang too.
			close(release)
			wg.Wait()
			t.Fatalf("only %d of %d expected requests reached the handler", i+1, cap)
		}
	}
	close(release)
	wg.Wait()
	if max := atomic.LoadInt64(&maxInFlight); max > cap {
		t.Fatalf("max in-flight = %d, want <= %d", max, cap)
	}
	if max := atomic.LoadInt64(&maxInFlight); max < cap {
		t.Fatalf("max in-flight = %d, want %d (test is vacuous otherwise)", max, cap)
	}
}

// TestBrain_RetryThenIdle covers the advisory-output contract at the
// brain level: malformed JSON and unknown op each get one corrective
// retry; a second failure idles the turn.
func TestBrain_RetryThenIdle(t *testing.T) {
	cases := []struct {
		name    string
		replies []string
		wantOp  string
		wantMod string
	}{
		{"valid first reply",
			[]string{`{"module":"post","op":"create","request":{"content":"hello","tags":["t"]}}`},
			"create", "post"},
		{"malformed then valid",
			[]string{`i am a large language model, certainly!`, `{"op":"idle"}`},
			"idle", ""},
		{"malformed twice idles",
			[]string{`not json`, `still not json`},
			"idle", ""},
		{"unknown op then valid",
			[]string{`{"module":"post","op":"teleport","request":{}}`, `{"op":"idle"}`},
			"idle", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := twoPersonaConfig(t)
			runDir := tempRunDir(t)
			world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
			if err != nil {
				t.Fatalf("PrepareRun: %v", err)
			}
			defer hyfsim.ShutdownRun(world, log)

			srv, _ := mockLLMServer(t, tc.replies...)
			brain := testBrain(t, srv.URL, driver)
			action := brain.Decide(context.Background(), world.Persona("alice"), driver)
			if action.Op != tc.wantOp {
				t.Fatalf("op = %q, want %q", action.Op, tc.wantOp)
			}
			if action.Module != tc.wantMod {
				t.Fatalf("module = %q, want %q", action.Module, tc.wantMod)
			}
		})
	}
}

// testBrain wires a brain over a mock LLM endpoint and the live
// registry's action space.
func testBrain(t *testing.T, baseURL string, _ *hyfsim.Driver) *hyfsim.LLMBrain {
	t.Helper()
	space, err := hyfsim.BuildActionSpace(module.Registered())
	if err != nil {
		t.Fatalf("BuildActionSpace: %v", err)
	}
	return hyfsim.NewLLMBrain(hyfsim.NewLLMClient(hyfsim.LLMRunConfig{
		BaseURL: baseURL, Model: "mock", Timeout: 5 * time.Second,
	}), space)
}

// TestBrain_PromptContent covers the persona turn prompt: card,
// memory, action space, and the feed observation all reach the model,
// and each LLM call's token usage lands in the event log.
func TestBrain_PromptContent(t *testing.T) {
	cfg := twoPersonaConfig(t)
	cfg.MaxTurns = 3 // alice posts, then reads her feed
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)
	driver.Run(context.Background()) // alice's scripted turns fill her memory

	var gotPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []hyfsim.Message `json:"messages"`
		}
		if json.Unmarshal(body, &req) == nil && len(req.Messages) == 2 {
			gotPrompt = req.Messages[0].Content + "\n" + req.Messages[1].Content
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"op\":\"idle\"}"}}],"usage":{"prompt_tokens":120,"completion_tokens":7}}`)
	}))
	defer srv.Close()

	brain := testBrain(t, srv.URL, driver)
	if a := brain.Decide(context.Background(), world.Persona("alice"), driver); a.Op != "idle" {
		t.Fatalf("decide = %+v, want idle", a)
	}

	for _, want := range []string{
		"a sim test persona", // the card
		"post.create",        // the action space
		"rating.rate",        // ...with rating ops listed
		"hello from alice",   // the observation: her own post in the feed
		// The moderation examples: the flag value vocabulary (runs 2-4
		// produced value:"1" garbage — an open vocabulary with no
		// spelling shown gets invented) and the vote shape.
		"moderation.flag",
		"misinformation",
		"off-topic/<tag>",
		"moderation.vote",
		// The repost example (ADR 0032): sharing is now on the menu
		// with its shape spelled out.
		"reposting the same post twice does nothing",
	} {
		if !strings.Contains(gotPrompt, want) {
			t.Errorf("prompt missing %q", want)
		}
	}

	// Token usage recorded in the event log (acceptance 3).
	var sawUsage bool
	for _, e := range readEvents(t, runDir) {
		if e.Kind == hyfsim.EventLLM {
			var d struct {
				PromptTokens     int    `json:"promptTokens"`
				CompletionTokens int    `json:"completionTokens"`
				Model            string `json:"model"`
			}
			if err := json.Unmarshal(e.Detail, &d); err != nil {
				t.Fatalf("llm event detail: %v", err)
			}
			if d.PromptTokens == 120 && d.CompletionTokens == 7 && d.Model == "mock" {
				sawUsage = true
			}
		}
	}
	if !sawUsage {
		t.Fatal("no EventLLM entry carries the call's token usage")
	}
}

// TestBrain_ObservationLogged covers the feed read being logged as an
// observe event, not an act — metrics must not count it as a persona
// action.
func TestBrain_ObservationLogged(t *testing.T) {
	cfg := twoPersonaConfig(t)
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)

	srv, _ := mockLLMServer(t, `{"op":"idle"}`)
	brain := testBrain(t, srv.URL, driver)
	brain.Decide(context.Background(), world.Persona("alice"), driver)

	var observed bool
	for _, e := range readEvents(t, runDir) {
		if e.Kind == hyfsim.EventObserve {
			observed = true
		}
		if e.Kind == hyfsim.EventAct && e.Module == "post" && e.Op == "feed" {
			t.Fatal("observation logged as an act")
		}
	}
	if !observed {
		t.Fatal("feed observation not logged")
	}
}

// TestBrain_BoundedMemory covers the rolling-memory bound: with more
// history than the limit, the prompt carries only the newest entries
// (the old ones are dropped, not truncated mid-line).
func TestBrain_BoundedMemory(t *testing.T) {
	cfg := twoPersonaConfig(t)
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)

	alice := world.Persona("alice")
	for i := 1; i <= 40; i++ {
		alice.Remember(fmt.Sprintf("memory-marker-%02d", i))
	}

	var gotPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var req struct {
			Messages []hyfsim.Message `json:"messages"`
		}
		if json.Unmarshal(body, &req) == nil && len(req.Messages) == 2 {
			gotPrompt = req.Messages[1].Content
		}
		fmt.Fprint(w, `{"choices":[{"message":{"content":"{\"op\":\"idle\"}"}}]}`)
	}))
	defer srv.Close()

	brain := testBrain(t, srv.URL, driver)
	brain.Decide(context.Background(), alice, driver)

	if gotPrompt == "" {
		t.Fatal("no prompt captured")
	}
	// memoryLimit is 30: markers 11..40 survive, 01..10 are dropped.
	for _, want := range []string{"memory-marker-11", "memory-marker-40"} {
		if !strings.Contains(gotPrompt, want) {
			t.Errorf("prompt missing %q — the newest memories must be carried", want)
		}
	}
	for _, gone := range []string{"memory-marker-01", "memory-marker-10"} {
		if strings.Contains(gotPrompt, gone) {
			t.Errorf("prompt still carries %q — memory must be bounded", gone)
		}
	}
}
