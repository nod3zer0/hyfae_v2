package post_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

func TestPost_FeedIncludesBoostsAsOneAttributedTarget(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	viewer := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "boost target", Tags: []string{"golang"}}, &created)
	var boosted post.RepostResponse
	bob.handle(t, "repost", post.RepostRequest{PostID: created.Note.ID}, &boosted)
	if !boosted.Published {
		t.Fatal("repost did not publish")
	}

	var feed post.FeedResponse
	viewer.handle(t, "feed", post.FeedRequest{BoostedBy: []string{bob.pubkey()}, Limit: 10}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("boost-only feed = %d rows, want one target: %+v", len(feed.Posts), feed.Posts)
	}
	row := feed.Posts[0]
	if row.Note.ID != created.Note.ID || row.Note.Kind != post.Kind {
		t.Fatalf("feed row = %+v, want original kind-1 target", row.Note)
	}
	if len(row.BoostedBy) != 1 || row.BoostedBy[0] != bob.pubkey() || row.BoostedAt != boosted.Repost.CreatedAt {
		t.Fatalf("boost attribution = %+v", row)
	}
	if row.RepostCount != 1 || row.RepostedBySelf {
		t.Fatalf("engagement count/self = %d/%v", row.RepostCount, row.RepostedBySelf)
	}

	// Direct authorship plus a boost is still one card, and tag predicates
	// apply to the target rather than to wrapper metadata.
	viewer.handle(t, "feed", post.FeedRequest{Authors: []string{alice.pubkey()}, BoostedBy: []string{bob.pubkey()}, Tag: "golang"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != created.Note.ID {
		t.Fatalf("direct+boost dedupe = %+v", feed.Posts)
	}
	viewer.handle(t, "feed", post.FeedRequest{Tags: []string{"unrelated"}, BoostedBy: []string{bob.pubkey()}}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("boost leaked through unrelated tag: %+v", feed.Posts)
	}
	viewer.handle(t, "feed", post.FeedRequest{BoostedBy: []string{viewer.pubkey()}}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("unrelated reposter produced rows: %+v", feed.Posts)
	}
}
