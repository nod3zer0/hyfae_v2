package network

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
)

func TestContentFromNoteResolvesEmbeddedTargetsAndSearchText(t *testing.T) {
	target := nostr.Event{
		ID: "event-1", PubKey: "author", Kind: KindCalendarEvent,
		Content: "Discuss relay gardening", CreatedAt: nostr.Timestamp(100),
		Tags: nostr.Tags{{"d", "garden"}, {"title", "Relay meetup"}, {"location", "Prague"},
			{"start", "1000"}, {"end", "2000"}, {"t", "garden"}},
	}
	raw, err := json.Marshal(target)
	if err != nil {
		t.Fatal(err)
	}
	wrapper := nostr.Event{
		ID: "boost-1", PubKey: "reposter", Kind: KindGenericRepost,
		Content: string(raw), CreatedAt: nostr.Timestamp(200),
	}
	view := ContentFromNote(NoteFromEvent(wrapper))
	if !view.Resolved || view.Note.ID != target.ID || view.Note.Kind != KindCalendarEvent {
		t.Fatalf("resolved view = %+v", view)
	}
	if view.RepostID != wrapper.ID || view.BoostedBy != wrapper.PubKey || !view.BoostedAt.Equal(time.Unix(200, 0)) {
		t.Fatalf("boost attribution = %+v", view)
	}
	if view.Details.Title != "Relay meetup" || view.Details.Location != "Prague" || view.Details.Start != 1000 || view.Details.End != 2000 {
		t.Fatalf("calendar details = %+v", view.Details)
	}
	text := ContentSearchText(NoteFromEvent(wrapper))
	for _, want := range []string{"Discuss relay gardening", "Relay meetup", "Prague"} {
		if !containsContentText(text, want) {
			t.Errorf("search text %q missing %q", text, want)
		}
	}
}

func TestContentFromNoteRejectsInvalidWrapperAsSearchableText(t *testing.T) {
	wrapper := nostr.Event{ID: "bad-boost", PubKey: "reposter", Kind: KindRepost, Content: `{"id":"not-a-post"}`}
	view := ContentFromNote(NoteFromEvent(wrapper))
	if view.Resolved {
		t.Fatal("invalid wrapper resolved")
	}
	if got := ContentSearchText(NoteFromEvent(wrapper)); got != "" {
		t.Fatalf("invalid wrapper search text = %q", got)
	}
}

func containsContentText(text, want string) bool {
	for i := 0; i+len(want) <= len(text); i++ {
		if text[i:i+len(want)] == want {
			return true
		}
	}
	return false
}
