package hyfsim_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// Traction-viewport tests (ADR 0032): the observation is where the
// engine's resurfacing becomes visible to the model — a read post
// that gained comments comes back with the marker AND the comments
// themselves rendered, so a persona can pick up the discussion it
// missed — and the morning report counts the reposts and comments
// each persona landed, the axes the traction weave ranks on.

// TestBrain_ObservationRendersResurfacedComments: alice reads her feed
// (the observation marks read), bob's two comments land after her
// read_at, and alice's NEXT observation shows the post again —
// resurfaced, with the comment count, and with the new comments'
// authors and text right there in the prompt. The sleep is real: the
// comments must land strictly after the first observation's read_at,
// second-granularity the same as the engine's own tests.
func TestBrain_ObservationRendersResurfacedComments(t *testing.T) {
	cfg := &hyfsim.Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     10,
		Personas: []hyfsim.PersonaConfig{
			{Name: "alice", Card: "a sim test persona"},
			{
				Name: "bob",
				Card: "another sim test persona",
				Script: []hyfsim.ScriptedAction{
					{Module: "post", Op: "create", Request: raw(`{"content":"post-0","tags":["intro"]}`)},
					{Module: "post", Op: "create", Request: raw(`{"content":"post-1","tags":["intro"]}`)},
					{Module: "post", Op: "create", Request: raw(`{"content":"post-2","tags":["intro"]}`)},
				},
			},
		},
		SeedFollows: [][2]string{{"alice", "bob"}, {"bob", "alice"}},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)
	driver.Run(context.Background()) // bob's three posts land

	srv, bodies := mockLLMServer(t, `{"op":"idle"}`)
	brain := testBrain(t, srv.URL, driver)
	alice := world.Persona("alice")
	bob := world.Persona("bob")

	prompt := func() string {
		t.Helper()
		brain.Decide(context.Background(), alice, driver)
		var req struct {
			Messages []hyfsim.Message `json:"messages"`
		}
		if err := json.Unmarshal((*bodies)[len(*bodies)-1], &req); err != nil {
			t.Fatalf("unmarshal llm request: %v", err)
		}
		var sb strings.Builder
		for _, m := range req.Messages {
			sb.WriteString(m.Content)
			sb.WriteString("\n")
		}
		return sb.String()
	}

	first := prompt() // alice's viewport: serves and reads all three
	if !strings.Contains(first, "post-1") {
		t.Fatalf("first observation did not serve bob's posts (got %q)", first)
	}

	// The target post's id, via a direct feed read (marks nothing).
	var feed struct {
		Posts []struct {
			Note struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := alice.ActJSON(context.Background(), "post", "feed", map[string]any{"limit": 10, "tag": "intro"}, &feed); err != nil {
		t.Fatalf("direct feed read: %v", err)
	}
	var target string
	for _, p := range feed.Posts {
		if p.Note.Content == "post-1" {
			target = p.Note.ID
		}
	}
	if target == "" {
		t.Fatal("post-1 not in alice's feed")
	}

	time.Sleep(2 * time.Second) // the comments must be newer than read_at
	for _, body := range []string{"first new comment", "second new comment"} {
		if _, err := bob.Act(context.Background(), "comment", "create",
			json.RawMessage(fmt.Sprintf(`{"rootId":%q,"content":%q,"agreement":0.5,"quality":0.5}`, target, body))); err != nil {
			t.Fatalf("bob comments: %v", err)
		}
	}

	second := prompt()
	for _, want := range []string{
		"[resurfaced: 2 new comments since you last saw it]",
		"[2 comments]",
		`bob: "first new comment"`,
		`bob: "second new comment"`,
	} {
		if !strings.Contains(second, want) {
			t.Errorf("second observation missing %q (got %s)", want, second)
		}
	}
}

// TestReport_EngagementCounts: the morning report's per-persona
// engagement ledger counts landed reposts and comments (failed acts
// excluded, like the moderation counts) and renders one line per
// persona. The acts are hand-driven through the persona's engine and
// logged exactly as the driver would log them — the report reads the
// log from disk, so what it counts is what really happened.
func TestReport_EngagementCounts(t *testing.T) {
	cfg := twoPersonaConfig(t)
	cfg.MaxTurns = 4
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)
	driver.Run(context.Background()) // alice's and bob's posts land

	// Bob's post id, through alice's feed.
	alice := world.Persona("alice")
	var feed struct {
		Posts []struct {
			Note struct {
				ID      string `json:"id"`
				Content string `json:"content"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := alice.ActJSON(context.Background(), "post", "feed", map[string]any{"limit": 10, "tag": "intro"}, &feed); err != nil {
		t.Fatalf("feed read: %v", err)
	}
	var target string
	for _, p := range feed.Posts {
		if p.Note.Content == "hello from bob" {
			target = p.Note.ID
		}
	}
	if target == "" {
		t.Fatal("bob's post not in alice's feed")
	}

	handAct := func(module, op, reqJSON string) {
		t.Helper()
		resp, err := alice.Act(context.Background(), module, op, json.RawMessage(reqJSON))
		if err != nil {
			t.Fatalf("%s.%s: %v", module, op, err)
		}
		if err := log.Append(hyfsim.Event{Kind: hyfsim.EventAct, Persona: "alice",
			Module: module, Op: op, Request: json.RawMessage(reqJSON), Response: resp}); err != nil {
			t.Fatalf("log %s.%s: %v", module, op, err)
		}
	}
	handAct("post", "repost", fmt.Sprintf(`{"postId":%q}`, target))
	handAct("comment", "create", fmt.Sprintf(`{"rootId":%q,"content":"engaging!","agreement":0.5,"quality":0.5}`, target))
	if err := log.Sync(); err != nil {
		t.Fatalf("sync log: %v", err)
	}

	if err := hyfsim.WriteReport(context.Background(), world, cfg, runDir); err != nil {
		t.Fatalf("WriteReport: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(runDir, "metrics.json"))
	if err != nil {
		t.Fatalf("read metrics.json: %v", err)
	}
	var m struct {
		Engagement map[string]struct {
			RepostsCast    int `json:"repostsCast"`
			CommentsPosted int `json:"commentsPosted"`
		} `json:"engagement"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("unmarshal metrics: %v", err)
	}
	if got := m.Engagement["alice"].RepostsCast; got != 1 {
		t.Fatalf("alice repostsCast = %d, want 1", got)
	}
	if got := m.Engagement["alice"].CommentsPosted; got != 1 {
		t.Fatalf("alice commentsPosted = %d, want 1", got)
	}
	if got := m.Engagement["bob"]; got.RepostsCast != 0 || got.CommentsPosted != 0 {
		t.Fatalf("bob engagement = %+v, want all zeros", got)
	}

	md, err := os.ReadFile(filepath.Join(runDir, "report.md"))
	if err != nil {
		t.Fatalf("read report.md: %v", err)
	}
	if !strings.Contains(string(md), "- alice: 1 reposts cast, 1 comments posted") {
		t.Fatalf("report.md missing alice's engagement line:\n%s", md)
	}
}
