package post_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// mustCreateAt creates one post carrying tags and returns its id.
// Timestamps come from wall-clock creation order (newer = later
// request), which the builder's window semantics key on.
func mustCreateAt(t *testing.T, u *user, content string, tags ...string) string {
	t.Helper()
	var created post.CreateResponse
	u.handle(t, "create", post.CreateRequest{Content: content, Tags: tags}, &created)
	return created.Note.ID
}

// createAtTime crafts and delivers a signed kind-1 event with an
// explicit CreatedAt — the window test needs deterministic
// timestamps, and nostr.Now()'s second granularity makes same-second
// creation order undefined under ORDER BY timestamp DESC.
func createAtTime(t *testing.T, u *user, content string, at int64, tags ...string) string {
	t.Helper()
	evt := nostr.Event{
		PubKey:    u.pubkey(),
		Kind:      post.Kind,
		Content:   content,
		CreatedAt: nostr.Timestamp(at),
	}
	for _, tag := range tags {
		evt.Tags = append(evt.Tags, nostr.Tag{"t", tag})
	}
	if err := u.id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign: %v", err)
	}
	u.engine.DeliverEvent(&evt)
	return evt.ID
}

// rateFor saves a rating straight into the store (the feed-builder
// tests need controlled quality/agreement values, not the rating
// module's semantic layers).
// rateFor seeds one rating by a rater the viewer vouches for overall
// (subjective-logic ticket 15's consequence for these tests: quality
// ordering now flows through the viewer's confidence in the raters, so
// a test that pins quality ranks must rate through someone the
// viewer's WoT knows — the overall-opinion edge qualifies the rater
// under every tag set, exactly raterConfidence's fallback).
func rateFor(t *testing.T, u *user, postID, rater string, quality, agreement float64) {
	t.Helper()
	if err := u.store.Ratings().Save(context.Background(), repository.Rating{
		PostID: postID, RaterPubkey: rater, AuthorPubkey: "anyone",
		Quality: quality, Agreement: agreement, CreatedAt: 100,
	}); err != nil {
		t.Fatalf("save rating: %v", err)
	}
	// Lean 1.0 with mass 18 is a full-trust, high-certainty edge: the
	// rater's confidence c = 1-u lands near 0.9, so the ratings below
	// carry real evidence mass rather than the thin u-dominated opinion
	// OverrideMass (4.0) would leave.
	if err := u.store.WoT().SaveSelfRating(context.Background(), "", rater,
		wot.FromLean(1.0, 18.0), time.Now()); err != nil {
		t.Fatalf("seed rater trust: %v", err)
	}
}

// TestPost_FeedBuilderBoDPoolsForTheRatingSystem pins the builder's
// reshaping insight: an unrated post from an in-graph author rides
// ABOVE a below-floor rated post, while an unrated stranger sits at
// the bottom — the feed's ranking exists to feed the rating system,
// and the stranger's path to visibility is the discovery ring.
func TestPost_FeedBuilderBoDPoolsForTheRatingSystem(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	// Alice trusts bob (in-graph author); carol stays a stranger.
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", bob.pubkey(), wot.FromLean(0.8, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save self rating: %v", err)
	}

	// One rated-below-floor post, one unrated in-graph post, one
	// unrated stranger post — creation order oldest first so the
	// recency order would be stranger, bob's, rated.
	bad := mustCreateAt(t, bob, "rated badly", "golang")
	rateFor(t, alice, bad, "r1", 0.1, 0.0)
	fresh := mustCreateAt(t, bob, "unrated from a friend", "golang")
	_ = mustCreateAt(t, carol, "unrated from a stranger", "golang")

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{}}, &feed)

	if len(feed.Posts) != 3 {
		t.Fatalf("builder returned %d posts, want 3", len(feed.Posts))
	}
	if feed.Posts[0].Note.ID != fresh {
		t.Errorf("first post = %q, want the in-graph unrated post %q (BoD rides high so it gets rated)",
			feed.Posts[0].Note.ID, fresh)
	}
	// The below-floor post lands last: it enters only through
	// backfill, after BoD and stranger pools have been served.
	if feed.Posts[2].Note.ID != bad {
		t.Errorf("last post = %q, want the below-floor post %q (soft floor: below-floor enters last)",
			feed.Posts[2].Note.ID, bad)
	}
	// The stranger's post is present but not first — its path to
	// visibility is the discovery ring, not the head of the tag feed.
	found := false
	for _, p := range feed.Posts {
		if p.Note.Author.Node.Pubkey == carol.pubkey() {
			found = true
		}
	}
	if !found {
		t.Errorf("stranger's post missing from the batch: %+v", feed.Posts)
	}
}

