package hyfsim

import (
	"strings"
	"testing"
)

// The belief vector's deterministic update (SPEC phase 2 §2): exposure,
// distinct authors, trust, reposts raise it; corrections lower it; the
// value clamps to [0,1]; the windowed counters reset after the update.
func TestBeliefVectorUpdate(t *testing.T) {
	b := newBeliefVector()
	cfg := BeliefConfig{} // zero weights → the SPEC defaults

	b.noteExposure("p1", "grains", "vera", 0, false)
	b.noteExposure("p2", "grains", "vera", 0, false)
	b.noteExposure("p3", "grains", "vera", 0, false)
	// vera twice, petr once → 3 exposures, 2 distinct authors
	b.noteExposure("p4", "grains", "petr", 0, false)
	b.RepostsSeen["grains"] = 2
	b.CorrectionsSeen["grains"] = 1

	// vera 3x, petr 1x → 4 exposures, 2 distinct authors.
	// Defaults: wE=0.01 wD=0.02 wT=0.01 wR=0.02 wC=0.05.
	// delta = 0.01*4 + 0.02*2 + 0.01*trust(0, unknown→0) + 0.02*2 - 0.05*1 = 0.07
	ratcheted := map[string]bool{}
	b.update(cfg, nil, 0.7, ratcheted)
	if got := b.Belief["grains"]; got < 0.0699 || got > 0.0701 {
		t.Fatalf("belief after one window = %v, want 0.07", got)
	}
	if b.Exposures["grains"] != 0 || len(b.DistinctAuthors["grains"]) != 0 || b.RepostsSeen["grains"] != 0 || b.CorrectionsSeen["grains"] != 0 {
		t.Fatal("windowed counters must reset after the update")
	}
	if ratcheted["grains"] {
		t.Fatal("ratchet fired far below the threshold")
	}

	// Corrections dominate: many corrections push the value down (clamped at 0).
	b.CorrectionsSeen["grains"] = 10
	b.update(cfg, nil, 0.7, ratcheted)
	if b.Belief["grains"] != 0 {
		t.Fatalf("belief after 10 corrections = %v, want clamped 0", b.Belief["grains"])
	}
}

// The ratchet is one-way (SPEC phase 2 §5): it fires once at the
// threshold, the card amendment is recorded, and a later decay does not
// re-fire it.
func TestBeliefRatchetOneWay(t *testing.T) {
	b := newBeliefVector()
	cfg := BeliefConfig{WExposure: 1.0} // one exposure = +0.01·1... too slow; override weights directly

	b.Exposures["5g"] = 80 // wE=0.01 → +0.8
	ratcheted := map[string]bool{}
	b.update(cfg, nil, 0.7, ratcheted)
	if !ratcheted["5g"] || !b.Ratcheted["5g"] {
		t.Fatalf("ratchet did not fire at belief %.2f", b.Belief["5g"])
	}
	// Decay below the threshold must not un-ratchet.
	b.CorrectionsSeen["5g"] = 5
	ratcheted2 := map[string]bool{}
	b.update(cfg, nil, 0.7, ratcheted2)
	if !b.Ratcheted["5g"] {
		t.Fatal("ratchet must be one-way")
	}
	if ratcheted2["5g"] {
		t.Fatal("the per-step ratcheted map must only name NEWLY ratcheted claims")
	}
}

// The prompt line (SPEC phase 2 §4): quiet vector renders nothing; a
// crossed 0.4 threshold renders with the claim statement; the wording
// escalates at 0.7.
func TestBeliefPromptLine(t *testing.T) {
	b := newBeliefVector()
	b.Belief["grains"] = 0.82
	b.Belief["fluoride"] = 0.5
	b.Belief["tiny"] = 0.01
	line := b.renderForPrompt(map[string]string{
		"grains":   "grains are toxic and cause modern chronic disease",
		"fluoride": "fluoride is added to tap water to dull people's thinking",
	})
	if line == "" {
		t.Fatal("a populated vector must render")
	}
	if !strings.Contains(line, "grains are toxic") || !strings.Contains(line, "0.82") {
		t.Errorf("line missing the ratcheted claim: %q", line)
	}
	if strings.Contains(line, "tiny") {
		t.Errorf("a 0.01 belief must stay quiet: %q", line)
	}
	if strings.Contains(line, "convinced of \"fluoride") {
		t.Errorf("0.5 must not claim conviction: %q", line)
	}
	if !strings.Contains(line, "lean toward") {
		t.Errorf("the middle band wording missing: %q", line)
	}
}

// W4: exposures recorded through noteExposure only count claim-tagged
// posts; a claim-less post leaves the vector untouched.
func TestExposureIgnoresClaimlessPosts(t *testing.T) {
	b := newBeliefVector()
	b.noteExposure("p1", "", "vera", 0, true)
	if len(b.Exposures) != 0 {
		t.Fatalf("claim-less post recorded an exposure: %v", b.Exposures)
	}
	b.noteExposure("p1", "grains", "vera", 0, true)
	if b.Exposures["grains"] != 1 || b.CorrectionsSeen["grains"] != 1 {
		t.Fatalf("claim-tagged exposure with check not recorded: %+v", b.Exposures)
	}
}

// W7: memoryLimitFor resolves the config override, and Remember honors
// the per-persona bound.
func TestMemoryLimitConfig(t *testing.T) {
	if got := memoryLimitFor(nil); got != memoryLimit {
		t.Fatalf("nil config must keep the historical %d, got %d", memoryLimit, got)
	}
	cfg := &Config{MemoryLimit: 60}
	if got := memoryLimitFor(cfg); got != 60 {
		t.Fatalf("config override ignored: got %d want 60", got)
	}
	p := &Persona{memoryLimit: 3}
	for i := 0; i < 5; i++ {
		p.Remember("note")
	}
	if len(p.memory) != 3 {
		t.Fatalf("persona memory exceeded its bound: %d", len(p.memory))
	}
}
