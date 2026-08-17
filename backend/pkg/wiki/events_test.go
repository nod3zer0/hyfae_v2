package wiki

import (
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

func TestBuildParseWikiArticle_RoundTrip(t *testing.T) {
	cases := []struct {
		name string
		a    WikiArticle
	}{
		{
			name: "minimal",
			a:    WikiArticle{DTag: "bitcoin"},
		},
		{
			name: "with title",
			a:    WikiArticle{DTag: "bitcoin", Title: "Bitcoin"},
		},
		{
			name: "with fork",
			a: WikiArticle{
				DTag:  "bitcoin",
				Title: "Bitcoin",
				ForkOf: &EventCoordinate{
					EventID:   "parent-event-id",
					AuthorPub: "parent-author-pub",
					DTag:      "bitcoin",
				},
			},
		},
		{
			name: "with defer",
			a: WikiArticle{
				DTag: "bitcoin",
				DeferOf: &EventCoordinate{
					EventID:   "canonical-event-id",
					AuthorPub: "canonical-author-pub",
					DTag:      "bitcoin",
				},
			},
		},
		{
			name: "with source post",
			a:    WikiArticle{DTag: "bitcoin", SourcePostID: "post123"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.a.Content = "some **markdown** content"
			evt := BuildWikiArticle(tc.a)
			evt.PubKey = "author-pub"
			evt.ID = "event-id"

			got, err := ParseWikiArticle(&evt)
			if err != nil {
				t.Fatalf("ParseWikiArticle: %v", err)
			}

			if got.DTag != tc.a.DTag {
				t.Errorf("DTag = %q, want %q", got.DTag, tc.a.DTag)
			}
			if got.Title != tc.a.Title {
				t.Errorf("Title = %q, want %q", got.Title, tc.a.Title)
			}
			if got.Content != tc.a.Content {
				t.Errorf("Content = %q, want %q", got.Content, tc.a.Content)
			}
			if got.AuthorPub != "author-pub" {
				t.Errorf("AuthorPub = %q, want %q", got.AuthorPub, "author-pub")
			}
			if got.SourcePostID != tc.a.SourcePostID {
				t.Errorf("SourcePostID = %q, want %q", got.SourcePostID, tc.a.SourcePostID)
			}
			if tc.a.ForkOf != nil {
				if got.ForkOf == nil {
					t.Fatal("expected ForkOf to be set")
				}
				if got.ForkOf.EventID != tc.a.ForkOf.EventID || got.ForkOf.AuthorPub != tc.a.ForkOf.AuthorPub || got.ForkOf.DTag != tc.a.ForkOf.DTag {
					t.Errorf("ForkOf = %+v, want %+v", got.ForkOf, tc.a.ForkOf)
				}
			} else if got.ForkOf != nil {
				t.Errorf("expected ForkOf to be nil, got %+v", got.ForkOf)
			}
			if tc.a.DeferOf != nil {
				if got.DeferOf == nil {
					t.Fatal("expected DeferOf to be set")
				}
				if got.DeferOf.EventID != tc.a.DeferOf.EventID || got.DeferOf.AuthorPub != tc.a.DeferOf.AuthorPub || got.DeferOf.DTag != tc.a.DeferOf.DTag {
					t.Errorf("DeferOf = %+v, want %+v", got.DeferOf, tc.a.DeferOf)
				}
			} else if got.DeferOf != nil {
				t.Errorf("expected DeferOf to be nil, got %+v", got.DeferOf)
			}
		})
	}
}

func TestParseWikiArticle_MissingDTag(t *testing.T) {
	evt := nostr.Event{Kind: KindWikiArticle, Content: "no d tag here"}
	if _, err := ParseWikiArticle(&evt); err == nil {
		t.Fatal("expected error for missing d tag")
	}
}

func TestParseWikiArticle_WrongKind(t *testing.T) {
	evt := nostr.Event{Kind: 1, Tags: nostr.Tags{{"d", "bitcoin"}}}
	if _, err := ParseWikiArticle(&evt); err == nil {
		t.Fatal("expected error for wrong kind")
	}
}

func TestNormalizeSlug(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"simple title", "Bitcoin", "bitcoin"},
		{"spaces and punctuation", "Hello, World! Foo", "hello-world-foo"},
		{"leading/trailing whitespace", "  spaced out  ", "spaced-out"},
		{"multiple separators collapse", "a---b   c", "a-b-c"},
		{"mixed case", "MiXeD CaSe TiTlE", "mixed-case-title"},
		{"cjk passthrough", "比特币", "比特币"},
		{"cyrillic passthrough", "Биткойн", "биткойн"},
		{"leading/trailing dashes trimmed", "-already-dashed-", "already-dashed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizeSlug(tc.input); got != tc.want {
				t.Errorf("NormalizeSlug(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestBuildParseWikiEndorsement_RoundTrip(t *testing.T) {
	cases := []struct {
		name  string
		value WikiLabelValue
	}{
		{"endorse", WikiEndorse},
		{"debunk", WikiDebunk},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := WikiEndorsement{
				TargetEventID:    "target-event-id",
				TargetCoordinate: "30818:pubkey:bitcoin",
				Value:            tc.value,
				Reason:           "because reasons",
			}
			evt := BuildWikiEndorsement(e)
			evt.PubKey = "labeler-pub"
			evt.ID = "endorsement-event-id"

			got, err := ParseWikiEndorsement(&evt)
			if err != nil {
				t.Fatalf("ParseWikiEndorsement: %v", err)
			}
			if got.TargetEventID != e.TargetEventID {
				t.Errorf("TargetEventID = %q, want %q", got.TargetEventID, e.TargetEventID)
			}
			if got.TargetCoordinate != e.TargetCoordinate {
				t.Errorf("TargetCoordinate = %q, want %q", got.TargetCoordinate, e.TargetCoordinate)
			}
			if got.Value != e.Value {
				t.Errorf("Value = %q, want %q", got.Value, e.Value)
			}
			if got.Reason != e.Reason {
				t.Errorf("Reason = %q, want %q", got.Reason, e.Reason)
			}
			if got.LabelerPub != "labeler-pub" {
				t.Errorf("LabelerPub = %q, want %q", got.LabelerPub, "labeler-pub")
			}
		})
	}
}

