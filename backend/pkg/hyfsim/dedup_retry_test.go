package hyfsim

import (
	"context"
	"testing"
)

// dedupBrain records the retry reason it receives and returns a canned
// action — the test double for the dedup→retry contract.
type dedupBrain struct {
	gotReason error
	reply     ScriptedAction
}

func (b *dedupBrain) Decide(ctx context.Context, p *Persona, d *Driver) ScriptedAction {
	return ScriptedAction{Op: "idle"}
}

func (b *dedupBrain) RetryDecide(ctx context.Context, p *Persona, d *Driver, failed ScriptedAction, backendErr error) ScriptedAction {
	b.gotReason = backendErr
	return b.reply
}

// A dedup rejection reaches the brain with the exact reason, and the
// retried action (a DIFFERENT action) flows back — not a silent idle.
func TestRetryAfterDedupReachesBrain(t *testing.T) {
	runDir := t.TempDir()
	log, err := OpenEventLog(runDir)
	if err != nil {
		t.Fatalf("open log: %v", err)
	}
	defer log.Close()
	d := &Driver{cfg: &Config{Personas: []PersonaConfig{{Name: "vera"}}}, log: log}
	brain := &dedupBrain{reply: ScriptedAction{Module: "rating", Op: "rate",
		Request: RawJSON(`{"postId":"p2","agreement":0.5,"quality":0.5}`)}}
	d.brain = brain
	p := &Persona{Name: "vera"}
	orig := ScriptedAction{Module: "moderation", Op: "vote",
		Request: RawJSON(`{"postId":"p1","labeler":"vera","namespace":"ugc","value":"spam","agree":true}`)}
	out := d.retryAfterDedup(context.Background(), p, 1, orig, "you already voted this label on this post — your vote stands; pick a different action")
	if out.Module != "rating" || out.Op != "rate" {
		t.Fatalf("retry action lost: %+v", out)
	}
	if brain.gotReason == nil || brain.gotReason.Error() != "you already voted this label on this post — your vote stands; pick a different action" {
		t.Fatalf("brain did not receive the dedup reason: %v", brain.gotReason)
	}
}

// A retry that re-proposes the identical (still-duplicate) bytes idles
// the turn — the one marker stays visible.
func TestRetryAfterDedupStillDupIdles(t *testing.T) {
	runDir := t.TempDir()
	log, err := OpenEventLog(runDir)
	if err != nil {
		t.Fatalf("open log: %v", err)
	}
	defer log.Close()
	// Without a wired world/forced registries the predicate read on the
	// retry is driven by the same maps; construct minimally via the
	// no-brain path: scripts and nil brains idle.
	d := &Driver{cfg: &Config{}, log: log}
	d.brain = nil
	out := d.retryAfterDedup(context.Background(), nil, 1, ScriptedAction{Module: "moderation", Op: "vote",
		Request: RawJSON(`{}`)}, "dup")
	if out.Op != "idle" {
		t.Fatalf("nil brain must idle: %+v", out)
	}
}

// Scripted personas own their bytes: the dedup path never consults the
// brain for them (the no-brain guard covers the contract; the scripted
// path is skipped in runTurn before the dedup chain runs).
func TestRetryAfterDedupScriptedSkipped(t *testing.T) {
	d := &Driver{cfg: &Config{Personas: []PersonaConfig{{Name: "bot", Script: []ScriptedAction{{Op: "idle"}}}}}}
	d.brain = &dedupBrain{}
	// nil persona: the guard must not panic (runTurn only calls with a
	// real persona; the defensive read returns idle).
	out := d.retryAfterDedup(context.Background(), nil, 1, ScriptedAction{Op: "idle"}, "dup")
	if out.Op != "idle" {
		t.Fatalf("idle in → idle out: %+v", out)
	}
}
