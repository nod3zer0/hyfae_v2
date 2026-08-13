package rendezvous

import (
	"strconv"
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

func TestWantEvent_RoundTrip(t *testing.T) {
	evt := BuildWantEvent("abc123")
	evt.PubKey = "requester1"
	evt.ID = "want1"

	q, err := ParseWantQuery(&evt)
	if err != nil {
		t.Fatalf("ParseWantQuery: %v", err)
	}
	if q.Type != WantTypeEvent {
		t.Fatalf("Type = %q, want %q", q.Type, WantTypeEvent)
	}
	if q.EventID != "abc123" {
		t.Fatalf("EventID = %q, want abc123", q.EventID)
	}
	if q.TTL != 300 {
		t.Fatalf("TTL = %d, want 300", q.TTL)
	}
	if q.AuthorPub != "requester1" || q.WantID != "want1" {
		t.Fatalf("AuthorPub/WantID not populated from event: %+v", q)
	}
	if q.Key() != "event:abc123" {
		t.Fatalf("Key() = %q, want event:abc123", q.Key())
	}
}

func TestWantAuthorRange_RoundTrip(t *testing.T) {
	evt := BuildWantAuthorRange("author1", 100, 200, "full")

	q, err := ParseWantQuery(&evt)
	if err != nil {
		t.Fatalf("ParseWantQuery: %v", err)
	}
	if q.Type != WantTypeAuthorRange {
		t.Fatalf("Type = %q, want %q", q.Type, WantTypeAuthorRange)
	}
	if q.Author != "author1" || q.Since != 100 || q.Until != 200 || q.Mode != "full" {
		t.Fatalf("unexpected parse result: %+v", q)
	}
	if want := "author-range:author1:100:200"; q.Key() != want {
		t.Fatalf("Key() = %q, want %q", q.Key(), want)
	}
}

func TestWantAuthorRange_OpenEnded(t *testing.T) {
	evt := BuildWantAuthorRange("author1", 100, 0, "refs")

	q, err := ParseWantQuery(&evt)
	if err != nil {
		t.Fatalf("ParseWantQuery: %v", err)
	}
	if q.Until != 0 {
		t.Fatalf("Until = %d, want 0 (open-ended)", q.Until)
	}
}

func TestWantTagRange_RoundTrip(t *testing.T) {
	evt := BuildWantTagRange("bitcoin", 100, 500)

	q, err := ParseWantQuery(&evt)
	if err != nil {
		t.Fatalf("ParseWantQuery: %v", err)
	}
	if q.Type != WantTypeTagRange {
		t.Fatalf("Type = %q, want %q", q.Type, WantTypeTagRange)
	}
	if q.Tag != "bitcoin" || q.Since != 100 || q.Until != 500 {
		t.Fatalf("unexpected parse result: %+v", q)
	}
	if q.Mode != "refs" {
		t.Fatalf("Mode = %q, want refs (tag-range is always refs)", q.Mode)
	}
}

func TestWantDTag_RoundTrip_Broadcast(t *testing.T) {
	evt := BuildWantDTag("bitcoin", "", 30818)

	q, err := ParseWantQuery(&evt)
	if err != nil {
		t.Fatalf("ParseWantQuery: %v", err)
	}
	if q.Type != WantTypeDTag {
		t.Fatalf("Type = %q, want %q", q.Type, WantTypeDTag)
	}
	if q.DTag != "bitcoin" || q.Kind != 30818 || q.Author != "" {
		t.Fatalf("unexpected parse result: %+v", q)
	}
}

func TestWantDTag_RoundTrip_AuthorScoped(t *testing.T) {
	evt := BuildWantDTag("bitcoin", "some-author-pub", 30818)

	q, err := ParseWantQuery(&evt)
	if err != nil {
		t.Fatalf("ParseWantQuery: %v", err)
	}
	if q.DTag != "bitcoin" || q.Kind != 30818 || q.Author != "some-author-pub" {
		t.Fatalf("unexpected parse result: %+v", q)
	}
}

func TestWantDTag_Key_UniquePerKindDTagAuthor(t *testing.T) {
	broadcast := WantQuery{Type: WantTypeDTag, DTag: "bitcoin", Kind: 30818}
	scoped := WantQuery{Type: WantTypeDTag, DTag: "bitcoin", Kind: 30818, Author: "author-a"}
	otherDTag := WantQuery{Type: WantTypeDTag, DTag: "ethereum", Kind: 30818}

	if broadcast.Key() == scoped.Key() {
		t.Fatalf("broadcast and author-scoped wants for the same d-tag must have distinct keys, got %q for both", broadcast.Key())
	}
	if broadcast.Key() == otherDTag.Key() {
		t.Fatalf("wants for different d-tags must have distinct keys, got %q for both", broadcast.Key())
	}
}

func TestParseWantQuery_DTagMissingKind(t *testing.T) {
	evt := nostr.Event{
		Kind: KindWantEvent,
		Tags: nostr.Tags{{"want", "d-tag", "0", "bitcoin", ""}},
	}
	if _, err := ParseWantQuery(&evt); err == nil {
		t.Fatal("expected error for a d-tag want with kind=0")
	}
}

func TestParseWantQuery_DTagMissingDTag(t *testing.T) {
	evt := nostr.Event{
		Kind: KindWantEvent,
		Tags: nostr.Tags{{"want", "d-tag", "30818", ""}},
	}
	if _, err := ParseWantQuery(&evt); err == nil {
		t.Fatal("expected error for a d-tag want with an empty d-tag")
	}
}

func TestParseWantQuery_WrongKind(t *testing.T) {
	evt := BuildWantEvent("abc123")
	evt.Kind = 1
	if _, err := ParseWantQuery(&evt); err == nil {
		t.Fatal("expected error for wrong kind")
	}
}

func TestParseWantQuery_MissingRequiredField(t *testing.T) {
	evt := BuildWantEvent("")
	if _, err := ParseWantQuery(&evt); err == nil {
		t.Fatal("expected error for want:event with empty event_id")
	}
}

func TestWantRefsResponse_RoundTrip(t *testing.T) {
	refs := []WantRef{
		{EventID: "e1", CreatedAt: 100},
		{EventID: "e2", CreatedAt: 200},
	}
	evt := BuildWantRefsResponse("want1", refs)
	evt.PubKey = "fulfiller1"

	r, err := ParseWantRefsResponse(&evt)
	if err != nil {
		t.Fatalf("ParseWantRefsResponse: %v", err)
	}
	if r.WantEventID != "want1" {
		t.Fatalf("WantEventID = %q, want want1", r.WantEventID)
	}
	if len(r.Refs) != 2 || r.Refs[0].EventID != "e1" || r.Refs[1].CreatedAt != 200 {
		t.Fatalf("unexpected refs: %+v", r.Refs)
	}
	if r.AuthorPub != "fulfiller1" {
		t.Fatalf("AuthorPub = %q, want fulfiller1", r.AuthorPub)
	}
}

func TestWantRefsResponse_CapEnforcedOnBuild(t *testing.T) {
	refs := make([]WantRef, 200)
	for i := range refs {
		refs[i] = WantRef{EventID: "e", CreatedAt: int64(i)}
	}

	evt := BuildWantRefsResponse("want1", refs)

	count := 0
	for _, tag := range evt.Tags {
		if len(tag) > 0 && tag[0] == "ref" {
			count++
		}
	}
	if count != maxRefsPerResponse {
		t.Fatalf("built event has %d ref tags, want %d (cap)", count, maxRefsPerResponse)
	}
}

func TestWantRefsResponse_CapEnforcedOnParse(t *testing.T) {
	// Simulate a non-compliant/malicious fulfiller that ignores the cap when building
	// by constructing the raw event by hand instead of going through
	// BuildWantRefsResponse (which already enforces the cap).
	tags := nostr.Tags{{"e", "want1"}}
	for i := 0; i < 200; i++ {
		tags = append(tags, nostr.Tag{"ref", "e", strconv.Itoa(i)})
	}
	evt := nostr.Event{Kind: KindWantRefsResponse, Tags: tags}

	r, err := ParseWantRefsResponse(&evt)
	if err != nil {
		t.Fatalf("ParseWantRefsResponse: %v", err)
	}
	if len(r.Refs) != maxRefsPerResponse {
		t.Fatalf("parsed %d refs, want cap of %d even from a non-compliant sender", len(r.Refs), maxRefsPerResponse)
	}
}