// TestPost_FeedBuilderQualityRanksWithinTheWindow pins the rank half:
// among rated-above-floor posts, higher avgQuality comes first,
// recency aside — the default experience is quality-ordered, not
// recency-stacked.
func TestPost_FeedBuilderQualityRanksWithinTheWindow(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	low := mustCreateAt(t, alice, "low quality", "golang")
	rateFor(t, alice, low, "r1", 0.5, 0.0)
	high := mustCreateAt(t, alice, "high quality", "golang")
	rateFor(t, alice, high, "r1", 0.9, 0.0)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{}}, &feed)

	if len(feed.Posts) != 2 {
		t.Fatalf("builder returned %d posts, want 2", len(feed.Posts))
	}
	if feed.Posts[0].Note.ID != high {
		t.Errorf("first post = %q, want the higher-quality %q", feed.Posts[0].Note.ID, high)
	}
}

// TestPost_FeedBuilderTagWeightsReorderWithinPools pins the interest
// half of feed tailoring: a per-tag weight rides a post up inside its
// pool — quality-ordered rated pools get a bounded boost, recency-only
// BoD pools get interest-first order — while an empty weight map is an
// exact no-op (the same request without weights answers the old
// order).
func TestPost_FeedBuilderTagWeightsReorderWithinPools(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// Rated pair: the LOWER-quality post carries the cared-about tag.
	// Without weights the higher projection wins; with {"fav": 1.0} the
	// small projected gap (0.8 vs 0.9 crowd, both thickly evidenced)
	// is smaller than the boost and the fav post rides above it.
	// Explicit timestamps — nostr's second granularity makes
	// same-second creation order undefined, and the BoD pair below
	// keys on which post is newer. All four posts are alice's own
	// (createAtTime delivers straight to the author's engine, and the
	// local author is always in-graph, so the unrated pair lands in
	// the BoD pool). Rater count matters now (subjective-logic ticket
	// 15): the projection's prior compresses quality gaps until
	// evidence accumulates, so these tests rate through ten trusted
	// raters — the gap the constants were calibrated for is the
	// CROWD gap, and thick evidence is what lets the projection
	// approach it.
	base := time.Now().Add(-time.Hour).Unix()
	boring := createAtTime(t, alice, "high quality, not interesting", base, "golang", "other")
	for i := range 10 {
		rateFor(t, alice, boring, fmt.Sprintf("r%d", i), 0.9, 0.0)
	}
	fav := createAtTime(t, alice, "lower quality, interesting", base+10, "golang", "fav")
	for i := range 10 {
		rateFor(t, alice, fav, fmt.Sprintf("r%d", i), 0.8, 0.0)
	}

	// BoD pair: the OLDER unrated post carries the cared-about tag.
	// Without weights recency wins; with weights interest-first
	// ordering (recency the tiebreak) wins.
	oldFav := createAtTime(t, alice, "older, interesting", base+20, "golang", "fav")
	newBoring := createAtTime(t, alice, "newer, not interesting", base+30, "golang", "other")

	// Without weights: quality order puts boring first among the
	// rated; recency puts newBoring first among the BoD pool.
	var plain post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{}}, &plain)

	var weighted post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Tag: "golang",
		Rank: &post.FeedRankParams{
			TagWeights: map[string]float64{"fav": 1.0},
		},
	}, &weighted)

	if len(weighted.Posts) != 4 || len(plain.Posts) != 4 {
		t.Fatalf("builder returned %d/%d posts, want 4/4", len(weighted.Posts), len(plain.Posts))
	}

	// Within the rated pool: fav above boring.
	pos := func(resp post.FeedResponse, id string) int {
		for i, p := range resp.Posts {
			if p.Note.ID == id {
				return i
			}
		}
		return -1
	}
	if pos(weighted, fav) > pos(weighted, boring) {
		t.Errorf("weighted order put fav (%d) below boring (%d) in the rated pool: interest must ride the cared-about tag up",
			pos(weighted, fav), pos(weighted, boring))
	}
	if pos(plain, boring) > pos(plain, fav) {
		t.Errorf("plain order put boring (%d) below fav (%d): without weights quality wins",
			pos(plain, boring), pos(plain, fav))
	}

	// Within the BoD pool: oldFav above newBoring under weights,
	// below (recency) without them.
	if pos(weighted, oldFav) > pos(weighted, newBoring) {
		t.Errorf("weighted order put oldFav (%d) below newBoring (%d): the BoD pool ranks interest first, recency the tiebreak",
			pos(weighted, oldFav), pos(weighted, newBoring))
	}
	if pos(plain, oldFav) < pos(plain, newBoring) {
		t.Errorf("plain order put oldFav (%d) above newBoring (%d): without weights the BoD pool keeps recency",
			pos(plain, oldFav), pos(plain, newBoring))
	}

	// The bounded-boost guardrail itself: a FULL weight cannot flip a
	// LARGE quality gap. Ten trusted raters at 0.9 project to ~0.89
	// (evidence thick enough to approach the crowd's 0.9); the 0.5
	// quality abstains to exactly 0.5 projection — 0.7·0.39 stays
	// above 0.7·0.5 + 0.25.
	gapLow := mustCreateAt(t, alice, "low quality, interesting", "golang", "fav")
	for i := range 10 {
		rateFor(t, alice, gapLow, fmt.Sprintf("r%d", i), 0.5, 0.0)
	}
	alice.handle(t, "feed", post.FeedRequest{
		Tag: "golang",
		Rank: &post.FeedRankParams{
			TagWeights: map[string]float64{"fav": 1.0},
		},
	}, &weighted)
	if pos(weighted, gapLow) < pos(weighted, boring) {
		t.Errorf("a full interest weight flipped a 0.4 quality gap: interest is a tiebreaker with teeth, never a gate")
	}
}

