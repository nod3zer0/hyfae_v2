package post_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestPost_CreatePublishesGeohashAndCalendarCoordinate(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	calendarEvent := nostr.Event{
		PubKey: alice.pubkey(), Kind: 31923, Content: "Board night", CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"d", "board-night"}, {"title", "Board night"}, {"start", "2000000000"}, {"D", "23148"}, {"t", "prague"}},
	}
	if err := alice.id.Signer.Sign(&calendarEvent); err != nil {
		t.Fatal(err)
	}
	if err := alice.store.Notes().Save(context.Background(), network.NoteFromEvent(calendarEvent)); err != nil {
		t.Fatal(err)
	}

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "Join me there", Tags: []string{"prague"}, Geohash: "u2fkb", EventID: calendarEvent.ID,
	}, &created)
	if created.Note.EventCoordinate != "31923:"+alice.pubkey()+":board-night" {
		t.Fatalf("event coordinate = %q", created.Note.EventCoordinate)
	}
	var wire nostr.Event
	if err := wire.UnmarshalJSON(created.Note.Raw); err != nil {
		t.Fatal(err)
	}
	if wire.Tags.Find("g")[1] != "u2fkb" || wire.Tags.Find("a")[1] != created.Note.EventCoordinate {
		t.Fatalf("post location/event tags = %+v", wire.Tags)
	}
}
