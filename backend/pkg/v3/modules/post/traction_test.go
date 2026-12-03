package post_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// Traction tests (ADR 0032): the feed blends hot posts into the
// newest-first order, cards carry comment counts, and read posts whose
// discussion moved on resurface behind the unread block. Comments are
// seeded straight into the store with explicit timestamps (the seedPost
// discipline): the comment module's sign-and-publish is fixture, not
// behaviour under test, and second-granularity control is what keeps
// the weave and read_at orderings deterministic without sleeps.
// Posts under discussion carry future comment timestamps where only
// "newer than read_at" matters; the one test that needs a comment
// strictly BETWEEN two reads (EndsAfterReRead) pays a real 2s sleep
// instead, the repository suite's own discipline.

// seedComment stores one kind:1111 comment on root at unix ts — the
// raw material of every traction fixture here.
func seedComment(t *testing.T, u *user, id, root string, ts int64, author string) {
	t.Helper()
	err := u.store.Notes().Save(context.Background(), network.Note{
		ID:        id,
		Content:   "comment " + id,
		Timestamp: unixTime(ts),
		Author:    social.Contact{Node: social.NewNode(author, "")},
		Kind:      1111,
		ReplyTo:   &network.NoteRef{ID: root, Root: root},
	})
	if err != nil {
		t.Fatalf("seed comment %s: %v", id, err)
	}
}

// tractionFeed asks u for the feed and returns the whole response, so
// tests can read the engagement cards (CommentCount, Resurfaced,
// NewComments) the id-only helper cannot see.
func tractionFeed(t *testing.T, u *user, req post.FeedRequest) post.FeedResponse {
	t.Helper()
	var feed post.FeedResponse
	u.handle(t, "feed", req, &feed)
	return feed
}

// cardByID indexes a feed response by post id.
func cardByID(feed post.FeedResponse) map[string]post.PostWithEngagement {
	out := make(map[string]post.PostWithEngagement, len(feed.Posts))
	for _, p := range feed.Posts {
		out[p.Note.ID] = p
	}
	return out
}

// TestPost_HotBlendInterleavesFreshAndActive pins ADR 0032's weave: a
// post with real discussion earns a slot past its recency moment, but
// never the head — two fresh posts stay ahead of every hot one, so a
// reader can still be early to the new material while seeing what
// everyone is talking about.
func TestPost_HotBlendInterleavesFreshAndActive(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	for i := 0; i < 5; i++ {
		seedPost(t, alice, fmt.Sprintf("fresh-%d", i), bob.pubkey(), base+int64(i), "hotblend")
	}
	// The discussed post is the oldest thing in the store: pure recency
	// would bury it last forever.
	seedPost(t, alice, "discussed", bob.pubkey(), base-100, "hotblend")
	seedComment(t, alice, "c1", "discussed", base, bob.pubkey())
	seedComment(t, alice, "c2", "discussed", base+1, bob.pubkey())

	got, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 10})
	want := []string{"fresh-4", "fresh-3", "discussed", "fresh-2", "fresh-1", "fresh-0"}
	if len(got) != len(want) {
		t.Fatalf("feed = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("feed = %v, want %v (two fresh, then the hot one)", got, want)
		}
	}
}

// TestPost_HotBlendIsNewestFirstWhenQuiet pins the degradation: with
// nothing at or above the floor of 2, the weave must not touch the
// order at all — one comment on the oldest post is a discussion, not a
// crowd, and every pre-0032 order guarantee still holds.
func TestPost_HotBlendIsNewestFirstWhenQuiet(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	for i := 0; i < 3; i++ {
		seedPost(t, alice, fmt.Sprintf("quiet-%d", i), bob.pubkey(), base+int64(i), "hotblend")
	}
	seedPost(t, alice, "one-comment", bob.pubkey(), base-100, "hotblend")
	seedComment(t, alice, "c1", "one-comment", base, bob.pubkey())

	got, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 10})
	want := []string{"quiet-2", "quiet-1", "quiet-0", "one-comment"}
	if len(got) != len(want) {
		t.Fatalf("feed = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("feed = %v, want %v (nothing hot means pure newest-first)", got, want)
		}
	}
}