// TestPost_FeedBuilderAgreementSplit pins the composition's agreement
// axis: with an even split, agreeing and disagreeing posts interleave
// rather than stacking into a consensus wall.
func TestPost_FeedBuilderAgreementSplit(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	// Three agreeing, three disagreeing, all rated above floor: the
	// composition must not emit three agreeing in a row (the wall
	// the ticket's example names).
	ids := make([]string, 6)
	for i := 0; i < 3; i++ {
		ids[i] = mustCreateAt(t, alice, fmt.Sprintf("agree %d", i), "golang")
		rateFor(t, alice, ids[i], "r1", 0.8, 0.5)
	}
	for i := 3; i < 6; i++ {
		ids[i] = mustCreateAt(t, alice, fmt.Sprintf("disagree %d", i), "golang")
		rateFor(t, alice, ids[i], "r1", 0.8, -0.5)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Tag:  "golang",
		Rank: &post.FeedRankParams{},
	}, &feed)

	if len(feed.Posts) != 6 {
		t.Fatalf("builder returned %d posts, want 6", len(feed.Posts))
	}
	// The wall test: never more than 2 consecutive posts from the
	// same agreement side.
	side := func(p post.PostWithEngagement) string {
		if p.AvgAgreement >= 0 {
			return "agree"
		}
		return "disagree"
	}
	run, maxRun := 1, 1
	for i := 1; i < len(feed.Posts); i++ {
		if side(feed.Posts[i]) == side(feed.Posts[i-1]) {
			run++
		} else {
			run = 1
		}
		if run > maxRun {
			maxRun = run
		}
	}
	if maxRun > 2 {
		t.Errorf("agreement wall: %d consecutive same-side posts, want <= 2", maxRun)
	}
}

