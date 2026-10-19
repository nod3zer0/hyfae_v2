// In-package tests for the effect base set's pure helpers — the value
// table, the vote scaling curve, and the apply rule. The behavioral
// half of each rides the engine-driven tests in moderation_test.go and
// the feed tests in the post module's suite.
package moderation

import "testing"

func TestEffectForBaseSet(t *testing.T) {
	cases := []struct {
		value string
		want  string
	}{
		{"spam", EffectHide},
		{"nsfw", EffectHide}, // the stakeholder's hide-set call, ADR 0030
		{"cw-spiders", EffectBlur},
		{"cw-holes", EffectBlur},
		{"cw-violence", EffectBlur},
		{"off-topic/golang", EffectDetach},
		{"off-topic/", EffectDetach}, // structured prefix wins, empty tag detaches nothing downstream
		{"well-sourced", EffectBadge},
		{"spoiler", EffectBadge},
		{"illegal", EffectBadge}, // not in the base set; ticket's "unknown → badge"
		{"", EffectBadge},
		// Value-keyed, not vocabulary-enumerated: tomorrow's coinage blurs.
		{"cw-whatever", EffectBlur},
	}
	for _, c := range cases {
		if got := effectFor(c.value); got != c.want {
			t.Errorf("effectFor(%q) = %q, want %q", c.value, got, c.want)
		}
	}
}

func TestForeignVoteScaleCurve(t *testing.T) {
	cases := []struct {
		voterTrust float64
		want       float64
	}{
		{flagThreshold, 0.55}, // the gate's floor lands at half a step plus a hair
		{0.5, 0.75},
		{0.9, 0.95},
		{1, 1},
		{1.5, 1},    // clamped: a vote never overlands a whole step
		{-0.5, 0.5}, // clamped: never below half
	}
	for _, c := range cases {
		// Tolerance, not equality: the halves and sums are float math.
		if got := foreignVoteScale(c.voterTrust); got-c.want > 1e-12 || c.want-got > 1e-12 {
			t.Errorf("foreignVoteScale(%v) = %v, want %v", c.voterTrust, got, c.want)
		}
	}
}

func TestTagAxisDisjointFromValueAxes(t *testing.T) {
	// The domain axis must never shadow a value axis: flag:spam scores
	// judgment about spam, flag:tag/spam judgment inside the spam topic.
	if tagAxis("spam") == valueTagFor("spam") {
		t.Fatalf("domain axis %q collides with the value axis", tagAxis("spam"))
	}
	if got := tagAxis("golang"); got != "flag:tag/golang" {
		t.Fatalf("tagAxis(golang) = %q, want flag:tag/golang", got)
	}
}

// valueTagFor mirrors the value axis spelling the tally reads, kept here
// so the collision test fails if either side's format string moves.
func valueTagFor(value string) string {
	return "flag:" + value
}

func TestAppliesTallyRule(t *testing.T) {
	// Below every line: invisible.
	quiet := &tallyRow{applied: AppliedLabel{Tally: 0.02}}
	if appliesTally(quiet) {
		t.Fatal("a 0.02 tally must not apply")
	}
	// The middle tier: prompted, never applied.
	middle := &tallyRow{applied: AppliedLabel{Tally: promptThreshold}}
	if appliesTally(middle) {
		t.Fatal("a prompt-tier tally must not apply")
	}
	// The weighted vote alone carries it.
	vote := &tallyRow{applied: AppliedLabel{Tally: flagThreshold}}
	if !appliesTally(vote) {
		t.Fatal("a tally at flagThreshold must apply")
	}
	// One trusted carrier applies outright (the preserved pre-ticket-02
	// rule), tally irrelevant.
	carrier := &tallyRow{applied: AppliedLabel{Tally: 0.01}, anyTrustedCarrier: true}
	if !appliesTally(carrier) {
		t.Fatal("a trusted carrier must apply outright")
	}
	// The author's own-content claim applies without trust.
	self := &tallyRow{applied: AppliedLabel{Tally: 0, SelfLabel: true}}
	if !appliesTally(self) {
		t.Fatal("a self-label must apply outright")
	}
}
