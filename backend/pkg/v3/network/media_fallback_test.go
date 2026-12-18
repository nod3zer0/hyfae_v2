package network

import (
	"reflect"
	"strings"
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

func TestImetaFallbacksPreserveOrderAndBoundTheList(t *testing.T) {
	tag := nostr.Tag{
		"imeta", "cid bafyimage",
		"fallback https://one.example/blob",
		"fallback https://two.example/blob",
		"fallback https://one.example/blob",
		"fallback  https://three.example/blob  ",
	}
	got, ok := ImetaTagToMedia(tag)
	if !ok {
		t.Fatal("imeta with CID and fallbacks was rejected")
	}
	want := []string{"https://one.example/blob", "https://two.example/blob", "https://three.example/blob"}
	if !reflect.DeepEqual(got.FallbackURLs, want) {
		t.Fatalf("fallbacks = %q, want %q", got.FallbackURLs, want)
	}
	encoded := MediaToImetaTag(got)
	if !reflect.DeepEqual(encoded, nostr.Tag{
		"imeta", "cid bafyimage",
		"fallback https://one.example/blob",
		"fallback https://two.example/blob",
		"fallback https://three.example/blob",
	}) {
		t.Fatalf("encoded tag = %v", encoded)
	}
}

func TestNormalizeMediaFallbacksCapsAndRejectsOversizedInputs(t *testing.T) {
	urls := []string{"", "https://1.example/x", "https://2.example/x", "https://3.example/x", "https://4.example/x", "https://5.example/x", strings.Repeat("x", 2049)}
	got := NormalizeMediaFallbacks(urls)
	if len(got) != maxMediaFallbacks || got[len(got)-1] != "https://4.example/x" {
		t.Fatalf("NormalizeMediaFallbacks = %q, want first %d valid URLs", got, maxMediaFallbacks)
	}
}
