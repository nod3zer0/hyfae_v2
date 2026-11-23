package moderation_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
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

// TestModeration_AppliedHideLogAndShowAnyway pins ticket 12's two halves:
// an applied spam verdict — invisible before this ticket — now (a)
// counts in the feed's hidden summary and lists in the hidden log with
// its carriers' standing, and (b) yields to the viewer's show-anyaway
// override: the suppression stops the acting effects (the post
// re-appears in the feed), the row still renders with its Suppressed
// flag, the log lists the suppression with its undo action, and the
// undo (suppressed=false) restores the tally's verdict.
func TestModeration_AppliedHideLogAndShowAnyway(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	iris := newUser(t, net, true, true) // bob's disagreeing pair partner (the gate)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: iris.pubkey(), Score: 0.9}, nil)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	seedDisagreeingPair(t, net, bob, iris)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	iris.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	// Feed: the trusted spam verdict hides the post, and the hidden
	// summary counts it as a verdict, not as a mute.
	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	if feedHas(feed, created.Note.ID) {
		t.Fatal("the applied spam verdict did not hide the post")
	}
	if feed.Hidden.Verdicts != 1 {
		t.Fatalf("hidden summary verdicts = %d, want 1 (%+v)", feed.Hidden.Verdicts, feed.Hidden)
	}

	// The log lists the acting verdict.
	// The log lists the acting verdicts: the spam row under test plus
	// the pair-history seed rows whose own pair verdicts apply (the
	// same-value seed posts). The row under test is present with the
	// pair's flag count.
	var log moderation.HiddenLogResponse
	alice.handle(t, "moderation", "hiddenLog", moderation.HiddenLogRequest{}, &log)
	var row *moderation.HiddenAppliedVerdict
	for i := range log.Applied {
		if log.Applied[i].PostID == created.Note.ID && log.Applied[i].Value == "spam" {
			row = &log.Applied[i]
		}
	}
	if row == nil {
		t.Fatalf("hidden log applied rows = %d, want the spam verdict present: %+v", len(log.Applied), log.Applied)
	}
	if row.FlagCount != 2 {
		t.Fatalf("applied log row = %+v, want the pair's two flags", row)
	}

	// Show anyway: the suppression stops the acting effect.
	alice.handle(t, "moderation", "setLabelSuppression", moderation.SetLabelSuppressionRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "spam", Suppressed: true,
	}, &moderation.SetLabelSuppressionResponse{})
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	if !feedHas(feed, created.Note.ID) {
		t.Fatal("the suppression did not reveal the post")
	}
	if feed.Hidden.Verdicts != 0 {
		t.Fatalf("suppressed verdict still counted: %d", feed.Hidden.Verdicts)
	}
	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	applied := findApplied(summary, "spam")
	if applied == nil || !applied.Suppressed {
		t.Fatalf("the suppressed row lost its flag: %+v", summary.Applied)
	}

	// The log lists the suppression with its undo action.
	log = moderation.HiddenLogResponse{}
	alice.handle(t, "moderation", "hiddenLog", moderation.HiddenLogRequest{}, &log)
	// The suppressed spam row leaves the applied list; the
	// pair-history seed rows' verdicts remain in it (they are real
	// acting rows, not the one under test).
	if len(log.Suppressions) != 1 {
		t.Fatalf("hidden log after suppression = applied %d / suppressions %d, want 1 suppression", len(log.Applied), len(log.Suppressions))
	}
	for _, appliedRow := range log.Applied {
		if appliedRow.PostID == created.Note.ID && appliedRow.Value == "spam" {
			t.Fatalf("the suppressed spam row still lists as applied: %+v", appliedRow)
		}
	}
	if log.Suppressions[0].UndoAction != "unsetLabelSuppression" {
		t.Fatalf("suppression undo action = %q", log.Suppressions[0].UndoAction)
	}

	// The undo restores the tally's verdict.
	alice.handle(t, "moderation", "setLabelSuppression", moderation.SetLabelSuppressionRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "spam", Suppressed: false,
	}, &moderation.SetLabelSuppressionResponse{})
	feed = post.FeedResponse{}
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	if feedHas(feed, created.Note.ID) {
		t.Fatal("the undo did not restore the verdict's effect")
	}
}
