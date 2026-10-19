package hyfsim_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// overseerFixture boots the scenario world (without running it) and
// connects an MCP client to the overseer server over the SDK's
// in-memory transport pair. The world stays booted for the test's
// lifetime; the driver is returned so tests can run it themselves.
type overseerFixture struct {
	world  *hyfsim.World
	driver *hyfsim.Driver
	client *mcp.ClientSession
}

func connectOverseer(t *testing.T, cfg *hyfsim.Config, runDir string) *overseerFixture {
	t.Helper()
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	t.Cleanup(func() { hyfsim.ShutdownRun(world, log) })

	server := hyfsim.NewOverseerServer(hyfsim.OverseerDeps{
		World: world, Driver: driver, Config: cfg, RunDir: runDir,
	})
	serverTr, clientTr := mcp.NewInMemoryTransports()
	ss, err := server.Connect(context.Background(), serverTr, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	t.Cleanup(func() { _ = ss.Close() })
	client := mcp.NewClient(&mcp.Implementation{Name: "test-overseer", Version: "0"}, nil)
	cs, err := client.Connect(context.Background(), clientTr, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return &overseerFixture{world: world, driver: driver, client: cs}
}

// callTool invokes one tool and returns its result (failing the
// test on transport errors).
func callTool(t *testing.T, f *overseerFixture, name string, args map[string]any) *mcp.CallToolResult {
	t.Helper()
	res, err := f.client.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("call %s: %v", name, err)
	}
	return res
}

// callToolJSON invokes one tool and decodes its text content into out.
func callToolJSON(t *testing.T, f *overseerFixture, name string, args map[string]any, out any) {
	t.Helper()
	res := callTool(t, f, name, args)
	if res.IsError {
		t.Fatalf("call %s: tool error: %s", name, toolText(t, res))
	}
	if err := json.Unmarshal([]byte(toolText(t, res)), out); err != nil {
		t.Fatalf("call %s: decode: %v", name, err)
	}
}

func toolText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	if len(res.Content) == 0 {
		t.Fatal("tool result has no content")
	}
	tc, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("tool content is %T, want TextContent", res.Content[0])
	}
	return tc.Text
}

// TestOverseer_ToolList checks the server exposes exactly the nine
// designed tools (AC1's client-visible half; the stdio transport is
// exercised by the CLI).
func TestOverseer_ToolList(t *testing.T) {
	f := connectOverseer(t, scenarioConfig(t), tempRunDir(t))
	res, err := f.client.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	got := map[string]bool{}
	for _, tool := range res.Tools {
		got[tool.Name] = true
		if tool.Description == "" {
			t.Errorf("tool %s has no description", tool.Name)
		}
	}
	if len(got) != len(hyfsim.OverseerToolNames) {
		t.Errorf("tool count = %d, want %d (got %v)", len(got), len(hyfsim.OverseerToolNames), got)
	}
	for _, want := range hyfsim.OverseerToolNames {
		if !got[want] {
			t.Errorf("tool %q missing from list (got %v)", want, got)
		}
	}
}

