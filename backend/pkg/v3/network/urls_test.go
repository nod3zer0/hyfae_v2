package network

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

// Objects feature (.scratch/objects/spec.md): light URL normalization is
// the whole identity rule for link objects — two spellings of one
// resource must be one object, and everything that is not an absolute
// http(s) URL must never become one.
func TestNormalizeURL(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"not a url", "hello world", ""},
		{"bare domain is not a link", "example.com/a", ""},
		{"ftp scheme rejected", "ftp://example.com/file", ""},
		{"schemeless scheme rejected", "javascript:alert(1)", ""},
		{"plain kept", "https://example.com/a", "https://example.com/a"},
		{"host lowercased", "https://EXAMPLE.com/A", "https://example.com/A"},
		{"scheme lowercased", "HTTP://example.com/", "http://example.com"},
		{"default port dropped", "https://example.com:443/a", "https://example.com/a"},
		{"http default port dropped", "http://example.com:80/a", "http://example.com/a"},
		{"non-default port kept", "https://example.com:8443/a", "https://example.com:8443/a"},
		{"trailing slash on empty path dropped", "https://example.com/", "https://example.com"},
		{"trailing slash on real path kept", "https://example.com/a/", "https://example.com/a/"},
		{"query untouched", "https://example.com/a?b=c&d=e", "https://example.com/a?b=c&d=e"},
		{"fragment dropped", "https://example.com/a#section", "https://example.com/a"},
		{"path case preserved", "https://example.com/Wiki/Page", "https://example.com/Wiki/Page"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := NormalizeURL(tc.in); got != tc.want {
				t.Fatalf("NormalizeURL(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestExtractURLs(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    []string
	}{
		{"none", "just words", nil},
		{"one", "see https://example.com/a.", []string{"https://example.com/a"}},
		{"sentence punctuation trimmed", "read https://example.com/a, then this", []string{"https://example.com/a"}},
		{"parenthesized link", "(https://example.com/a)", []string{"https://example.com/a"}},
		{"bare domain skipped", "visit example.com/foo today", nil},
		{"dedup and first occurrence order",
			"https://b.example first https://a.example https://b.example",
			[]string{"https://b.example", "https://a.example"}},
		{"same resource one spelling", "https://EXAMPLE.com:443 https://example.com/", []string{"https://example.com"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ExtractURLs(tc.content)
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("ExtractURLs(%q) = %v, want %v", tc.content, got, tc.want)
			}
		})
	}
}

// Round-trip: an event's r tags re-read as the same normalized URL list,
// both from the live event and from its stored raw form — the two paths
// that must never drift (the Media rule).
func TestURLsFromEventRoundTrip(t *testing.T) {
	evt := nostr.Event{
		PubKey:  "abc",
		Kind:    1,
		Content: "see https://example.com/a",
		Tags: nostr.Tags{
			nostr.Tag{"t", "go"},
			nostr.Tag{"r", "https://EXAMPLE.com:443/a/"},
			nostr.Tag{"r", "https://example.com/b"},
			nostr.Tag{"r", "not-a-url"},
		},
	}
	note := NoteFromEvent(evt)
	want := []string{"https://example.com/a/", "https://example.com/b"}
	if !reflect.DeepEqual(note.URLs, want) {
		t.Fatalf("NoteFromEvent URLs = %v, want %v", note.URLs, want)
	}
	raw, err := json.Marshal(evt)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if got := URLsFromNoteRaw(raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("URLsFromNoteRaw = %v, want %v", got, want)
	}
	if got := URLsFromNoteRaw(nil); got != nil {
		t.Fatalf("URLsFromNoteRaw(nil) = %v, want nil", got)
	}
}
