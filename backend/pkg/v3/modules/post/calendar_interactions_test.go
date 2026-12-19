package post_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestPost_CalendarBoostQuoteAndRatingUseAddressableWireReferences(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	calendarEvent := nostr.Event{
		PubKey: alice.pubkey(), Kind: post.KindCalendarEvent,
		Content: "Bring your favorite game", CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"d", "board-night"}, {"title", "Board night"}, {"start", "2000000000"}, {"D", "23148"}, {"t", "prague"}},
	}
	if err := alice.id.Signer.Sign(&calendarEvent); err != nil {
		t.Fatal(err)
	}
	note := network.NoteFromEvent(calendarEvent)
	if err := alice.store.Notes().Save(context.Background(), note); err != nil {
		t.Fatal(err)
	}

	var boosted post.RepostResponse
	alice.handle(t, "repost", post.RepostRequest{PostID: calendarEvent.ID}, &boosted)
	if !boosted.Published {
		t.Fatal("calendar boost was not published")
	}
	wire := net.OfKind(post.KindGenericRepost)
	if len(wire) != 1 {
		t.Fatalf("generic reposts = %d, want one", len(wire))
	}
	coordinate := "31923:" + alice.pubkey() + ":board-night"
	if wire[0].Tags.Find("e")[1] != calendarEvent.ID ||
		wire[0].Tags.Find("a")[1] != coordinate ||
		wire[0].Tags.Find("k")[1] != "31923" ||
		wire[0].Content != string(note.Raw) {
		t.Fatalf("generic repost wire = %+v", wire[0])
	}
	var engagement post.GetResponse
	bob.handle(t, "get", post.GetRequest{PostID: calendarEvent.ID}, &engagement)
	if engagement.Post.RepostCount != 1 {
		t.Fatalf("event repost count = %d, want one", engagement.Post.RepostCount)
	}

	var quoted post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{
		Content: "I will be there", Tags: []string{"prague"}, QuoteID: calendarEvent.ID,
	}, &quoted)
	var quoteWire nostr.Event
	if err := json.Unmarshal(quoted.Note.Raw, &quoteWire); err != nil {
		t.Fatal(err)
	}
	if quoteWire.Tags.Find("q")[1] != coordinate || quoteWire.Tags.Find("a")[1] != coordinate || quoted.Note.QuoteID != coordinate {
		t.Fatalf("calendar quote tags = %+v, quote id = %q", quoteWire.Tags, quoted.Note.QuoteID)
	}

	var rated rating.RateResponse
	alice.handleModule(t, "rating", "rate", rating.RateRequest{
		PostID: calendarEvent.ID, Agreement: 0.75, Quality: 0.8,
	}, &rated)
	ratingWire := net.OfKind(rating.KindRating)
	if len(ratingWire) != 1 || ratingWire[0].Tags.Find("e")[1] != calendarEvent.ID || ratingWire[0].Tags.Find("a")[1] != coordinate {
		t.Fatalf("calendar rating wire = %+v", ratingWire)
	}
	var own rating.GetResponse
	alice.handleModule(t, "rating", "get", rating.GetRequest{PostID: calendarEvent.ID}, &own)
	if !own.Rated || own.Agreement != 0.75 || own.Quality != 0.8 {
		t.Fatalf("own calendar rating = %+v", own)
	}
}
