package moderation_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// TestModeration_HiddenLogAndFeedUndo is transparency ticket 01's
// acceptance fixture. Mute counts describe held rows removed by the tag
// read; the blocked-tag count comes from the note's surviving tombstone.
// Rejected remote notes that were never held are deliberately not counted.
func TestModeration_HiddenLogAndFeedUndo(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newMuteUser(t, net)
	bob := newMuteUser(t, net)
	carol := newMuteUser(t, net)
	dave := newMuteUser(t, net)

	create := func(u *user, content, tag string) post.CreateResponse {
		t.Helper()
		var created post.CreateResponse
		u.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: []string{tag}}, &created)
		alice.engine.DeliverEvent(eventFromRaw(t, created.Note.Raw))
		return created
	}
	create(bob, "bob on fungi", "fungi")
	create(carol, "carol on fungi", "fungi")
	create(dave, "dave on fungi", "fungi")
	create(dave, "dave on spam", "spam")

	ctx := context.Background()
	if err := alice.store.Mutes().Mute(ctx, bob.pubkey()); err != nil {
		t.Fatalf("mute bob: %v", err)
	}
	if err := alice.store.Mutes().Mute(ctx, carol.pubkey()); err != nil {
		t.Fatalf("mute carol: %v", err)
	}
	alice.handle(t, "post", "blockTag", post.BlockTagRequest{Tag: "spam"}, nil)

	var log moderation.HiddenLogResponse
	alice.handle(t, "moderation", "hiddenLog", moderation.HiddenLogRequest{}, &log)
	if len(log.MutedAuthors) != 2 {
		t.Fatalf("hiddenLog muted authors = %d, want 2: %+v", len(log.MutedAuthors), log.MutedAuthors)
	}
	for _, row := range log.MutedAuthors {
		if row.MutedAt <= 0 || row.UndoAction != "unmute" {
			t.Fatalf("mute row lacks its timestamp or existing undo: %+v", row)
		}
	}
	if len(log.BlockedTags) != 1 {
		t.Fatalf("hiddenLog blocked tags = %d, want 1", len(log.BlockedTags))
	}
	blocked := log.BlockedTags[0]
	if blocked.Tag != "spam" || blocked.BlockedAt <= 0 || blocked.Tombstones != 1 || blocked.UndoAction != "unblockTag" {
		t.Fatalf("blocked-tag row = %+v, want spam with one tombstone and existing undo", blocked)
	}

	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "fungi"}, &feed)
	if len(feed.Posts) != 1 || feed.Hidden.Muted != 2 || feed.Hidden.Total != 2 || len(feed.Hidden.Tags) != 0 {
		t.Fatalf("fungi feed = %d posts, hidden %+v; want 1 visible and 2 held rows hidden by mutes", len(feed.Posts), feed.Hidden)
	}
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "spam"}, &feed)
	if len(feed.Posts) != 0 || feed.Hidden.Total != 1 || len(feed.Hidden.Tags) != 1 || feed.Hidden.Tags[0].Tag != "spam" || feed.Hidden.Tags[0].Count != 1 {
		t.Fatalf("spam feed hidden = %+v, want one blocked-tag tombstone", feed.Hidden)
	}

	// The log's names are not parallel write paths: invoking them reaches
	// the already-existing handlers and the very next feed reflects them.
	alice.unmute(t, bob.pubkey())
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "fungi"}, &feed)
	if len(feed.Posts) != 2 || feed.Hidden.Muted != 1 || feed.Hidden.Total != 1 {
		t.Fatalf("after existing unmute: %d posts, hidden %+v; want 2 posts and one muted row", len(feed.Posts), feed.Hidden)
	}
	alice.handle(t, "post", "unblockTag", post.UnblockTagRequest{Tag: "spam"}, nil)
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "spam"}, &feed)
	if feed.Hidden.Total != 0 || len(feed.Hidden.Tags) != 0 {
		t.Fatalf("after existing unblock, hidden = %+v; want no standing exclusions", feed.Hidden)
	}
}

func TestModeration_HiddenFeedMultiTagScope(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newMuteUser(t, net)
	bob := newMuteUser(t, net)
	carol := newMuteUser(t, net)

	create := func(u *user, content string, tags ...string) {
		t.Helper()
		var created post.CreateResponse
		u.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: tags}, &created)
		alice.engine.DeliverEvent(eventFromRaw(t, created.Note.Raw))
	}
	create(bob, "bob on both", "fungi", "go")
	create(bob, "bob on fungi", "fungi")
	create(carol, "carol on fungi", "fungi")
	if err := alice.store.Mutes().Mute(context.Background(), bob.pubkey()); err != nil {
		t.Fatalf("mute bob: %v", err)
	}

	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tags: []string{"fungi", "go"}, MatchAll: true}, &feed)
	if len(feed.Posts) != 0 || feed.Hidden.Muted != 1 || feed.Hidden.Total != 1 {
		t.Fatalf("all-of feed = %d posts, hidden %+v; want only Bob's two-tag row counted", len(feed.Posts), feed.Hidden)
	}

	alice.handle(t, "post", "feed", post.FeedRequest{Tags: []string{"fungi", "go"}, Exclude: []string{"go"}}, &feed)
	if len(feed.Posts) != 1 || feed.Hidden.Muted != 1 || feed.Hidden.Total != 1 {
		t.Fatalf("excluded feed = %d posts, hidden %+v; want Carol visible and only Bob's fungi-only row counted", len(feed.Posts), feed.Hidden)
	}
}
