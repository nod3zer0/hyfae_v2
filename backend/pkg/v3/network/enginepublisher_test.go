package network

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

func TestEnginePublisher_PublishConvertsAndDeliversTheSignedEvent(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "author", "author-outbox", "wss://author-outbox")
	conn := &fakeConn{}
	mgr := NewConnectionManager(NewRendezvous(view, "author", nil), view)
	mgr.RegisterDialer(&fakeDialer{transport: TransportWSS, conn: conn})

	pub := EnginePublisher{Conn: mgr}
	evt := nostr.Event{ID: "e1", PubKey: "author", Kind: 1, Content: "hi", Tags: nostr.Tags{{"p", "bob"}, {"t", "golang"}}}

	if err := pub.Publish(context.Background(), evt); err != nil {
		t.Fatalf("Publish: %v", err)
	}

	sent := conn.publishedSnapshot()
	if len(sent) != 1 {
		t.Fatalf("published = %+v, want exactly one note", sent)
	}
	note := sent[0]
	if note.ID != "e1" || note.Content != "hi" {
		t.Fatalf("published note = %+v, want the converted event", note)
	}
	if len(note.Mentions) != 1 || note.Mentions[0] != "bob" {
		t.Fatalf("published note.Mentions = %v, want [bob] (from the p tag)", note.Mentions)
	}
	if len(note.Tags) != 1 || note.Tags[0] != "golang" {
		t.Fatalf("published note.Tags = %v, want [golang] (from the t tag) — required for GetPublishRelays' own topic-relay routing to fire", note.Tags)
	}

	var roundTripped nostr.Event
	if err := json.Unmarshal(note.Raw, &roundTripped); err != nil {
		t.Fatalf("note.Raw is not valid JSON: %v", err)
	}
	if roundTripped.ID != evt.ID {
		t.Fatalf("note.Raw round-trips to id %q, want %q", roundTripped.ID, evt.ID)
	}
}

func TestEnginePublisher_SatisfiesMessagingPublisherStructurally(t *testing.T) {
	var _ interface {
		Publish(context.Context, nostr.Event) error
	} = EnginePublisher{}
}
