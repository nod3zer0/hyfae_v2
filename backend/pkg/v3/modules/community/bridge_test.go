package community_test

// Subjective-logic ticket 10, end to end: the check-vote tally asks the
// Community Notes question of a friend graph — "would a person who
// disagrees with the people who liked this also like it?" A chorus of
// mutually-agreeing supporters (the ticket's four mutually-agreeing
// trusted friends) tops out at plain; the same votes plus one habitual
// dissenter of theirs earn prominent; the same votes through a
// different viewer graph keep their own verdict (per-viewer, the
// fact-checks-06 test shape); the viewer's OWN disagreement with the
// supporters never enters the tier (decision 11's (self, ·) rule,
// pinned by changing it and watching nothing move).
//
// Ticket 11 retired community notes (kind 30005); this test now runs
// the same scenario over an attached-article check instead — the
// tally/tier machinery is generic over checkKey, so the scenario
// carries over unchanged except for the vote's Target/Attacher/DTag
// and the read path (post.getContext's ContextEntry, which exposes
// Tally/Tier/MyVote, in place of the retired community.list/
// NoteVerdict). The author's dissenters-approving flavor line (ADR
// 0034 ticket 10 deliverable 3) had no attachment-side read before
// this change and still doesn't — NoteVerdict.DissentersApproving was
// its only wire exposure, and ContextEntry carries no such field. That
// assertion is dropped here rather than ported; see ticket 11's
// Comments for the follow-up.

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	community "nod3zer0/hyfae-v2/backend/pkg/v3/modules/community"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// seedRatings writes one post's ratings straight into the VIEWER's
// store — the co-rating legs table is fed by rating ingest, and this
// is the ingest, minus the broadcast: the legs are what the viewer's
// node saw, never a global statistic.
func seedRatings(t *testing.T, viewer *user, postID string, sides map[string]float64) {
	t.Helper()
	for rater, agreement := range sides {
		rt := repository.Rating{
			PostID:      postID,
			RaterPubkey: rater,
			Agreement:   agreement,
			Quality:     0.5,
			CreatedAt:   time.Now().Unix(),
		}
		if err := viewer.store.Ratings().Save(context.Background(), rt); err != nil {
			t.Fatalf("seed rating %s on %s: %v", rater, postID, err)
		}
	}
}