// TestParseWikiEndorsement_DoesNotCrossParseTagRepair ensures a kind-1985 event
// published by pkg/twitter's postTagRepair (a different feature using the same kind
// under the "hyfae/tag-repair" namespace) is never misinterpreted as a wiki
// endorsement.
func TestParseWikiEndorsement_DoesNotCrossParseTagRepair(t *testing.T) {
	evt := nostr.Event{
		Kind: KindWikiEndorsement,
		Tags: nostr.Tags{
			{"e", "some-post-id"},
			{"L", "hyfae/tag-repair"},
			{"l", "bitcoin", "hyfae/tag-repair"},
		},
	}
	if _, err := ParseWikiEndorsement(&evt); err == nil {
		t.Fatal("expected error parsing a tag-repair event as a wiki endorsement")
	}
}

func TestParseWikiEndorsement_MissingTarget(t *testing.T) {
	evt := nostr.Event{
		Kind: KindWikiEndorsement,
		Tags: nostr.Tags{
			{"L", WikiEndorsementNamespace},
			{"l", "endorse", WikiEndorsementNamespace},
		},
	}
	if _, err := ParseWikiEndorsement(&evt); err == nil {
		t.Fatal("expected error for missing e (target) tag")
	}
}

func TestParseWikiEndorsement_InvalidValue(t *testing.T) {
	evt := nostr.Event{
		Kind: KindWikiEndorsement,
		Tags: nostr.Tags{
			{"e", "target"},
			{"L", WikiEndorsementNamespace},
			{"l", "not-a-real-value", WikiEndorsementNamespace},
		},
	}
	if _, err := ParseWikiEndorsement(&evt); err == nil {
		t.Fatal("expected error for invalid l value")
	}
}