// TestPost_FeedBuilderWindowDropsOldCandidates pins the window
// semantics: with window 2, only the two newest posts are candidates
// — post #3 (the oldest) never appears no matter its rating.
func TestPost_FeedBuilderWindowDropsOldCandidates(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	old := createAtTime(t, alice, "oldest, rated great", 1000, "golang")
	rateFor(t, alice, old, "r1", 1.0, 0.0)
	createAtTime(t, alice, "middle", 2000, "golang")
	createAtTime(t, alice, "newest", 3000, "golang")

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Tag:  "golang",
		Rank: &post.FeedRankParams{Window: 2},
	}, &feed)

	if len(feed.Posts) != 2 {
		t.Fatalf("builder returned %d posts, want 2 (window)", len(feed.Posts))
	}
	for _, p := range feed.Posts {
		if p.Note.ID == old {
			t.Errorf("the window kept the oldest post %q; recency is candidacy, not display order", old)
		}
	}
}

// TestPost_FeedBuilderSoftFloorBackfills pins answer 3: quotas are
// targets, not gates. With no BoD share and everything below the
// floor, the batch still fills — below-floor posts enter when the
// pools above the floor cannot fill.
func TestPost_FeedBuilderSoftFloorBackfills(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	for i := 0; i < 3; i++ {
		id := mustCreateAt(t, alice, fmt.Sprintf("junk %d", i), "golang")
		rateFor(t, alice, id, "r1", 0.05, 0.0)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Tag:  "golang",
		Rank: &post.FeedRankParams{},
	}, &feed)

	if len(feed.Posts) != 3 {
		t.Fatalf("builder returned %d posts, want 3 (full feed beats pure composition)", len(feed.Posts))
	}
}

// TestPost_FeedBuilderAuthorSpread pins the spread constraint: with
// one author's wall of rated posts and another author's single post,
// the wall does not occupy every slot — the single post interleaves.
func TestPost_FeedBuilderAuthorSpread(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	// Bob's wall (all high quality, agreeing), plus one of alice's
	// own posts — alice's must not sit at the tail of an all-bob run.
	for i := 0; i < 4; i++ {
		id := mustCreateAt(t, bob, fmt.Sprintf("bob %d", i), "golang")
		rateFor(t, alice, id, "r1", 0.9, 0.0)
	}
	mine := mustCreateAt(t, alice, "alice's one post", "golang")

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{
		Tag:  "golang",
		Rank: &post.FeedRankParams{Quotas: map[string]float64{post.PoolRatedGood: 1.0}},
	}, &feed)

	if len(feed.Posts) != 5 {
		t.Fatalf("builder returned %d posts, want 5", len(feed.Posts))
	}
	// Find alice's post: it must appear before the last two slots —
	// i.e. some of bob's posts follow it. If alice's is the final
	// element, the wall occupied all of the head slots.
	if feed.Posts[len(feed.Posts)-1].Note.ID == mine {
		t.Errorf("author wall: alice's single post landed last; the spread constraint should interleave it")
	}
}

