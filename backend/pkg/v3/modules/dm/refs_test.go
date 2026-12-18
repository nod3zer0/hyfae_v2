package dm

import (
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"
)

func TestNormalizeRefsDeduplicatesAndRequiresEventPointers(t *testing.T) {
	id := strings.Repeat("01", 32)
	author := strings.Repeat("02", 32)
	eventRef, err := nip19.EncodeEvent(id, []string{"wss://relay.example"}, author)
	if err != nil {
		t.Fatal(err)
	}
	profileRef, err := nip19.EncodePublicKey(author)
	if err != nil {
		t.Fatal(err)
	}
	got, err := normalizeRefs([]string{" " + eventRef + " ", eventRef, ""})
	if err != nil {
		t.Fatalf("normalizeRefs: %v", err)
	}
	if len(got) != 1 || got[0] != eventRef {
		t.Fatalf("normalizeRefs = %q, want one canonical event ref", got)
	}
	if _, err := normalizeRefs([]string{profileRef}); err == nil {
		t.Fatal("a profile pointer was accepted as an event reference")
	}
	if _, err := normalizeRefs([]string{"nevent1not-a-checksum"}); err == nil {
		t.Fatal("a malformed event pointer was accepted")
	}
	if _, err := normalizeRefs(make([]string, maxDMRefs+1)); err == nil {
		t.Fatal("an unbounded reference list was accepted")
	}
}

func TestRefsFromTagsIgnoresUnrelatedTags(t *testing.T) {
	got := refsFromTags(nostr.Tags{{"p", "author"}, {"hyfae-ref", "one"}, {"hyfae-ref"}})
	if len(got) != 1 || got[0] != "one" {
		t.Fatalf("refsFromTags = %q", got)
	}
}
