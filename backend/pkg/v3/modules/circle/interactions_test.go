package circle_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/circle"
)

func TestCircle_RichInteractionsRoundTrip(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net)
	bob := newUser(t, net)
	net.ArmBootBuffer()
	var created circle.CreateResponse
	alice.handle(t, "create", circle.CreateRequest{PublicMailbox: new(false), Name: "rich", Members: []string{bob.pubkey()}}, &created)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	var original circle.PostResponse
	alice.handle(t, "post", circle.PostRequest{
		CircleID:        created.Circle.CircleID,
		Content:         "original",
		Tags:            []string{"gardening"},
		Lang:            "en",
		Translations:    []circle.PostTranslation{{Lang: "cs", Content: "původní"}},
		MentionPubkeys:  []string{bob.pubkey()},
		Geohash:         "u2fkb",
		EventCoordinate: "31923:" + alice.pubkey() + ":garden-day",
	}, &original)
	deliverBuffered(t, net)

	var comment circle.PostResponse
	bob.handle(t, "comment", circle.PostRequest{
		CircleID: created.Circle.CircleID,
		ParentID: original.Post.ID,
		Content:  "private reply",
		Lang:     "en",
	}, &comment)
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	var boosted circle.PostResponse
	bob.handle(t, "boost", circle.PostRequest{
		CircleID: created.Circle.CircleID,
		PostID:   original.Post.ID,
	}, &boosted)
	if boosted.Post.RepostOf != original.Post.ID || boosted.Post.QuoteID != "" || boosted.Post.Body != "" {
		t.Fatalf("plain boost = %+v", boosted.Post)
	}
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	var quoted circle.PostResponse
	bob.handle(t, "boost", circle.PostRequest{
		CircleID: created.Circle.CircleID,
		PostID:   original.Post.ID,
		Content:  "worth discussing",
	}, &quoted)
	if quoted.Post.QuoteID != original.Post.ID || quoted.Post.RepostOf != "" {
		t.Fatalf("quote boost = %+v", quoted.Post)
	}
	deliverBuffered(t, net)
	net.ArmBootBuffer()

	var rating circle.RatingSummary
	bob.handle(t, "rate", circle.RatingRequest{
		CircleID:  created.Circle.CircleID,
		PostID:    original.Post.ID,
		Agreement: 0.5,
		Quality:   0.75,
	}, &rating)
	if rating.NumRaters != 1 || rating.AvgQuality != 0.75 || rating.AvgAgreement != 0.5 {
		t.Fatalf("first rating = %+v", rating)
	}
	// A member's second rating replaces the first, never double-counts.
	bob.handle(t, "rate", circle.RatingRequest{
		CircleID:  created.Circle.CircleID,
		PostID:    original.Post.ID,
		Agreement: -0.5,
		Quality:   0.25,
	}, &rating)
	// Alice learns Bob's latest rating through the same encrypted delivery
	// as every other member before publishing her own.
	deliverBuffered(t, net)
	net.ArmBootBuffer()
	alice.handle(t, "rate", circle.RatingRequest{
		CircleID:  created.Circle.CircleID,
		PostID:    original.Post.ID,
		Agreement: 1,
		Quality:   1,
	}, &rating)
	if rating.NumRaters != 2 || rating.AvgQuality != 0.625 || rating.AvgAgreement != 0.25 {
		t.Fatalf("aggregate ratings = %+v", rating)
	}
	deliverBuffered(t, net)

	var feed circle.FeedResponse
	bob.handle(t, "feed", circle.FeedRequest{CircleID: created.Circle.CircleID}, &feed)
	if len(feed.Posts) != 4 {
		t.Fatalf("feed has %d posts, want original/comment/boost/quote", len(feed.Posts))
	}
	var richFound, commentFound, boostFound, quoteFound bool
	for _, post := range feed.Posts {
		switch post.ID {
		case original.Post.ID:
			richFound = post.Lang == "en" && post.Geohash == "u2fkb" &&
				len(post.Translations) == 1 && post.Translations[0].Content == "původní" &&
				len(post.MentionPubkeys) == 1 && post.MentionPubkeys[0] == bob.pubkey() &&
				post.EventCoordinate != "" && post.NumRaters == 2
		case comment.Post.ID:
			commentFound = post.ParentID == original.Post.ID
		case boosted.Post.ID:
			boostFound = post.RepostOf == original.Post.ID
		case quoted.Post.ID:
			quoteFound = post.QuoteID == original.Post.ID
		}
	}
	if !richFound || !commentFound || !boostFound || !quoteFound {
		t.Fatalf("rich round trip flags = rich:%v comment:%v boost:%v quote:%v; feed=%+v", richFound, commentFound, boostFound, quoteFound, feed.Posts)
	}

	var removed circle.MutationResponse
	alice.handle(t, "removeMember", circle.MemberRequest{CircleID: created.Circle.CircleID, Pubkey: bob.pubkey()}, &removed)
	deliverBuffered(t, net)
	if _, err := bob.engine.Handle(context.Background(), "circle", "rate", mustJSON(t, circle.RatingRequest{
		CircleID:  created.Circle.CircleID,
		PostID:    original.Post.ID,
		Agreement: 1,
		Quality:   1,
	})); err == nil {
		t.Fatal("removed member could still publish a private rating")
	}
	for _, evt := range net.OfKind(circle.KindPost) {
		t.Fatalf("rich metadata reached the wire unsealed: %+v", evt)
	}
}
