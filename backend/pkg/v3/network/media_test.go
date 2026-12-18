package network

import (
	"reflect"
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

func TestImetaTagRoundTrip(t *testing.T) {
	m := MediaAttachment{
		URL:          "https://cdn.example/img.jpg",
		CID:          "bafybeigd",
		FallbackURLs: []string{"https://mirror-one.example/img.jpg", "https://mirror-two.example/img.jpg"},
		SHA256:       "abc123",
		MIMEType:     "image/jpeg",
		Width:        800,
		Height:       600,
		Blurhash:     "LEHV6nWB2yk8pyo0adR*.7kCMdnj",
	}
	tag := MediaToImetaTag(m)
	if len(tag) < 2 || tag[0] != "imeta" {
		t.Fatalf("MediaToImetaTag produced %v, want an imeta tag", tag)
	}
	got, ok := ImetaTagToMedia(tag)
	if !ok {
		t.Fatalf("ImetaTagToMedia(%v) returned ok=false", tag)
	}
	if !reflect.DeepEqual(got, m) {
		t.Errorf("round trip mismatch:\n got %+v\nwant %+v", got, m)
	}
}

func TestImetaTagToMediaReturnsFalseForNonImeta(t *testing.T) {
	for _, tag := range []nostr.Tag{
		{},
		{"e", "abc"},
		{"imeta"},
	} {
		if _, ok := ImetaTagToMedia(tag); ok {
			t.Errorf("ImetaTagToMedia(%v) = ok, want false", tag)
		}
	}
}

func TestImetaTagToMediaMinimalNIP92Only(t *testing.T) {
	tag := nostr.Tag{"imeta", "url https://x/y.jpg", "m image/jpeg"}
	got, ok := ImetaTagToMedia(tag)
	if !ok {
		t.Fatal("ImetaTagToMedia(minimal NIP-92) returned !ok")
	}
	if got.URL != "https://x/y.jpg" || got.MIMEType != "image/jpeg" {
		t.Errorf("decoded %+v, want URL+MIMEType only", got)
	}
	if got.CID != "" || len(got.FallbackURLs) != 0 || got.SHA256 != "" {
		t.Errorf("P2P fields unexpectedly populated: %+v", got)
	}
}

// A tag with only the P2P extension (no URL) is still fetchable —
// Hyfae-only clients must honor it as a p2p-first attachment.
func TestImetaTagToMediaCIDOnlyIsAccepted(t *testing.T) {
	tag := nostr.Tag{"imeta", "cid bafyonlycid", "m application/pdf"}
	got, ok := ImetaTagToMedia(tag)
	if !ok {
		t.Fatal("ImetaTagToMedia(CID-only) returned !ok")
	}
	if got.CID != "bafyonlycid" || got.MIMEType != "application/pdf" {
		t.Errorf("decoded %+v, want CID+MIMEType", got)
	}
}

// No address at all (no url, no cid) cannot be fetched, so the tag is
// treated as absent rather than as a zero-value attachment.
func TestImetaTagToMediaWithoutAddressIsRejected(t *testing.T) {
	tag := nostr.Tag{"imeta", "m image/jpeg"}
	if _, ok := ImetaTagToMedia(tag); ok {
		t.Error("ImetaTagToMedia(no address) = ok, want false")
	}
}

func TestMediaFromNoteRawRoundTrip(t *testing.T) {
	evt := nostr.Event{
		PubKey:    "a",
		Kind:      1,
		Content:   "hi",
		CreatedAt: nostr.Now(),
		Tags: nostr.Tags{
			{"t", "golang"},
			{"imeta", "url https://x/a.jpg", "m image/jpeg"},
			{"imeta", "cid bafyvid", "m video/mp4", "fallback ygg://x/vid.mp4", "dim 640x480"},
		},
	}
	raw, _ := evt.MarshalJSON()
	got := MediaFromNoteRaw(raw)
	if len(got) != 2 {
		t.Fatalf("MediaFromNoteRaw returned %d attachments, want 2", len(got))
	}
	if got[0].URL != "https://x/a.jpg" || got[0].MIMEType != "image/jpeg" {
		t.Errorf("attachment 0 = %+v", got[0])
	}
	if got[1].CID != "bafyvid" || len(got[1].FallbackURLs) != 1 || got[1].FallbackURLs[0] != "ygg://x/vid.mp4" || got[1].Width != 640 || got[1].Height != 480 {
		t.Errorf("attachment 1 = %+v", got[1])
	}
}

func TestMediaFromNoteRawOnEmptyOrGarbageReturnsNil(t *testing.T) {
	for _, raw := range [][]byte{nil, {}, []byte("not json at all"), []byte(`{"unrelated":true}`)} {
		if got := MediaFromNoteRaw(raw); len(got) != 0 {
			t.Errorf("MediaFromNoteRaw(%q) = %v, want empty", raw, got)
		}
	}
}
