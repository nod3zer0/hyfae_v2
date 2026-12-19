package calendar_test

import (
	"context"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/calendar"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestCalendar_MediaBoostedFeedAndEngagement(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newCalendarUser(t, net)
	bob := newCalendarUser(t, net)
	carol := newCalendarUser(t, net)
	const start = int64(2000000000)
	media := network.MediaAttachment{CID: "bafy-event", SHA256: strings.Repeat("ab", 32), MIMEType: "image/png"}
	var created calendar.CreateResponse
	alice.handle(t, "create", calendar.CreateRequest{
		D: "pictured", Title: "Poster night", Description: "Bring a poster",
		PlaceTag: "prague", Start: start, Media: []network.MediaAttachment{media},
	}, &created)
	if len(created.Event.Media) != 1 || created.Event.Media[0].CID != media.CID {
		t.Fatalf("created media = %+v", created.Event.Media)
	}
	wire := net.OfKind(calendar.KindEvent)
	if len(wire) != 1 {
		t.Fatalf("calendar events = %d, want one", len(wire))
	}
	imeta := wire[0].Tags.Find("imeta")
	if len(imeta) < 2 || !strings.Contains(strings.Join(imeta, " "), media.CID) || !strings.Contains(strings.Join(imeta, " "), media.SHA256) {
		t.Fatalf("event imeta = %+v", imeta)
	}
	createEvent(t, alice, "other", "Unboosted concert", "prague", start+100)
	if err := alice.store.Reposts().Save(context.Background(), repository.Repost{
		PostID: created.Event.ID, ReposterPubkey: bob.pubkey(), RepostEventID: "boost-1", CreatedAt: start,
	}); err != nil {
		t.Fatal(err)
	}
	if err := alice.store.Ratings().Save(context.Background(), repository.Rating{
		PostID: created.Event.ID, RaterPubkey: carol.pubkey(), AuthorPubkey: alice.pubkey(), Agreement: 1, Quality: 0.9, CreatedAt: start,
	}); err != nil {
		t.Fatal(err)
	}

	var feed calendar.FeedResponse
	alice.handle(t, "feed", calendar.FeedRequest{BoostedBy: []string{bob.pubkey()}, Since: start}, &feed)
	if len(feed.Events) != 1 || feed.Events[0].ID != created.Event.ID {
		t.Fatalf("boosted feed = %+v", feed.Events)
	}
	if feed.Events[0].RepostCount != 1 || feed.Events[0].NumRaters != 1 || len(feed.Events[0].Media) != 1 {
		t.Fatalf("boosted event engagement/media = %+v", feed.Events[0])
	}
	alice.handle(t, "feed", calendar.FeedRequest{
		AttendingBy: []string{carol.pubkey()}, BoostedBy: []string{bob.pubkey()}, Since: start,
	}, &feed)
	if len(feed.Events) != 1 || feed.Events[0].ID != created.Event.ID {
		t.Fatalf("attending OR boosted feed = %+v", feed.Events)
	}
}