func TestBuildParseWikiMergeRequest_RoundTrip(t *testing.T) {
	m := WikiMergeRequest{
		TargetCoordinate: EventCoordinate{AuthorPub: "target-author-pub", DTag: "bitcoin"},
		BaseEventID:      "base-event-id",
		ProposedEventID:  "proposed-event-id",
		Message:          "I fixed the intro section, please take a look",
	}
	evt := BuildWikiMergeRequest(m)
	evt.PubKey = "proposer-pub"
	evt.ID = "mr-event-id"

	got, err := ParseWikiMergeRequest(&evt)
	if err != nil {
		t.Fatalf("ParseWikiMergeRequest: %v", err)
	}
	if got.TargetCoordinate.AuthorPub != m.TargetCoordinate.AuthorPub || got.TargetCoordinate.DTag != m.TargetCoordinate.DTag {
		t.Errorf("TargetCoordinate = %+v, want %+v", got.TargetCoordinate, m.TargetCoordinate)
	}
	if got.BaseEventID != m.BaseEventID {
		t.Errorf("BaseEventID = %q, want %q", got.BaseEventID, m.BaseEventID)
	}
	if got.ProposedEventID != m.ProposedEventID {
		t.Errorf("ProposedEventID = %q, want %q", got.ProposedEventID, m.ProposedEventID)
	}
	if got.Message != m.Message {
		t.Errorf("Message = %q, want %q", got.Message, m.Message)
	}
	if got.ProposerPub != "proposer-pub" {
		t.Errorf("ProposerPub = %q, want %q", got.ProposerPub, "proposer-pub")
	}

	// The p tag (required by NIP-54 for the destination author) must point at the
	// target, not the proposer.
	foundP := false
	for _, tag := range evt.Tags {
		if len(tag) >= 2 && tag[0] == "p" {
			foundP = true
			if tag[1] != m.TargetCoordinate.AuthorPub {
				t.Errorf("p tag = %q, want target author %q", tag[1], m.TargetCoordinate.AuthorPub)
			}
		}
	}
	if !foundP {
		t.Fatal("expected a p tag pointing at the target author")
	}
}

func TestParseWikiMergeRequest_WrongKind(t *testing.T) {
	evt := nostr.Event{Kind: 1, Tags: nostr.Tags{{"a", "30818:pub:bitcoin"}}}
	if _, err := ParseWikiMergeRequest(&evt); err == nil {
		t.Fatal("expected error for wrong kind")
	}
}

func TestParseWikiMergeRequest_MissingTags(t *testing.T) {
	cases := []struct {
		name string
		tags nostr.Tags
	}{
		{"missing a tag", nostr.Tags{{"e", "base", "", "root"}, {"e", "proposed", "", "source"}}},
		{"missing base e tag", nostr.Tags{{"a", "30818:pub:bitcoin"}, {"e", "proposed", "", "source"}}},
		{"missing proposed e tag", nostr.Tags{{"a", "30818:pub:bitcoin"}, {"e", "base", "", "root"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			evt := nostr.Event{Kind: KindWikiMergeRequest, Tags: tc.tags}
			if _, err := ParseWikiMergeRequest(&evt); err == nil {
				t.Fatal("expected error for missing required tag")
			}
		})
	}
}

func TestBuildParseWikiMergeResponse_RoundTrip(t *testing.T) {
	cases := []struct {
		name    string
		accept  bool
		verdict string
	}{
		{"accept", true, "accept"},
		{"reject", false, "reject"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			evt := BuildWikiMergeResponse("mr-event-id", "proposer-pub", tc.accept)
			evt.PubKey = "responder-pub"
			evt.ID = "response-event-id"

			got, err := ParseWikiMergeResponse(&evt)
			if err != nil {
				t.Fatalf("ParseWikiMergeResponse: %v", err)
			}
			if got.MrEventID != "mr-event-id" {
				t.Errorf("MrEventID = %q, want %q", got.MrEventID, "mr-event-id")
			}
			if got.Verdict != tc.verdict {
				t.Errorf("Verdict = %q, want %q", got.Verdict, tc.verdict)
			}
			if got.ResponderPub != "responder-pub" {
				t.Errorf("ResponderPub = %q, want %q", got.ResponderPub, "responder-pub")
			}
		})
	}
}

func TestParseWikiMergeResponse_UnrecognizedContent(t *testing.T) {
	evt := nostr.Event{
		Kind:    KindReaction,
		Tags:    nostr.Tags{{"e", "mr-event-id"}, {"p", "proposer-pub"}},
		Content: "🎉", // a real reaction emoji, not our +/- accept/reject convention
	}
	if _, err := ParseWikiMergeResponse(&evt); err == nil {
		t.Fatal("expected error for unrecognized reaction content")
	}
}
