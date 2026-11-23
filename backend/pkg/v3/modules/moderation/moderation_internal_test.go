// In-package tests for the effect base set's pure helpers — the value
// table, the vote scaling curve, and the apply rule. The behavioral
// half of each rides the engine-driven tests in moderation_test.go and
// the feed tests in the post module's suite.
package moderation

import (
	"reflect"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func TestModerationLabelSubscriptionScopesRelayFilterByNamespace(t *testing.T) {
	subs := (&Moderation{}).Subscriptions()
	if len(subs) == 0 || subs[0].Name != "moderation-labels" {
		t.Fatalf("subscriptions = %+v, want moderation-labels first", subs)
	}
	filter := subs[0].Filter(module.Context{})
	want := []string{NamespaceUGC, NamespaceAnnotation, NamespaceAppreciation}
	if got := filter.Tags["L"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("wire #L values = %v, want %v", got, want)
	}

	label := func(namespace string) *nostr.Event {
		return &nostr.Event{Kind: KindLabel, Tags: nostr.Tags{{"L", namespace}, {"l", "spam", namespace}}}
	}
	if !filter.Matches(label(NamespaceUGC)) {
		t.Fatal("hyfae's own namespace must match the relay filter")
	}
	if filter.Matches(label("foreign-app")) {
		t.Fatal("a foreign namespace must be excluded before ingestion")
	}
}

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
	quiet := &tallyRow{applied: AppliedLabel{Tally: labelPromptP - 0.01}}
	if appliesTally(quiet) {
		t.Fatal("a tally below the prompt floor must not apply")
	}
	// The middle tier: prompted, never applied.
	middle := &tallyRow{applied: AppliedLabel{Tally: labelPromptP}}
	if appliesTally(middle) {
		t.Fatal("a prompt-tier tally must not apply")
	}
	// Confidence in the value applies — with a scored believer behind
	// it AND the cross-camp gate satisfied (network-resilience ticket
	// 03: one camp's word must not act alone — the believer must carry
	// a habitually-disagreeing pair, or be the viewer's own voice).
	// Ticket 11's original believer gate still holds: the same tally
	// without any believer is a pure-BoD row and stays un-appliable
	// however high it climbs.
	vote := &tallyRow{applied: AppliedLabel{Tally: labelApplyP}, scoredBeliever: true, crossCampBelievers: true}
	if !appliesTally(vote) {
		t.Fatal("a tally at the apply cut with a cross-camp believer must apply")
	}
	oneCamp := &tallyRow{applied: AppliedLabel{Tally: labelApplyP}, scoredBeliever: true}
	if appliesTally(oneCamp) {
		t.Fatal("a one-camp believer without a disagreeing pair must not apply")
	}
	ownVoice := &tallyRow{applied: AppliedLabel{Tally: labelApplyP}, scoredBeliever: true, viewerBeliever: true}
	if !appliesTally(ownVoice) {
		t.Fatal("the viewer's own voice applies without a pair")
	}
	bodOnly := &tallyRow{applied: AppliedLabel{Tally: labelApplyP + 0.3}}
	if appliesTally(bodOnly) {
		t.Fatal("a pure benefit-of-the-doubt row must never apply, whatever its tally")
	}
	// The author's own-content claim applies without trust.
	self := &tallyRow{applied: AppliedLabel{Tally: 0, SelfLabel: true}}
	if !appliesTally(self) {
		t.Fatal("a self-label must apply outright")
	}
}