func TestCommunity_BridgeSupportersEarnProminenceAndTheAuthorSeesIt(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net) // post author
	bob := newUser(t, net)   // article author: the check
	dave := newUser(t, net)  // the viewer
	frank := newUser(t, net)
	gina := newUser(t, net)
	hank := newUser(t, net)
	ivan := newUser(t, net)
	kate := newUser(t, net) // the camp's habitual dissenter

	postID := publishPost(t, alice, "a claim that needs checking")

	// bob's article, attached locally by everyone who will vote or
	// read its verdict — the attachment-test pattern (each node's
	// checkExists/getContext reads its own ListPostContext row).
	ctx := context.Background()
	for _, u := range []*user{bob, dave, frank, gina, hank, ivan, kate} {
		rev := repository.WikiRevision{
			ID: "rev-atlas", DTag: "atlas", Title: "Atlas",
			Content: "the article body", AuthorPubkey: bob.pubkey(), CreatedAt: 1700000000,
		}
		if err := u.store.Wiki().SaveRevision(ctx, rev); err != nil {
			t.Fatalf("save revision: %v", err)
		}
		u.handle(t, "post", "attachContext", post.AttachContextRequest{
			PostID: postID, AuthorPubkey: bob.pubkey(), DTag: "atlas", RevisionID: "rev-atlas",
		}, nil)
	}

	// Six co-rated posts: bob and the four friends always take one
	// side, kate always the other. Every camp pair reads an echo
	// (conflicts 0 of 6); every (kate, member) and (kate, bob) pair
	// reads habitual dissent (6 of 6 — rate 7/8).
	camp := []*user{bob, frank, gina, hank, ivan}
	seeds := make([]string, 0, 6)
	for i := 1; i <= 6; i++ {
		seeds = append(seeds, publishPost(t, alice, "seed post "+string(rune('0'+i))))
	}
	for _, seed := range seeds {
		sides := map[string]float64{kate.pubkey(): -1}
		for _, u := range camp {
			sides[u.pubkey()] = 1
		}
		seedRatings(t, dave, seed, sides)
		// The author's own node saw the same history — the
		// dissenters-approving line reads BOB's legs, not dave's
		// (display flavor only; see the file doc comment — no read
		// path exercises it here since ticket 11).
		seedRatings(t, bob, seed, sides)
	}

	// dave's trust: overall opens each voter's ingest gate, and
	// fn:fact-checking sets every carrier weight at 0.3.
	for _, voter := range append(append([]*user{}, camp[1:]...), kate) {
		if err := dave.store.WoT().SaveSelfRating(ctx, "", voter.pubkey(), wot.FromLean(0.5, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("save overall trust: %v", err)
		}
		if err := dave.store.WoT().SaveSelfRating(ctx, "fn:fact-checking", voter.pubkey(), wot.FromLean(0.3, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("save carrier weight: %v", err)
		}
	}

	// bob's own read: kate's vote must CARRY weight for him before she
	// can be named an approving dissenter — a weightless supporter is
	// not evidence, on the author's node either.
	if err := bob.store.WoT().SaveSelfRating(ctx, "", kate.pubkey(), wot.FromLean(0.5, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save bob's overall trust of kate: %v", err)
	}
	if err := bob.store.WoT().SaveSelfRating(ctx, "fn:fact-checking", kate.pubkey(), wot.FromLean(0.3, wot.OverrideMass), time.Now()); err != nil {
		t.Fatalf("save bob's carrier weight of kate: %v", err)
	}

	vote := func(u *user, agree bool) {
		u.handle(t, "community", "vote", community.VoteRequest{
			PostID: postID, Target: "attachment", CheckAuthor: bob.pubkey(),
			Attacher: u.pubkey(), DTag: "atlas", Agree: agree,
		}, nil)
	}
	verdict := func(u *user) post.ContextEntry {
		var got post.GetContextResponse
		u.handle(t, "post", "getContext", post.GetContextRequest{PostID: postID}, &got)
		if len(got.Contexts) != 1 {
			t.Fatalf("%s's contexts = %d, want the one attachment", u.pubkey()[:8], len(got.Contexts))
		}
		return got.Contexts[0]
	}

	// The ticket's acceptance sentence, first half: FOUR
	// mutually-agreeing trusted supporters — a clone chorus, and the
	// legs table proves it — reach plain, not prominent, however heavy
	// their weights. (The discount also bites inside the tally itself,
	// pinned in bridge_unit_test.go's 0.5-vs-1.5.)
	for _, u := range []*user{frank, gina, hank, ivan} {
		vote(u, true)
	}
	got := verdict(dave)
	if got.Tier != "plain" {
		t.Fatalf("four agreeing friends tier = %q, want plain (one camp's word is not the community's)", got.Tier)
	}
	plainTally := got.Tally

	// Second half: their habitual dissenter joins them — and the
	// dissenting CAMP showing up on the same side is exactly what
	// prominent means.
	vote(kate, true)
	got = verdict(dave)
	if got.Tier != "prominent" {
		t.Fatalf("with a cross-camp pair tier = %q, want prominent", got.Tier)
	}
	if got.Tally <= plainTally {
		t.Fatalf("kate's agree moved nothing: tally %v → %v", plainTally, got.Tally)
	}

	// Per-viewer, the fact-checks-06 shape: the same votes through
	// frank's graph read by FRANK — his own vote at weight 1, nobody
	// else's weight, no legs naming a cross-camp pair he can see —
	// stay plain.
	frankVerdict := verdict(frank)
	if frankVerdict.Tier != "plain" {
		t.Fatalf("frank's own verdict = %q, want plain (one weighted supporter, never a pair)", frankVerdict.Tier)
	}

	// The (self, ·) prohibition: dave now rates all six seeds AGAINST
	// the whole camp, making (dave, everyone) a prominent-dissenter
	// pair. The tier and the tally must not twitch — self-legs feed
	// display flavor in ticket 09's badge, never weights here.
	for _, seed := range seeds {
		seedRatings(t, dave, seed, map[string]float64{dave.pubkey(): -1})
	}
	after := verdict(dave)
	if after.Tier != "prominent" || after.Tally != got.Tally {
		t.Fatalf("self-dissent changed the verdict: (%q, %v) → (%q, %v)", got.Tier, got.Tally, after.Tier, after.Tally)
	}

	// The author's view (ticket 10 deliverable 3): bob sees his own
	// article — prominent as ever, the own-check rule.
	author := verdict(bob)
	if author.Tier != "prominent" {
		t.Fatalf("the author's own check = %q, want prominent (own check)", author.Tier)
	}
}
