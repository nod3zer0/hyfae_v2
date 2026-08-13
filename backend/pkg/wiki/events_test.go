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
