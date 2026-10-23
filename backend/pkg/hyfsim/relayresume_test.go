package hyfsim

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// TestRelayResumeKeepsFollowGraph asks the question the first full
// relay LLM run could not answer cleanly: a run collided with a second
// copy of itself on the same directory, and the survivor reported
// coverage 0/0 for all fifty personas after 2950 turns — an empty
// follow graph. Was that the collision trashing the stores, or does a
// resumed relay world genuinely boot without the seed follow sets
// (the fresh path applies them; resume relies on store hydration)?
// One scripted run, shut down, resumed, coverage read on the resumed
// world: totalFollows must survive the restart or the sim cannot be
// resumed on the fabric at all.
func TestRelayResumeKeepsFollowGraph(t *testing.T) {
	cfg := &Config{
		Net:           "relay",
		Relays:        2,
		MaxTurns:      1,
		TurnInterval:  5 * time.Millisecond,
		SnapshotEvery: 1000, // no snapshots needed; keep the dir lean
		Personas: []PersonaConfig{
			{Name: "alice", Card: "resume test"},
			{Name: "bob", Card: "resume test"},
		},
		SeedFollows: [][2]string{{"alice", "bob"}},
	}
	runDir := t.TempDir()

	world, driver, log, err := PrepareRun(RunConfig{Config: cfg, RunDir: runDir})
	if err != nil {
		t.Fatalf("fresh PrepareRun: %v", err)
	}
	driver.Run(context.Background())
	cov := func(p *Persona) (int, int) {
		var c struct {
			TotalFollows     int `json:"totalFollows"`
			ReachableFollows int `json:"reachableFollows"`
		}
		if err := p.ActJSON(context.Background(), "rendezvous", "coverage.get", nil, &c); err != nil {
			t.Fatalf("coverage.get: %v", err)
		}
		return c.TotalFollows, c.ReachableFollows
	}
	total0, reach0 := cov(world.Persona("alice"))
	ShutdownRun(world, log)
	if total0 != 1 {
		t.Fatalf("pre-restart coverage = %d/%d, want the seed edge to read 1 total", reach0, total0)
	}

	// Resume: state.json is on disk, so PrepareRun takes the resumed
	// path (no seedFollows). The question is what the store hands back.
	cfg2 := *cfg
	world2, _, _, err := PrepareRun(RunConfig{Config: &cfg2, RunDir: runDir})
	if err != nil {
		t.Fatalf("resume PrepareRun: %v", err)
	}
	defer world2.Shutdown()
	total1, reach1 := cov(world2.Persona("alice"))
	t.Logf("resume coverage: total %d reachable %d (pre-restart %d/%d)", total1, reach1, reach0, total0)
	if total1 != 1 {
		t.Fatalf("resumed coverage = %d/%d: the follow set did not survive a relay-mode resume — resumed runs would measure a graphless world", reach1, total1)
	}
	// The outbox fact is stored as a kind:10002 the node publishes at
	// seed time; whether the resumed view re-learns it from the store
	// is the second half of resume fidelity. Record, don't overspecify:
	// reachable 0 after resume means addressing must re-converge, the
	// follow edge itself is the hard requirement above.
	if reach1 == 0 {
		t.Logf("resumed view lost the seeded outbox fact (reachable 0) — addressing re-converges only on the next follow-set change")
	}

	// The resumed pump must still deliver: bob posts, alice (following
	// bob in the store) must see it once any replan happens. The fresh
	// resume has no follow-set change to trigger one, so this asserts
	// only the store-level edge for now — delivery through a resumed
	// fabric is production's replan-trigger question, not resume's.
	var created struct {
		Note struct {
			ID string `json:"id"`
		} `json:"note"`
	}
	resp, err := world2.Persona("bob").Act(context.Background(), "post", "create",
		jsonBytes(t, map[string]any{"content": "posted after the resume", "tags": []string{"sim"}}))
	if err != nil {
		t.Fatalf("bob post on resumed world: %v", err)
	}
	if err := json.Unmarshal(resp, &created); err != nil || created.Note.ID == "" {
		t.Fatalf("bob post response %s: %v", resp, err)
	}
	// The edge exists in alice's hydrated follow set: Following(self)
	// is exactly what a replan would plan against.
	following := world2.Persona("alice").stack.follows.Following(world2.Persona("alice").Pubkey())
	found := false
	for _, pk := range following {
		if pk == world2.Persona("bob").Pubkey() {
			found = true
		}
	}
	if !found {
		t.Fatal("resumed follow module does not list bob despite coverage 1 — coverage and follow module disagree")
	}
}
