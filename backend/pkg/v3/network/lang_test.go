package network

import (
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

// LangFromEvent / LangFromNoteRaw (i18n ticket 03): the NIP-32
// self-reported language, read from both the merged spec's
// ISO-639-1 namespace and PR#2451's lang namespace, normalized to
// one representation on read (spec decision 4). The authoring side
// writes only "lang".
func TestLangFromEvent(t *testing.T) {
	cases := []struct {
		name string
		tags nostr.Tags
		want string
	}{
		{"lang namespace", nostr.Tags{{"L", "lang"}, {"l", "cs", "lang"}}, "cs"},
		{"legacy ISO-639-1", nostr.Tags{{"L", "ISO-639-1"}, {"l", "en", "ISO-639-1"}}, "en"},
		{"no L tag required", nostr.Tags{{"l", "cs", "lang"}}, "cs"},
		{"uppercase value normalized", nostr.Tags{{"l", "CS", "lang"}}, "cs"},
		{"region subtag passed through lowercased", nostr.Tags{{"l", "en-US", "lang"}}, "en-us"},
		{"unknown namespace ignored", nostr.Tags{{"l", "cs", "nonsense"}}, ""},
		{"no l tag at all", nostr.Tags{{"t", "go"}, {"L", "lang"}}, ""},
		{"empty value", nostr.Tags{{"l", "", "lang"}}, ""},
		{"bare l tag no namespace", nostr.Tags{{"l", "cs"}}, ""},
		{"first of several wins", nostr.Tags{{"l", "cs", "lang"}, {"l", "en", "lang"}}, "cs"},
		{"und means unspecified", nostr.Tags{{"l", "und", "lang"}}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			evt := nostr.Event{Tags: tc.tags}
			if got := LangFromEvent(&evt); got != tc.want {
				t.Fatalf("LangFromEvent = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLangFromNoteRaw_RoundTripsThroughRaw(t *testing.T) {
	evt := nostr.Event{
		ID:      "abc",
		Content: "Pojdme na pivo.",
		Tags:    nostr.Tags{{"L", "lang"}, {"l", "cs", "lang"}},
	}
	raw, _ := evt.MarshalJSON()
	if got := LangFromNoteRaw(raw); got != "cs" {
		t.Fatalf("LangFromNoteRaw = %q, want cs", got)
	}
	if got := LangFromNoteRaw(nil); got != "" {
		t.Fatalf("LangFromNoteRaw(nil) = %q, want empty", got)
	}
	if got := LangFromNoteRaw([]byte("not json")); got != "" {
		t.Fatalf("LangFromNoteRaw(garbage) = %q, want empty, not a panic", got)
	}
}

func TestLangTagsFor_EmitsTheAuthoringShape(t *testing.T) {
	if got := LangTagsFor(""); got != nil {
		t.Fatalf("LangTagsFor(empty) = %v, want nil (unspecified emits no tag)", got)
	}
	got := LangTagsFor("cs")
	if len(got) != 2 {
		t.Fatalf("LangTagsFor = %v, want the L/l pair", got)
	}
	if got[0][0] != "L" || got[0][1] != "lang" {
		t.Fatalf("L tag = %v", got[0])
	}
	if got[1][0] != "l" || got[1][1] != "cs" || got[1][2] != "lang" {
		t.Fatalf("l tag = %v", got[1])
	}
}

// NormalizeLang is the authoring-side gate (i18n ticket 03 scope 1):
// accept a syntactically plausible BCP-47 primary subtag, reject
// junk, normalize case. Not a full parser, by decision.
func TestNormalizeLang(t *testing.T) {
	cases := []struct{ in, want string }{
		{"cs", "cs"},
		{"CS", "cs"},
		{" cs ", "cs"},
		{"en-US", "en-us"},
		{"zh-Hant", "zh-hant"},
		{"EN-gb", "en-gb"},
		{"", ""},
		{"   ", ""},
		{"c", ""},              // too short for a primary subtag
		{"toolongsubtag", ""},  // > 8 chars
		{"czech!", ""},         // illegal characters
		{"with space", ""},     // a space is not a subtag separator
		{"123", ""},            // digits only is not a language
	}
	for _, tc := range cases {
		if got := NormalizeLang(tc.in); got != tc.want {
			t.Errorf("NormalizeLang(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