// TestOverseer_ReadTools exercises status, feed, trust, labels and
// narrative against a finished scripted run — every read is live data
// from the booted world, not a replay.
func TestOverseer_ReadTools(t *testing.T) {
	runDir := tempRunDir(t)
	cfg := scenarioConfig(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	if turns := driver.Run(context.Background()); turns != 12 {
		t.Fatalf("turns = %d, want 12", turns)
	}

	// Carol rates and flags the claim post so the trust and label
	// reads have real material (the scripted fixture rates nothing).
	var claimPostID string
	for _, e := range readEvents(t, runDir) {
		if e.Kind == hyfsim.EventBeat && e.Module == "post" {
			var d struct {
				ClaimID string `json:"claimId"`
			}
			if json.Unmarshal(e.Detail, &d) == nil && d.ClaimID == "microchips" {
				var r struct {
					Note struct {
						ID string `json:"ID"`
					} `json:"note"`
				}
				if json.Unmarshal(e.Response, &r) == nil {
					claimPostID = r.Note.ID
				}
			}
		}
	}
	if claimPostID == "" {
		t.Fatal("claim post not found in the log")
	}
	carol := world.Persona("carol")
	rateReq := map[string]any{"postId": claimPostID, "quality": 0.8, "agreement": -1}
	if _, err := carol.Act(context.Background(), "rating", "rate", mustJSONForTest(rateReq)); err != nil {
		t.Fatalf("carol rates claim: %v", err)
	}
	flagReq := map[string]any{"postId": claimPostID, "namespace": "ugc", "value": "spam",
		"reason": "seeded disinfo claim"}
	resp, err := carol.Act(context.Background(), "moderation", "flag", mustJSONForTest(flagReq))
	if err != nil {
		t.Fatalf("carol flags claim: %v", err)
	}
	if err := log.Append(hyfsim.Event{Kind: hyfsim.EventAct, Persona: "carol",
		Module: "moderation", Op: "flag",
		Request: mustJSONForTest(flagReq), Response: resp}); err != nil {
		t.Fatalf("log flag act: %v", err)
	}
	hyfsim.ShutdownRun(world, log)

	// The overseer attaches to the finished-but-booted world via serve
	// semantics — but for reads a plain connect is enough, so the
	// fixture boots its own copy from the run directory.
	f := connectOverseer(t, cfg, runDir)

	var status struct {
		Turns    int64 `json:"turns"`
		Paused   bool  `json:"paused"`
		MaxTurns int   `json:"maxTurns"`
		Personas []struct {
			Name string `json:"name"`
		} `json:"personas"`
	}
	callToolJSON(t, f, "status", nil, &status)
	if status.Turns != 12 || status.Paused || status.MaxTurns != 12 || len(status.Personas) != 3 {
		t.Fatalf("status = %+v", status)
	}

	var feed struct {
		Posts []struct {
			ID string `json:"id"`
		} `json:"posts"`
	}
	callToolJSON(t, f, "feed", map[string]any{"user": "alice", "limit": 10}, &feed)
	if len(feed.Posts) == 0 {
		t.Fatal("alice's feed is empty — the seeded posts should be visible")
	}

	var trust struct {
		Self map[string]float64 `json:"self"`
		// peerTrust is exercised for real by
		// TestReport_PeerTrustPropagation; carol has no follow edge
		// here, so an absent peerTrust is the correct shape.
		PeerTrust *struct {
			Senders int `json:"senders"`
		} `json:"peerTrust"`
	}
	callToolJSON(t, f, "trust", map[string]any{"user": "carol"}, &trust)
	if len(trust.Self) == 0 {
		t.Fatal("carol's trust vector is empty after rating")
	}

	var labels struct {
		Kind   string          `json:"kind"`
		Result json.RawMessage `json:"result"`
	}
	callToolJSON(t, f, "labels", map[string]any{"target": claimPostID}, &labels)
	if labels.Kind != "post" {
		t.Fatalf("labels kind = %q, want post", labels.Kind)
	}
	callToolJSON(t, f, "labels", map[string]any{"target": "bob"}, &labels)
	if labels.Kind != "person" {
		t.Fatalf("labels kind = %q, want person", labels.Kind)
	}

	var narrative struct {
		LastTurn int64          `json:"lastTurn"`
		Kinds    map[string]int `json:"kinds"`
		Beats    []string       `json:"beats"`
	}
	callToolJSON(t, f, "narrative", map[string]any{"sinceTurn": 0}, &narrative)
	if narrative.LastTurn != 12 {
		t.Fatalf("narrative lastTurn = %d, want 12", narrative.LastTurn)
	}
	if narrative.Kinds[hyfsim.EventBeat] == 0 || len(narrative.Beats) == 0 {
		t.Fatalf("narrative shows no beats: %+v", narrative)
	}
}

// TestOverseer_ControlTools runs the driver live and exercises the
// control surface end to end over MCP: inject_scenario fires on the
// next tick, steer_persona lands with an event, pause freezes the turn
// counter, resume_run continues the run (AC3 + AC4).
func TestOverseer_ControlTools(t *testing.T) {
	runDir := tempRunDir(t)
	cfg := scenarioConfig(t)
	cfg.MaxTurns = 0 // unbounded; the test ends it via context
	cfg.TurnInterval = 20 * time.Millisecond
	f := connectOverseer(t, cfg, runDir)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int64, 1)
	go func() { done <- f.driver.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		<-done
	})

	// Wait for the run to be alive before steering it.
	waitFor(t, "first turns", func() bool {
		return f.driver.StatusSnapshot().Turns >= 3
	})

	// inject_scenario: a new post beat fires on the next tick and
	// lands in the event log exactly once.
	res := callTool(t, f, "inject_scenario", map[string]any{
		"id": "injected-hello", "author": "alice", "body": "hello from the overseer"})
	if res.IsError {
		t.Fatalf("inject_scenario: %s", toolText(t, res))
	}
	waitFor(t, "injected beat to fire", func() bool {
		for _, e := range readEvents(t, runDir) {
			if e.Kind == hyfsim.EventBeat && e.Module == "post" {
				var d struct {
					Beat string `json:"beat"`
				}
				if json.Unmarshal(e.Detail, &d) == nil {
					if d.Beat == "injected-hello" {
						return true
					}
				}
			}
		}
		return false
	})

	// A duplicate beat id and an unknown author are rejected without
	// touching the run.
	for name, args := range map[string]map[string]any{
		"duplicate id":   {"id": "injected-hello", "author": "alice", "body": "again"},
		"unknown author": {"id": "other", "author": "nobody", "body": "x"},
	} {
		if res := callTool(t, f, "inject_scenario", args); !res.IsError {
			t.Errorf("inject_scenario (%s) succeeded, want rejection", name)
		}
	}

	// steer_persona: all three levers (rate, stance, note) land, are
	// logged, and — for rate and stance — are checkpointed so they
	// survive the overseer's own kill-rebuild-resume loop.
	rate := 0.5
	res = callTool(t, f, "steer_persona", map[string]any{
		"user": "bob", "activityRate": rate, "stances": map[string]string{"linux": "arch"},
		"memoryNote": "you've been arguing a lot; ease off"})
	if res.IsError {
		t.Fatalf("steer_persona: %s", toolText(t, res))
	}
	waitFor(t, "steer to apply", func() bool {
		for _, e := range readEvents(t, runDir) {
			if e.Kind == hyfsim.EventSteer && e.Persona == "bob" {
				var d struct {
					ActivityRate float64           `json:"activityRate"`
					Stances      map[string]string `json:"stances"`
					MemoryNote   string            `json:"memoryNote"`
				}
				return json.Unmarshal(e.Detail, &d) == nil &&
					d.ActivityRate == rate && d.Stances["linux"] == "arch" && d.MemoryNote != ""
			}
		}
		return false
	})
	state := readRunState(t, runDir)
	if state.SteeredRates["bob"] != rate {
		t.Fatalf("steered rate not checkpointed: %+v", state.SteeredRates)
	}
	if state.SteeredStances["bob"]["linux"] != "arch" {
		t.Fatalf("steered stance not checkpointed: %+v", state.SteeredStances)
	}
	if res := callTool(t, f, "steer_persona", map[string]any{"user": "nobody", "memoryNote": "x"}); !res.IsError {
		t.Error("steer_persona with unknown persona succeeded, want rejection")
	}
	if res := callTool(t, f, "steer_persona", map[string]any{"user": "alice", "stances": map[string]string{"linux": "suse"}}); !res.IsError {
		t.Error("steer_persona with invalid stance succeeded, want rejection")
	}

	// pause: the turn counter freezes while the world stays readable.
	if res := callTool(t, f, "pause", nil); res.IsError {
		t.Fatalf("pause: %s", toolText(t, res))
	}
	var frozen struct {
		Turns  int64 `json:"turns"`
		Paused bool  `json:"paused"`
	}
	callToolJSON(t, f, "status", nil, &frozen)
	if !frozen.Paused {
		t.Fatal("status does not report paused after pause")
	}
	time.Sleep(150 * time.Millisecond)
	var still struct {
		Turns int64 `json:"turns"`
	}
	callToolJSON(t, f, "status", nil, &still)
	if still.Turns != frozen.Turns {
		t.Fatalf("turns advanced while paused: %d -> %d", frozen.Turns, still.Turns)
	}

	// resume_run: turns advance again.
	if res := callTool(t, f, "resume_run", nil); res.IsError {
		t.Fatalf("resume_run: %s", toolText(t, res))
	}
	waitFor(t, "turns to advance after resume", func() bool {
		return f.driver.StatusSnapshot().Turns > frozen.Turns
	})
}

// waitFor polls cond until it holds or the deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}
