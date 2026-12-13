package hyfsim_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestBrain_PromptNamesPromptTierFlagger (ADR 0030 observability): an
// undecided flag on a feed post is rendered with the flagger's NAME and
// the vote hint — the model cannot write moderation.vote's labeler field
// for a flag it cannot attribute, so a prompt-tier verdict that names
// nobody is a question with no pen to answer it.
func TestBrain_PromptNamesPromptTierFlagger(t *testing.T) {
	// charlie posts; alice (the brain persona) follows both charlie and
	// bob, and bob flags charlie's post — a lone flag from someone alice
	// follows sits in the prompt tier for her (one direct follow's flag
	// reaches the prompt tier, not applied).
	cfg := &hyfsim.Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     4,
		Personas: []hyfsim.PersonaConfig{
			{Name: "alice", Card: "a sim test persona"},
			{Name: "bob", Card: "another sim test persona"},
			{Name: "charlie", Card: "a third sim test persona",
				Script: []hyfsim.ScriptedAction{
					{Module: "post", Op: "create",
						Request: raw(`{"content":"a post worth arguing about","tags":["intro"]}`)},
				}},
		},
		SeedFollows: [][2]string{
			{"alice", "charlie"}, {"alice", "bob"}, {"bob", "charlie"},
		},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)
	driver.Run(context.Background()) // charlie's post lands

	// Bob flags the post he sees in his feed — the one post in the world.
	bob := world.Persona("bob")
	var feed struct {
		Posts []struct {
			Note struct {
				ID string `json:"id"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := bob.ActJSON(context.Background(), "post", "feed", map[string]any{"limit": 10, "tags": []string{"intro"}}, &feed); err != nil {
		t.Fatalf("bob feed: %v", err)
	}
	if len(feed.Posts) == 0 {
		t.Fatal("bob's feed is empty - charlie's post never landed")
	}
	if err := bob.ActJSON(context.Background(), "moderation", "flag", map[string]any{
		"postId":    feed.Posts[0].Note.ID,
		"namespace": "ugc",
		"value":     "spam",
		"reason":    "test flag",
	}, &struct{}{}); err != nil {
		t.Fatalf("bob flag: %v", err)
	}

	srv, bodies := mockLLMServer(t, `{"op":"idle"}`)
	brain := testBrain(t, srv.URL, driver)
	brain.Decide(context.Background(), world.Persona("alice"), driver)

	var req struct {
		Messages []hyfsim.Message `json:"messages"`
	}
	if err := json.Unmarshal((*bodies)[len(*bodies)-1], &req); err != nil {
		t.Fatalf("unmarshal llm request: %v", err)
	}
	var prompt strings.Builder
	for _, m := range req.Messages {
		prompt.WriteString(m.Content)
		prompt.WriteString("\n")
	}
	for _, want := range []string{
		"undecided: spam by bob",        // value AND flagger name
		"(labeler: the flagger's name)", // how to fill moderation.vote's labeler
		"moderation.vote can second or dissent it",
	} {
		if !strings.Contains(prompt.String(), want) {
			t.Errorf("prompt missing %q\nprompt:\n%s", want, prompt.String())
		}
	}
}