// TestPost_FeedCarriesCommentCounts: the card reports how much
// discussion a post has, the same one-glance signal the repost and
// rating counts already give.
func TestPost_FeedCarriesCommentCounts(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "talked", bob.pubkey(), base, "hotblend")
	seedPost(t, alice, "silent", bob.pubkey(), base+1, "hotblend")
	seedComment(t, alice, "c1", "talked", base, bob.pubkey())
	seedComment(t, alice, "c2", "talked", base+1, bob.pubkey())

	cards := cardByID(tractionFeed(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 10}))
	if cards["talked"].CommentCount != 2 {
		t.Fatalf("talked CommentCount = %d, want 2", cards["talked"].CommentCount)
	}
	if cards["silent"].CommentCount != 0 {
		t.Fatalf("silent CommentCount = %d, want 0", cards["silent"].CommentCount)
	}
}

// TestPost_ResurfacingReturnsAReadPostWithNewComments is requirement
// three end to end: alice read the post, the discussion moved on, and
// her next feed brings it back — behind the unread block, flagged, with
// the new comment count — instead of dropping it forever (ADR 0031's
// stricter rule).
func TestPost_ResurfacingReturnsAReadPostWithNewComments(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "discussed", bob.pubkey(), base-100, "hotblend")
	for i := 0; i < 8; i++ {
		seedPost(t, alice, fmt.Sprintf("fresh-%d", i), bob.pubkey(), base+int64(i), "hotblend")
	}
	reportRead(t, alice, "discussed")
	// Future timestamps: only "newer than read_at" matters here, and a
	// wall-clock race between the report and the seeding must not
	// decide the outcome.
	seedComment(t, alice, "c1", "discussed", base+600, bob.pubkey())
	seedComment(t, alice, "c2", "discussed", base+601, bob.pubkey())

	got, read := readFeedIDs(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 8})
	if len(got) != 8 {
		t.Fatalf("feed = %d posts, want a full page of 8", len(got))
	}
	if got[7] != "discussed" {
		t.Fatalf("last card = %s, want the resurfaced post in the reserved tail slot (got %v)",
			got[7], got)
	}
	if !read[7] {
		t.Fatalf("resurfaced card must still carry Read=true (it is a re-run, not new content)")
	}
	card := cardByID(tractionFeed(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 8}))["discussed"]
	if !card.Resurfaced || card.NewComments != 2 {
		t.Fatalf("discussed card = resurfaced %v, newComments %d; want true, 2",
			card.Resurfaced, card.NewComments)
	}
}

// TestPost_ResurfacingThresholdIsTwoWithoutInteraction: a viewer who
// only glanced at the post needs TWO new comments before it earns a
// slot back — one lone reply is not "the discussion moved on".
func TestPost_ResurfacingThresholdIsTwoWithoutInteraction(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "single", bob.pubkey(), base-101, "hotblend")
	seedPost(t, alice, "double", bob.pubkey(), base-100, "hotblend")
	for i := 0; i < 8; i++ {
		seedPost(t, alice, fmt.Sprintf("fresh-%d", i), bob.pubkey(), base+int64(i), "hotblend")
	}
	reportRead(t, alice, "single", "double")
	seedComment(t, alice, "c1", "single", base+600, bob.pubkey())
	seedComment(t, alice, "c2", "double", base+600, bob.pubkey())
	seedComment(t, alice, "c3", "double", base+601, bob.pubkey())

	got, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 8})
	for _, id := range got {
		if id == "single" {
			t.Fatalf("single (one new comment, no interaction) resurfaced into %v", got)
		}
	}
	if got[7] != "double" {
		t.Fatalf("last card = %s, want double (two new comments) in the tail slot (got %v)",
			got[7], got)
	}
}

// TestPost_ResurfacingInteractionBias: the viewer's own participation
// lowers the bar — one new comment on a post alice rated brings it
// back, because a thread you took part in is exactly the discussion
// you would want to hear continued.
func TestPost_ResurfacingInteractionBias(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "single", bob.pubkey(), base-101, "hotblend")
	seedPost(t, alice, "double", bob.pubkey(), base-100, "hotblend")
	for i := 0; i < 8; i++ {
		seedPost(t, alice, fmt.Sprintf("fresh-%d", i), bob.pubkey(), base+int64(i), "hotblend")
	}
	reportRead(t, alice, "single", "double")
	// Alice rated single long ago (CreatedAt 100: outside the hot
	// window, so this rating adds no traction — the bias is the only
	// thing under test).
	rateFor(t, alice, "single", alice.pubkey(), 0.5, 0.5)
	seedComment(t, alice, "c1", "single", base+600, bob.pubkey())
	seedComment(t, alice, "c2", "double", base+600, bob.pubkey())
	seedComment(t, alice, "c3", "double", base+601, bob.pubkey())

	got, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 8})
	if len(got) != 8 {
		t.Fatalf("feed = %d posts, want a full page of 8", len(got))
	}
	// Two resurfacing slots, most new discussion first: double, single.
	if got[6] != "double" || got[7] != "single" {
		t.Fatalf("tail = [%s, %s], want [double, single] (got %v)", got[6], got[7], got)
	}
	card := cardByID(tractionFeed(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 8}))["single"]
	if !card.Resurfaced || card.NewComments != 1 {
		t.Fatalf("single card = resurfaced %v, newComments %d; want true, 1 (interaction bias)",
			card.Resurfaced, card.NewComments)
	}
}

