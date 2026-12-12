package post_test

import (
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// timeNow is the second-granularity base the seeded timestamps hang
// their ordering on.
func timeNow() int64 { return time.Now().Unix() }

// Read-state tests (ADR 0031): the feed drops what the viewer already
// read, falls back to read posts when the unread pool cannot fill the
// page, and the whole thing rides an explicit markRead impression
// report — never a side effect of feed delivery. Notes are seeded with
// the related-rail tests' own seedPost discipline (second-offset
// timestamps, fixture not behaviour), so feed ordering is deterministic
// without sleeps.

// readFeedIDs asks u for the feed and returns the served post ids in
// order, plus the card-level Read flags in the same order.
func readFeedIDs(t *testing.T, u *user, req post.FeedRequest) ([]string, []bool) {
	t.Helper()
	var feed post.FeedResponse
	u.handle(t, "feed", req, &feed)
	ids := make([]string, len(feed.Posts))
	read := make([]bool, len(feed.Posts))
	for i, p := range feed.Posts {
		ids[i] = p.Note.ID
		read[i] = p.Read
	}
	return ids, read
}

// reportRead reports impressions through the op under test.
func reportRead(t *testing.T, u *user, ids ...string) post.MarkReadResponse {
	t.Helper()
	var resp post.MarkReadResponse
	u.handle(t, "markRead", post.MarkReadRequest{PostIDs: ids}, &resp)
	return resp
}

// TestPost_MarkReadDropsFromEveryFeedBranch: one impression report and
// the post is gone from the "All" list, the tag feed, the ranked tag
// feed, and the authors feed alike — the filter is a property of the
// viewer, not of one surface.
func TestPost_MarkReadDropsFromEveryFeedBranch(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "read-one", bob.pubkey(), base, "readtest")
	seedPost(t, alice, "read-two", bob.pubkey(), base+1, "readtest")
	seedPost(t, alice, "read-three", bob.pubkey(), base+2, "readtest")

	// A viewer rating promotes a post into the rated pool; it must not
	// exempt that post from the same read-state rotation on the next visit.
	alice.handleModule(t, "rating", "rate", map[string]any{
		"postId": "read-one", "agreement": 0.9, "quality": 0.9,
	}, nil)
	if got := reportRead(t, alice, "read-one"); got.Marked != 1 {
		t.Fatalf("first markRead = %d, want 1 newly recorded", got.Marked)
	}

	assertAbsent := func(branch string, ids []string) {
		t.Helper()
		for _, id := range ids {
			if id == "read-one" {
				t.Errorf("%s feed still serves the read post", branch)
			}
		}
	}

	// Every branch asks for a page the two unread posts can fill, so
	// the fallback rule has no excuse to re-admit the read one.
	//
	// The tag branch without IncludeRead is the unscoped branch's
	// replacement read (the All surface is removed; the same
	// viewer-property assertion rides the scoped feed).
	allIDs, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "readtest", Limit: 2})
	assertAbsent("scoped", allIDs)

	// The tag branch.
	tagIDs, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "readtest", Limit: 2})
	assertAbsent("tag", tagIDs)

	// The ranked tag branch (the builder path).
	rankedIDs, _ := readFeedIDs(t, alice, post.FeedRequest{
		Tag: "readtest", Limit: 2,
		Rank: &post.FeedRankParams{},
	})
	assertAbsent("ranked", rankedIDs)

	// The authors branch.
	authorIDs, _ := readFeedIDs(t, alice, post.FeedRequest{Authors: []string{bob.pubkey()}, Limit: 2})
	assertAbsent("authors", authorIDs)

	if len(tagIDs) != 2 {
		t.Fatalf("tag feed = %d posts, want the two unread", len(tagIDs))
	}
}

