package post_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestPost_IngestQuoteRequestsCalendarCoordinate(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	id, err := identity.Generate()
	if err != nil {
		t.Fatal(err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	view := network.NewNetworkView()
	conn := network.NewConnectionManager(network.NewRendezvous(view, id.Signer.Pubkey(), nil), view)
	noteStore := network.NewNoteStore(8)
	published := make(chan network.Note, 1)
	queue := network.NewDeliveryQueueFunc(func(note network.Note) error {
		published <- note
		return nil
	})
	backfill := network.NewBackfill(conn, noteStore, noteStore, social.Contact{Node: social.NewNode(id.Signer.Pubkey(), "")}, queue)
	t.Cleanup(func() { _ = backfill.Stop() })
	e, err := engine.New(map[string]module.ModuleInfo{
		"relayhost": (&feedHost{view: view, conn: conn, backfill: backfill}).HyfaeModule(),
		"post":      (&post.Post{}).HyfaeModule(),
	}, engine.WithSigner(id.Signer), engine.WithPublisher(net), engine.WithStore(store))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	net.Register(e)

	coordinate := "31923:" + id.Signer.Pubkey() + ":board-night"
	e.DeliverEvent(&nostr.Event{
		ID: "quote-event", PubKey: "quoter", Kind: post.Kind, Content: "Join us", CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"t", "prague"}, {"a", coordinate}},
	})
	want, ok := network.ParseWantList(<-published)
	if !ok || want.DTag != "board-night" || len(want.Kinds) != 1 || want.Kinds[0] != 31923 || len(want.Authors) != 1 || want.Authors[0] != id.Signer.Pubkey() {
		t.Fatalf("quote-triggered want = %+v, want %s", want, coordinate)
	}
}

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