// TestPost_FeedTagSetAnyOfAndAllOf pins the multitab request shape
// (answer 8): a set of tags matches any-of by default and all-of
// under MatchAll, and Exclude drops members' notes afterwards.
func TestPost_FeedTagSetAnyOfAndAllOf(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)

	both := mustCreateAt(t, alice, "tech and go", "tech", "go")
	onlyTech := mustCreateAt(t, alice, "only tech", "tech")
	_ = mustCreateAt(t, alice, "only go", "go")

	// Any-of: all three posts match.
	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tags: []string{"tech", "go"}}, &feed)
	if len(feed.Posts) != 3 {
		t.Fatalf("any-of set returned %d posts, want 3", len(feed.Posts))
	}

	// All-of: only the post carrying both tags matches.
	alice.handle(t, "feed", post.FeedRequest{Tags: []string{"tech", "go"}, MatchAll: true}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != both {
		t.Fatalf("all-of set = %+v, want exactly the both-tags post", feed.Posts)
	}

	// Exclusion: any-of minus go leaves only tech-only.
	alice.handle(t, "feed", post.FeedRequest{Tags: []string{"tech", "go"}, Exclude: []string{"go"}}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != onlyTech {
		t.Fatalf("excluded set = %+v, want only the tech-only post", feed.Posts)
	}
}

// TestPost_FeedBuilderTrustRanksWithinThePools pins ADR 0033's rank
// blend: two viewers with different trust in the same authors get
// different within-pool order on equal-quality posts — trust in the
// author and the post's ratings combine, so the composed feed stops
// being the same page for everyone.
func TestPost_FeedBuilderTrustRanksWithinThePools(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	dave := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	// Equal quality on both posts for both viewers, so only trust can
	// separate them.
	bobs := mustCreateAt(t, bob, "bob's take", "golang")
	carols := mustCreateAt(t, carol, "carol's take", "golang")
	for _, u := range []*user{alice, dave} {
		rateFor(t, u, bobs, "r1", 0.8, 0.0)
		rateFor(t, u, carols, "r1", 0.8, 0.0)
	}

	// Alice trusts bob under the tag; dave trusts carol. Each viewer's
	// other author is absent from their graph — neutral 0.5.
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", bob.pubkey(), wot.FromLean(0.9, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save alice's trust: %v", err)
	}
	if err := dave.store.WoT().SaveSelfRating(context.Background(), "golang", carol.pubkey(), wot.FromLean(0.9, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save dave's trust: %v", err)
	}

	var a, d post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{}}, &a)
	dave.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{}}, &d)

	if len(a.Posts) != 2 || len(d.Posts) != 2 {
		t.Fatalf("feeds = %d and %d posts, want 2 each", len(a.Posts), len(d.Posts))
	}
	if a.Posts[0].Note.ID != bobs {
		t.Errorf("alice's first = %q, want her trusted bob's %q", a.Posts[0].Note.ID, bobs)
	}
	if d.Posts[0].Note.ID != carols {
		t.Errorf("dave's first = %q, want his trusted carol's %q", d.Posts[0].Note.ID, carols)
	}
}

// TestPost_FeedBuilderBoDOrdersByAuthorTrust pins the unrated pools'
// ADR 0033 order: BoD candidates rank by author trust, not recency,
// while strangers (all neutral, absent from the graph) keep their
// recency order — absent means unknown, never a lying zero.
func TestPost_FeedBuilderBoDOrdersByAuthorTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	eve := newUser(t, net)

	// Both authors are in-graph with different trust; eve posts FIRST
	// so recency alone would put her ahead — trust must overrule it.
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", bob.pubkey(), wot.FromLean(0.9, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save bob trust: %v", err)
	}
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", eve.pubkey(), wot.FromLean(0.2, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save eve trust: %v", err)
	}
	eves := mustCreateAt(t, eve, "eve's unrated", "golang")
	bobs := mustCreateAt(t, bob, "bob's unrated", "golang")

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{}}, &feed)

	if len(feed.Posts) != 2 {
		t.Fatalf("builder returned %d posts, want 2", len(feed.Posts))
	}
	if feed.Posts[0].Note.ID != bobs {
		t.Errorf("first = %q, want the trusted author's %q ahead of %q (BoD orders by trust, not recency)",
			feed.Posts[0].Note.ID, bobs, eves)
	}
}

// TestPost_FeedBuilderEqualTrustKeepsQualityOrder pins the blend's
// monotonicity: when the viewer's trust does not separate the authors,
// quality alone orders the pool — the pre-0033 rank behavior, held by
// the blend rather than by an off switch (TrustShare 0 means the
// default, like every other dial).
func TestPost_FeedBuilderEqualTrustKeepsQualityOrder(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	low := mustCreateAt(t, bob, "mediocre", "golang")
	high := mustCreateAt(t, bob, "excellent", "golang")
	rateFor(t, alice, low, "r1", 0.5, 0.0)
	rateFor(t, alice, high, "r1", 0.9, 0.0)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{}}, &feed)

	if len(feed.Posts) != 2 {
		t.Fatalf("builder returned %d posts, want 2", len(feed.Posts))
	}
	if feed.Posts[0].Note.ID != high {
		t.Errorf("first = %q, want the higher-quality %q (same author, same trust: quality decides)",
			feed.Posts[0].Note.ID, high)
	}
}

