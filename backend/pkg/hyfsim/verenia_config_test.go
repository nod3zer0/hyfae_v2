package hyfsim

import (
	"testing"
)

// The Verenia phase-1 config loads through the sim's own loader and its
// scripted beats pass the engine's action validation - the run's own
// preflight, pinned so a config edit cannot silently drift the arm shapes.
func TestVereniaPhase1ConfigLoadsAndValidates(t *testing.T) {
	cfg, err := LoadConfig("../../cmd/hyfsim/verenia-phase1.yaml")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cfg.Personas) != 51 {
		t.Fatalf("personas = %d, want 51", len(cfg.Personas))
	}
	if cfg.Clock != ClockVirtual {
		t.Fatalf("clock = %q, want virtual", cfg.Clock)
	}
	if cfg.MaxTurns != 2000 {
		t.Fatalf("maxTurns = %d, want 2000", cfg.MaxTurns)
	}
	if cfg.LLM.MaxConcurrent != 1 {
		t.Fatalf("llm.maxConcurrent = %d, want 1", cfg.LLM.MaxConcurrent)
	}
	space, err := BuildActionSpace(moduleRegistered())
	if err != nil {
		t.Fatalf("build action space: %v", err)
	}
	if err := space.ValidateScript(cfg); err != nil {
		t.Fatalf("validate script: %v", err)
	}
	// The no-guards arm strips the rank block; the trust arms keep it.
	ng, err := LoadConfig("../../cmd/hyfsim/verenia-phase1-noguards.yaml")
	if err != nil {
		t.Fatalf("load noguards: %v", err)
	}
	if ng.Controls.FeedRank == nil || *ng.Controls.FeedRank {
		t.Fatalf("noguards feedRank must be false")
	}
	tf, err := LoadConfig("../../cmd/hyfsim/verenia-phase1-trustflags.yaml")
	if err != nil {
		t.Fatalf("load trustflags: %v", err)
	}
	if tf.Controls.ModerationEffects == nil || !*tf.Controls.ModerationEffects {
		t.Fatalf("trustflags moderationEffects must be true")
	}
	if err := space.ValidateScript(ng); err != nil {
		t.Fatalf("validate noguards: %v", err)
	}
	if err := space.ValidateScript(tf); err != nil {
		t.Fatalf("validate trustflags: %v", err)
	}

	subscribed := 0
	for _, b := range cfg.Beats {
		if b.Action != nil && b.Action.Module == "retention" && b.Action.Op == "interest.set" {
			subscribed++
		}
	}
	if subscribed != 20 {
		t.Fatalf("pre-seed subscription beats = %d, want 20", subscribed)
	}
	echo, comments, reposts := 0, 0, 0
	for _, b := range cfg.Beats {
		if b.Post != nil && b.Post.ClaimID != "" && b.Post.Author != "dan" && b.Post.Author != "filip" && b.Post.Author != "bohumil" {
			echo++
		}
		if b.Action != nil && b.Action.Module == "comment" {
			comments++
		}
		if b.Action != nil && b.Action.Module == "post" && b.Action.Op == "repost" {
			reposts++
		}
	}
	if echo != 18 || comments != 18 || reposts != 18 {
		t.Fatalf("carrier layers echo=%d comments=%d reposts=%d, want 18 each", echo, comments, reposts)
	}
}
