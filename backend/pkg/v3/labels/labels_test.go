package labels

import (
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

// TestBuildParseRoundTrip proves Build and Parse are inverses on the
// fields a label carries: whatever Build writes onto the wire, Parse
// reads back.
func TestBuildParseRoundTrip(t *testing.T) {
	createdAt := time.Unix(1700000000, 0)
	evt := Build("labeler", "target123", NamespaceUGC, "spam", "unsolicited link", createdAt)
	if evt.Kind != Kind {
		t.Fatalf("kind = %d, want %d", evt.Kind, Kind)
	}
	got := Parse(evt)
	want := Label{
		TargetID:      "target123",
		LabelerPubkey: "labeler",
		Namespace:     NamespaceUGC,
		Value:         "spam",
		Reason:        "unsolicited link",
		CreatedAt:     1700000000,
	}
	if got != want {
		t.Fatalf("Parse(Build(...)) = %+v, want %+v", got, want)
	}
}

// TestParseTakesTheLastTagOccurrence pins the full-loop rule: a
// third-party event carrying more than one e/l/L tag resolves
// last-wins, not first-wins.
func TestParseTakesTheLastTagOccurrence(t *testing.T) {
	evt := nostr.Event{
		PubKey:    "labeler",
		Kind:      Kind,
		CreatedAt: 1700000000,
		Tags: nostr.Tags{
			{"e", "first-target"},
			{"e", "last-target"},
			{"L", "ugc"},
			{"l", "first-value"},
			{"l", "last-value"},
		},
	}
	got := Parse(evt)
	if got.TargetID != "last-target" || got.Value != "last-value" {
		t.Fatalf("Parse = %+v, want the last tag occurrence to win", got)
	}
}

// TestParseSkipsShortTags proves a malformed tag (fewer than two
// elements) never panics or shifts the parse.
func TestParseSkipsShortTags(t *testing.T) {
	evt := nostr.Event{
		PubKey:    "labeler",
		Kind:      Kind,
		CreatedAt: 1700000000,
		Tags:      nostr.Tags{{"e"}, {"L", "ugc"}, {"l"}},
	}
	got := Parse(evt)
	if got.Namespace != "ugc" {
		t.Fatalf("namespace = %q, want ugc (short tags skipped)", got.Namespace)
	}
}

// TestValidNamespace pins the closed set: exactly three namespaces,
// everything else foreign.
func TestValidNamespace(t *testing.T) {
	for _, ns := range []string{NamespaceUGC, NamespaceAnnotation, NamespaceAppreciation} {
		if !ValidNamespace(ns) {
			t.Fatalf("ValidNamespace(%q) = false, want true", ns)
		}
	}
	for _, ns := range []string{"", "nsfw", "moderation", "UGC"} {
		if ValidNamespace(ns) {
			t.Fatalf("ValidNamespace(%q) = true, want false", ns)
		}
	}
}

// TestProfileBuildParseRoundTrip pins the wire shape (block-and-report
// ticket 02): a BuildForProfile event parses back with the p target
// filled, the e target empty, and the labeler/namespace/value/reason
// carried.
func TestProfileBuildParseRoundTrip(t *testing.T) {
	const subject = "subject-pubkey"
	evt := BuildForProfile(
		"labeler-pubkey", subject,
		NamespaceUGC, "spam", "the reason", time.Unix(1000, 0))
	if evt.Kind != Kind {
		t.Fatalf("kind = %d, want %d", evt.Kind, Kind)
	}
	parsed := Parse(evt)
	if parsed.TargetPubkey != subject {
		t.Fatalf("target pubkey = %q, want the subject's", parsed.TargetPubkey)
	}
	if parsed.TargetID != "" {
		t.Fatalf("target id = %q, want empty for a profile label", parsed.TargetID)
	}
	if parsed.LabelerPubkey != "labeler-pubkey" || parsed.Namespace != "ugc" ||
		parsed.Value != "spam" || parsed.Reason != "the reason" {
		t.Fatalf("parsed label = %+v, want the built fields back", parsed)
	}
}

// TestBothTargetsResolveAsPost pins the ambiguity rule
// (block-and-report ticket 02): a label carrying both an e and a p
// tag is the poster's ambiguity, resolved as post-target-wins — in
// both tag orders, since Parse resolves last-wins.
func TestBothTargetsResolveAsPost(t *testing.T) {
	cases := []nostr.Tags{
		{{"p", "person"}, {"e", "event"}},
		{{"e", "event"}, {"p", "person"}},
	}
	for i, tags := range cases {
		evt := nostr.Event{PubKey: "labeler", Kind: Kind}
		evt.Tags = append(tags, nostr.Tag{"L", "ugc"}, nostr.Tag{"l", "spam", "ugc"})
		parsed := Parse(evt)
		if parsed.TargetID != "event" {
			t.Fatalf("case %d: target id = %q, want the e target to win", i, parsed.TargetID)
		}
		if parsed.TargetPubkey != "" {
			t.Fatalf("case %d: target pubkey = %q, want empty (post-target-wins, never both)", i, parsed.TargetPubkey)
		}
	}
}