// TestPost_FeedBuilderDistrustFloorDemotes pins ADR 0033's distrust
// floor: an author the viewer holds below the floor loses feed slots
// even with a highly-rated post — low trust costs slots before
// quality can earn them back — and the demotion is soft (backfill
// only), never a hard drop.
func TestPost_FeedBuilderDistrustFloorDemotes(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	eve := newUser(t, net)

	// Alice trusts bob (0.9) and holds eve in real distrust — 8 units of
	// negative testimony, P = (0 + 1)/(8 + 2) = 0.1, below the default
	// floor (0.15). (ADR 0039: a low LEAN is no longer a low score —
	// priors pull every finite mass toward ½ — distrust must be stated
	// as mass on the w side, which is exactly what this evidence is.)
	// Eve's post is the HIGHER quality one, so without the floor the
	// blend would rank her first.
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", bob.pubkey(), wot.FromLean(0.9, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save bob trust: %v", err)
	}
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", eve.pubkey(), wot.Evidence{W: 8}, time.Now()); err != nil {
		t.Fatalf("save eve trust: %v", err)
	}
	eves := mustCreateAt(t, eve, "eve's excellent post", "golang")
	bobs := mustCreateAt(t, bob, "bob's decent post", "golang")
	rateFor(t, alice, eves, "r1", 0.9, 0.0)
	rateFor(t, alice, bobs, "r1", 0.5, 0.0)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{}}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("builder returned %d posts, want 2", len(feed.Posts))
	}
	if feed.Posts[0].Note.ID != bobs {
		t.Errorf("first = %q, want the trusted author's %q (below-floor author demoted despite higher quality)",
			feed.Posts[0].Note.ID, bobs)
	}

	// One slot: the demoted post spends no visible slot while a
	// above-floor candidate exists.
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Limit: 1, Rank: &post.FeedRankParams{}}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != bobs {
		t.Fatalf("one-slot feed = %+v, want only the trusted author's post", feed.Posts)
	}
}

// TestPost_FeedBuilderDistrustFloorCoversUnrated pins the gate's
// placement: the floor demotes an author's UNRATED posts out of the
// BoD pool too — benefit of the doubt is for the graph's unknowns,
// not its known lows.
func TestPost_FeedBuilderDistrustFloorCoversUnrated(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	eve := newUser(t, net)

	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", bob.pubkey(), wot.FromLean(0.9, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save bob trust: %v", err)
	}
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", eve.pubkey(), wot.FromLean(0.1, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save eve trust: %v", err)
	}
	// Eve posts FIRST: recency and BoD posture would both put her
	// ahead — the distrust gate must overrule both.
	_ = mustCreateAt(t, eve, "eve's unrated", "golang")
	bobs := mustCreateAt(t, bob, "bob's unrated", "golang")

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{}}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("builder returned %d posts, want 2", len(feed.Posts))
	}
	if feed.Posts[0].Note.ID != bobs {
		t.Errorf("first = %q, want the trusted author's %q (below-floor unrated posts do not ride BoD)",
			feed.Posts[0].Note.ID, bobs)
	}
}

// rateAs saves a rating with full control over rater, author, and
// source -- the stance model's tiers group by real author pubkeys and
// count only the rater's own compass rows, which rateFor's fixed
// "anyone" author cannot express.
func rateAs(t *testing.T, u *user, postID, rater, author string, quality, agreement float64) {
	t.Helper()
	if err := u.store.Ratings().Save(context.Background(), repository.Rating{
		PostID: postID, RaterPubkey: rater, AuthorPubkey: author,
		Quality: quality, Agreement: agreement, CreatedAt: 100,
	}); err != nil {
		t.Fatalf("save rating: %v", err)
	}
}