// TestPost_ResurfacingEndsAfterReRead: re-seeing the post ends the
// resurfacing — read_at records LAST attention (ADR 0032's amendment
// of 0031), so the comment alice already saw when she came back is no
// longer new. The post may still ride the plain read fallback, but the
// resurfaced flag must be gone, or the feed would nag forever.
func TestPost_ResurfacingEndsAfterReRead(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "discussed", bob.pubkey(), base-100, "hotblend")
	for i := 0; i < 6; i++ {
		seedPost(t, alice, fmt.Sprintf("fresh-%d", i), bob.pubkey(), base+int64(i), "hotblend")
	}
	reportRead(t, alice, "discussed")
	// The comments must land strictly between the two reads, so they
	// take real timestamps after a real sleep — the one place a future
	// timestamp cannot stand in (it would out-live the re-read too).
	time.Sleep(2 * time.Second)
	now := timeNow()
	seedComment(t, alice, "c1", "discussed", now, bob.pubkey())
	seedComment(t, alice, "c2", "discussed", now+1, bob.pubkey())

	feed := tractionFeed(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 10})
	card := cardByID(feed)["discussed"]
	if !card.Resurfaced {
		t.Fatalf("after the new comments the post must resurface (got %v)", feed.Posts)
	}

	reportRead(t, alice, "discussed")
	feed = tractionFeed(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 10})
	card = cardByID(feed)["discussed"]
	if !card.Read {
		t.Fatalf("the re-read post should still be served (fallback) with Read=true, got %v", feed.Posts)
	}
	if card.Resurfaced {
		t.Fatalf("after the re-read the seen comments are no longer new; resurfaced must clear")
	}
}

// TestPost_ResurfacingReservesAtMostTwoSlots: however much discussion
// moved on, at most two read posts come back per page — resurfacing is
// a bounded relaxation of "read posts never spend a visible slot ahead
// of unread ones", not a license to reflood the feed with the past.
func TestPost_ResurfacingReservesAtMostTwoSlots(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	base := timeNow()
	seedPost(t, alice, "a-lot", bob.pubkey(), base-103, "hotblend")
	seedPost(t, alice, "b-some", bob.pubkey(), base-102, "hotblend")
	seedPost(t, alice, "c-few", bob.pubkey(), base-101, "hotblend")
	for i := 0; i < 10; i++ {
		seedPost(t, alice, fmt.Sprintf("fresh-%d", i), bob.pubkey(), base+int64(i), "hotblend")
	}
	reportRead(t, alice, "a-lot", "b-some", "c-few")
	for _, c := range []struct {
		id, root string
		n        int
	}{
		{"a1", "a-lot", 4}, {"a2", "a-lot", 5}, {"a3", "a-lot", 6}, {"a4", "a-lot", 7},
		{"b1", "b-some", 4}, {"b2", "b-some", 5}, {"b3", "b-some", 6},
		{"c1", "c-few", 4}, {"c2", "c-few", 5},
	} {
		seedComment(t, alice, c.id, c.root, base+int64(c.n)*100, bob.pubkey())
	}

	got, _ := readFeedIDs(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 10})
	if len(got) != 10 {
		t.Fatalf("feed = %d posts, want a full page of 10", len(got))
	}
	// Eight unread slots, then the two most-discussed read posts, most
	// new comments first; c-few (also qualified) stays out.
	if got[8] != "a-lot" || got[9] != "b-some" {
		t.Fatalf("tail = [%s, %s], want [a-lot, b-some] (got %v)", got[8], got[9], got)
	}
	for _, id := range got {
		if id == "c-few" {
			t.Fatalf("third qualifying post must not spend a slot (page %v)", got)
		}
	}
	cards := cardByID(tractionFeed(t, alice, post.FeedRequest{Tag: "hotblend", Limit: 10}))
	if cards["a-lot"].NewComments != 4 || cards["b-some"].NewComments != 3 {
		t.Fatalf("new comments = a %d, b %d; want 4 and 3",
			cards["a-lot"].NewComments, cards["b-some"].NewComments)
	}
}