// TestPost_ReadFallbackFillsThePage: with more read posts than unread
// ones, the feed still fills the requested page — unread posts first,
// then read ones behind them, stamped so a consumer can tell a re-run
// from new content. A feed that starves empty was rejected by the
// stakeholder as the harder failure.
func TestPost_ReadFallbackFillsThePage(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "older-read", bob.pubkey(), base, "readtest")
	seedPost(t, alice, "newer-read", bob.pubkey(), base+1, "readtest")
	seedPost(t, alice, "unread", bob.pubkey(), base+2, "readtest")
	reportRead(t, alice, "older-read", "newer-read")

	got, read := readFeedIDs(t, alice, post.FeedRequest{Tag: "readtest", Limit: 2})
	if len(got) != 2 {
		t.Fatalf("feed = %d posts, want a full page of 2 despite one unread", len(got))
	}
	if got[0] != "unread" {
		t.Fatalf("first card = %s, want the unread post first", got[0])
	}
	if read[0] {
		t.Error("the unread post is stamped Read")
	}
	if !read[1] {
		t.Error("the fallback re-admitted post is not stamped Read — a re-run would read as new content")
	}
	if got[1] != "older-read" && got[1] != "newer-read" {
		t.Fatalf("second card = %s, want one of the read posts", got[1])
	}

	// And a bigger limit surfaces both read posts — the fallback is
	// bounded by the page, not a hard one-post token.
	got, read = readFeedIDs(t, alice, post.FeedRequest{Tag: "readtest", Limit: 3})
	if len(got) != 3 || got[0] != "unread" {
		t.Fatalf("full feed = %v, want unread first then both read posts", got)
	}
	if !read[1] || !read[2] {
		t.Error("fallback posts missing their Read stamps")
	}
}

// TestPost_IncludeReadBypassesTheFilter: the profile-style consumer's
// escape hatch — everything by the author, read or not, unstamped.
func TestPost_IncludeReadBypassesTheFilter(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "read-one", bob.pubkey(), base, "readtest")
	seedPost(t, alice, "read-two", bob.pubkey(), base+1, "readtest")
	reportRead(t, alice, "read-one", "read-two")

	got, read := readFeedIDs(t, alice, post.FeedRequest{Tag: "readtest", IncludeRead: true})
	if len(got) != 2 {
		t.Fatalf("includeRead feed = %d posts, want both", len(got))
	}
	for _, r := range read {
		if r {
			t.Error("includeRead stamped a card Read — the opt-out must be the unfiltered feed")
		}
	}
}

// TestPost_MarkReadIsIdempotent: re-reporting an already-read post is
// an honest no-op — zero newly recorded, feed behavior unchanged. First
// impression wins, the note_origins discipline.
func TestPost_MarkReadIsIdempotent(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "read-one", bob.pubkey(), base, "readtest")
	seedPost(t, alice, "read-two", bob.pubkey(), base+1, "readtest")

	if got := reportRead(t, alice, "read-one"); got.Marked != 1 {
		t.Fatalf("first report = %d, want 1", got.Marked)
	}
	if got := reportRead(t, alice, "read-one"); got.Marked != 0 {
		t.Fatalf("re-report = %d, want 0 (impression already recorded)", got.Marked)
	}
	got, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "readtest", Limit: 1})
	if len(got) != 1 {
		t.Fatalf("feed after re-report = %d posts, want the same single unread", len(got))
	}
}

// TestPost_MarkReadEmptyListIsANoOp: an empty impression report records
// nothing — unlike notification.markRead's empty-means-all, reporting
// what was seen and clearing a badge are different acts.
func TestPost_MarkReadEmptyListIsANoOp(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	seedPost(t, alice, "read-one", bob.pubkey(), timeNow(), "readtest")

	if got := reportRead(t, alice); got.Marked != 0 {
		t.Fatalf("empty report = %d, want 0", got.Marked)
	}
	got, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "readtest"})
	if len(got) != 1 {
		t.Fatalf("feed after empty report = %d posts, want the post still unread", len(got))
	}
}

// TestPost_FeedDeliveryNeverMarksRead: the read state is written only
// by the explicit op — reading the feed twice (the FFI boot warm-up
// shape) serves the same posts, proving delivery itself records
// nothing.
func TestPost_FeedDeliveryNeverMarksRead(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	seedPost(t, alice, "read-one", bob.pubkey(), timeNow(), "readtest")

	first, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "readtest"})
	second, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "readtest"})
	if len(first) == 0 || len(second) == 0 {
		t.Fatal("feed served nothing")
	}
	if first[0] != second[0] {
		t.Fatalf("second feed served %v after %v — delivery must not imply read", second, first)
	}
}