// TestPost_FeedBuilderOwnAgreementPoolsByOwnSign pins ADR 0033's
// strongest lean: a post the viewer has rated pools by the viewer's
// OWN agreement sign, even when the crowd leans the other way — the
// pre-0033 behavior ignored the viewer's own rating in favor of the
// crowd average.
func TestPost_FeedBuilderOwnAgreementPoolsByOwnSign(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	// Two crowd-agreeing, above-floor posts by different authors (same
	// author would drag both through the stance model together). Alice
	// rated bob's one DISagreeing herself; carol's she never touched.
	own := mustCreateAt(t, bob, "alice disagrees with this one", "golang")
	other := mustCreateAt(t, carol, "alice never rated this one", "golang")
	rateAs(t, alice, own, "r1", bob.pubkey(), 0.8, 0.5)            // crowd: agreeing
	rateAs(t, alice, other, "r1", carol.pubkey(), 0.8, 0.5)        // crowd: agreeing
	rateAs(t, alice, own, alice.pubkey(), bob.pubkey(), 0.8, -0.8) // alice: disagreeing

	// All slots to the agreeing pool: the crowd-sign post fills the
	// quota; alice's own-disagreed post only reaches the page through
	// backfill, after it. (Under the old crowd-sign rule the own-rated
	// post would fill the agreeing slot first — creation order.)
	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Rank: &post.FeedRankParams{
		Quotas: map[string]float64{"agreeing": 1.0},
	}}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("builder returned %d posts, want 2", len(feed.Posts))
	}
	if feed.Posts[0].Note.ID != other {
		t.Errorf("first = %q, want the crowd-agreeing %q (own-rated post pooled by alice's own negative sign)",
			feed.Posts[0].Note.ID, other)
	}
}

// TestPost_FeedBuilderStanceModelSortsUnrated pins the prediction
// half: new unrated posts order by the stance model's confidence
// (abs of the viewer's historical agreement with the author), trust
// as tiebreak — the owner's "as I rate posts the app learns whom I
// agree with, and uses that to sort new unrated posts".
func TestPost_FeedBuilderStanceModelSortsUnrated(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	eve := newUser(t, net)

	// Equal trust for both authors, so trust cannot be the separator;
	// alice's rating history is the only signal: she consistently
	// agreed with bob (+0.9 avg) and mildly disagreed with eve (-0.3).
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", bob.pubkey(), wot.FromLean(0.6, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save bob trust: %v", err)
	}
	if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", eve.pubkey(), wot.FromLean(0.6, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save eve trust: %v", err)
	}
	for i, agree := range []float64{0.9, 0.8, 1.0} {
		old := mustCreateAt(t, bob, fmt.Sprintf("bob's rated #%d", i), "golang")
		rateAs(t, alice, old, alice.pubkey(), bob.pubkey(), 0.5, agree)
	}
	for i, agree := range []float64{-0.2, -0.4} {
		old := mustCreateAt(t, eve, fmt.Sprintf("eve's rated #%d", i), "golang")
		rateAs(t, alice, old, alice.pubkey(), eve.pubkey(), 0.5, agree)
	}

	// Eve's NEW post is created first — recency would put it ahead.
	eves := mustCreateAt(t, eve, "eve's new unrated", "golang")
	bobs := mustCreateAt(t, bob, "bob's new unrated", "golang")

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Limit: 2, Rank: &post.FeedRankParams{
		Quotas: map[string]float64{"bod": 1.0},
	}}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("builder returned %d posts, want 2", len(feed.Posts))
	}
	if feed.Posts[0].Note.ID != bobs {
		t.Errorf("first = %q, want bob's %q (stance model's |0.9| confidence beats eve's |0.3|, recency aside)",
			feed.Posts[0].Note.ID, bobs)
	}
	if feed.Posts[1].Note.ID != eves {
		t.Errorf("second = %q, want eve's %q", feed.Posts[1].Note.ID, eves)
	}
}

// seedAgreePools builds a viewer whose tag window holds nAgree
// crowd-agreeing and nDisagree crowd-disagreeing posts — one
// distinct author each, all rated at 0.8 quality (above the floor),
// none rated by the viewer herself, so the pools are exactly the
// crowd-sign splits and nothing personal interferes.
func seedAgreePools(t *testing.T, nAgree, nDisagree int) (*user, []string, []string) {
	t.Helper()
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	var agreeing, disagreeing []string
	for i := 0; i < nAgree+nDisagree; i++ {
		author := newUser(t, net)
		id := mustCreateAt(t, author, fmt.Sprintf("post #%d", i), "golang")
		sign := 0.5
		if i >= nAgree {
			sign = -0.5
			disagreeing = append(disagreeing, id)
		} else {
			agreeing = append(agreeing, id)
		}
		rateAs(t, alice, id, "r1", author.pubkey(), 0.8, sign)
	}
	return alice, agreeing, disagreeing
}

