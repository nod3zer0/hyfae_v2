package hyfsim_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/hyfsim"
)

// TestWorld_NotificationsPersist (notifications-persistence spec):
// the persona engines install the store-backed notifier, so a comment
// on alice's post persists a post.commented row into ALICE's store —
// and only hers (the For check keeps bob's engine from persisting
// someone else's alert when it ingests the same event). Before the
// fix the engine's default MemoryNotifier swallowed every
// notification, and fame6/fame7 measured zero for all personas.
func TestWorld_NotificationsPersist(t *testing.T) {
	cfg := &hyfsim.Config{
		TurnInterval: time.Millisecond,
		MaxTurns:     6,
		Personas: []hyfsim.PersonaConfig{
			{
				Name: "alice",
				Card: "a sim test persona",
				Script: []hyfsim.ScriptedAction{
					{Module: "post", Op: "create", Request: raw(`{"content":"alice's post","tags":["intro"]}`)},
				},
			},
			{Name: "bob", Card: "another sim test persona"},
		},
		SeedFollows: [][2]string{{"alice", "bob"}, {"bob", "alice"}},
	}
	runDir := tempRunDir(t)
	world, driver, log, err := hyfsim.PrepareRun(hyfsim.RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("PrepareRun: %v", err)
	}
	defer hyfsim.ShutdownRun(world, log)
	driver.Run(context.Background()) // alice's post lands

	alice := world.Persona("alice")
	bob := world.Persona("bob")

	// Alice's post id, through bob's feed (marks nothing).
	var feed struct {
		Posts []struct {
			Note struct {
				ID string `json:"id"`
			} `json:"note"`
		} `json:"posts"`
	}
	if err := bob.ActJSON(context.Background(), "post", "feed", map[string]any{"limit": 10, "tags": []string{"intro"}}, &feed); err != nil {
		t.Fatalf("bob feed read: %v", err)
	}
	var target string
	for _, p := range feed.Posts {
		target = p.Note.ID // alice's is the only post
	}
	if target == "" {
		t.Fatal("alice's post not in bob's feed")
	}

	if _, err := bob.Act(context.Background(), "comment", "create",
		json.RawMessage(fmt.Sprintf(`{"rootId":%q,"content":"nice post","agreement":0.5,"quality":0.5}`, target))); err != nil {
		t.Fatalf("bob comments: %v", err)
	}

	rows, err := alice.Store().Notifications().List(context.Background(), alice.Pubkey(), false, 10)
	if err != nil {
		t.Fatalf("list alice notifications: %v", err)
	}
	found := false
	for _, r := range rows {
		if r.Type == "post.commented" && r.ForPubkey == alice.Pubkey() {
			found = true
		}
	}
	if !found {
		t.Errorf("alice's store holds no post.commented row for her (got %+v)", rows)
	}

	// The For check: bob's engine ingested the same comment event, but
	// the notification concerns alice — bob's store must hold no
	// comment row for him.
	brows, err := bob.Store().Notifications().List(context.Background(), bob.Pubkey(), false, 10)
	if err != nil {
		t.Fatalf("list bob notifications: %v", err)
	}
	for _, r := range brows {
		if r.Type == "post.commented" {
			t.Errorf("bob's store persisted a comment notification not For bob: %+v", r)
		}
	}
}
