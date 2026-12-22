package post_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

func TestPost_GeoFeedReturnsOnlyGeolocatedPostsAndHonorsLimit(t *testing.T) {
	alice := newUser(t, &enginetest.FakeNetwork{})
	for _, request := range []post.CreateRequest{
		{Content: "Prague repair cafe", Tags: []string{"repair"}, Geohash: "u2fkb"},
		{Content: "No published location", Tags: []string{"repair"}},
		{Content: "New York tool library", Tags: []string{"repair"}, Geohash: "dr5ru"},
	} {
		var created post.CreateResponse
		alice.handle(t, "create", request, &created)
		if request.Geohash != "" && created.Note.Geohash != request.Geohash {
			t.Fatalf("created geohash = %q, want %q", created.Note.Geohash, request.Geohash)
		}
	}

	var feed post.FeedResponse
	alice.handle(t, "geoFeed", post.GeoFeedRequest{Limit: 10}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("geo feed returned %d posts, want exactly the two geolocated posts", len(feed.Posts))
	}
	for _, row := range feed.Posts {
		if row.Note.Geohash == "" || row.Note.Content == "No published location" {
			t.Fatalf("geo feed included an unlocated row: %+v", row.Note)
		}
	}

	alice.handle(t, "geoFeed", post.GeoFeedRequest{Limit: 1}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("bounded geo feed returned %d posts, want one", len(feed.Posts))
	}
}