// countFromIDs counts how many page posts come from the id set.
func countFromIDs(posts []post.PostWithEngagement, ids []string) int {
	set := make(map[string]bool, len(ids))
	for _, id := range ids {
		set[id] = true
	}
	n := 0
	for _, p := range posts {
		if set[p.Note.ID] {
			n++
		}
	}
	return n
}

// TestPost_FeedBuilderDerivedAgreeSplitShiftsWithPools pins ADR
// 0033's derived default: an omitted AgreeSplit centers on the
// viewer's actual pool sizes instead of 0.5-for-everyone, so a
// 6:2 pool shape composes a 3:1 page rather than the flat 2:2 —
// the quota no longer degenerates into backfill for the thin side.
func TestPost_FeedBuilderDerivedAgreeSplitShiftsWithPools(t *testing.T) {
	alice, agreeing, disagreeing := seedAgreePools(t, 6, 2)

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Limit: 4, Rank: &post.FeedRankParams{}}, &feed)
	if len(feed.Posts) != 4 {
		t.Fatalf("builder returned %d posts, want 4", len(feed.Posts))
	}
	if got := countFromIDs(feed.Posts, agreeing); got != 3 {
		t.Errorf("agreeing posts on page = %d, want 3 (derived 0.75 split tilts to the bigger pool)", got)
	}
	if got := countFromIDs(feed.Posts, disagreeing); got != 1 {
		t.Errorf("disagreeing posts on page = %d, want 1", got)
	}
}

// TestPost_FeedBuilderExplicitAgreeSplitWins pins the override half:
// an explicit client number composes exactly what it always
// composed — 0.5 stays the flat 2:2 even over lopsided pools, and a
// value outside (0,1) re-centers to 0.5 as before. The derived
// default never reaches an explicit request.
func TestPost_FeedBuilderExplicitAgreeSplitWins(t *testing.T) {
	alice, agreeing, disagreeing := seedAgreePools(t, 6, 2)

	for _, split := range []float64{0.5, 2.0} {
		var feed post.FeedResponse
		alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Limit: 4, Rank: &post.FeedRankParams{AgreeSplit: split}}, &feed)
		if len(feed.Posts) != 4 {
			t.Fatalf("split %v: builder returned %d posts, want 4", split, len(feed.Posts))
		}
		if got := countFromIDs(feed.Posts, agreeing); got != 2 {
			t.Errorf("split %v: agreeing posts on page = %d, want 2 (explicit dial wins)", split, got)
		}
		if got := countFromIDs(feed.Posts, disagreeing); got != 2 {
			t.Errorf("split %v: disagreeing posts on page = %d, want 2", split, got)
		}
	}
}

// TestPost_FeedBuilderDerivedSplitClampsAtEmptyPool pins the clamp:
// with one agree pool entirely empty the raw ratio is 0 (or 1), and
// the clamp holds the split at the bound instead of letting the
// quota degenerate — the page still fills from whichever pool exists.
func TestPost_FeedBuilderDerivedSplitClampsAtEmptyPool(t *testing.T) {
	alice, _, disagreeing := seedAgreePools(t, 0, 4)
	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "golang", Limit: 4, Rank: &post.FeedRankParams{}}, &feed)
	if len(feed.Posts) != 4 {
		t.Fatalf("empty agree pool: builder returned %d posts, want a full page of 4", len(feed.Posts))
	}
	if got := countFromIDs(feed.Posts, disagreeing); got != 4 {
		t.Errorf("empty agree pool: disagreeing posts on page = %d, want 4", got)
	}

	alice2, agreeing, _ := seedAgreePools(t, 4, 0)
	var feed2 post.FeedResponse
	alice2.handle(t, "feed", post.FeedRequest{Tag: "golang", Limit: 4, Rank: &post.FeedRankParams{}}, &feed2)
	if len(feed2.Posts) != 4 {
		t.Fatalf("empty disagree pool: builder returned %d posts, want a full page of 4", len(feed2.Posts))
	}
	if got := countFromIDs(feed2.Posts, agreeing); got != 4 {
		t.Errorf("empty disagree pool: agreeing posts on page = %d, want 4", got)
	}
}
