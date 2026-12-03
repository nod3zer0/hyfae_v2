package post_test

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// TestPost_FeedBuilderStructureAndRolesNeverScore pins ADR 0055
// section 4's Wall 1: feed_builder scoring reads no structural axis and
// no role policy. The same page is built twice — once for a viewer
// carrying an extreme role policy (a vouch grant over one author, an
// exclusion over the other) with BOTH authors' structural facts loaded
// to maximum standing, once without either — and the two orders must
// agree exactly. Structure answers nothing about content quality, and
// a role must not become a ranking boost: either input reaching
// poolScore would reorder the page and fail here.
//
// The moderation write leg (Wall 2, the moderation side) is exercised
// in the same harness: a person flag cast against one author leaves the
// feed order untouched — an honored flag hides an author from honoring
// viewers, it never demotes them for anyone else and never writes an
// opinion axis.
//
// ADR 0033's distinct-feeds pin is the precedent for feed-level
// equality tests. The page's ordering must be score-determined before
// the wall holds anything: rated quality separates the authors' scores
// far beyond any tiebreak, so a reorder is a real input, not an
// equal-score tie.
func TestPost_FeedBuilderStructureAndRolesNeverScore(t *testing.T) {
	build := func(withPolicy bool) []string {
		t.Helper()
		net := &enginetest.FakeNetwork{}
		// Moderation boots beside post on every node: the role ops and
		// the person-flag write need the module live, the blocked-sender
		// harness's arrangement.
		withModeration := func() *user {
			u := newUserModuleSet(t, net, map[string]module.ModuleInfo{
				"post":       (&post.Post{}).HyfaeModule(),
				"comment":    (&comment.Comment{}).HyfaeModule(),
				"rating":     (&rating.Rating{}).HyfaeModule(),
				"moderation": (&moderation.Moderation{}).HyfaeModule(),
			})
			// newUserModuleSet leaves the net field unset (its harness
			// publishes raw events itself); the timestamped-create
			// helper reads it.
			u.net = net
			return u
		}
		alice := withModeration()
		bob := withModeration()
		carol := withModeration()
		iris := withModeration()

		// Four posts at staggered timestamps from two authors; alice's
		// WoT rates bob strongly and carol negatively, so the page's
		// ordering is score-determined (any input reaching poolScore
		// reorders, nothing rides a tiebreak).
		base := time.Now().Add(-time.Hour).Unix()
		_ = createAtTime(t, bob, "bob one", base, "golang")
		_ = createAtTime(t, carol, "carol one", base+10, "golang")
		_ = createAtTime(t, bob, "bob two", base+20, "golang")
		_ = createAtTime(t, carol, "carol two", base+30, "golang")
		if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", bob.pubkey(),
			wot.FromLean(0.9, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("seed bob trust: %v", err)
		}
		if err := alice.store.WoT().SaveSelfRating(context.Background(), "golang", carol.pubkey(),
			wot.FromLean(0.1, wot.OverrideMass), time.Now()); err != nil {
			t.Fatalf("seed carol trust: %v", err)
		}

		if withPolicy {
			// The extreme role policy: vouch one author, exclude the
			// other (the exclusion zeroes their flagging voice — the
			// only place roles act, per ADR 0055's boundary table).
			var resp moderation.VouchesResponse
			alice.handleModule(t, "moderation", "setVouches", moderation.VouchesRequest{Pubkeys: []string{bob.pubkey()}}, &resp)
			var policy moderation.SetFlaggerPolicyResponse
			alice.handleModule(t, "moderation", "flaggerPolicy.set", moderation.SetFlaggerPolicyRequest{Excluded: []string{carol.pubkey()}}, &policy)

			// Maximum structural standing for BOTH authors: four years
			// of continuous multi-kind presence, seeded into alice's
			// own first-seen record — the record the read path loads.
			now := time.Now()
			for _, author := range []string{bob.pubkey(), carol.pubkey()} {
				if err := alice.store.FirstSeen().RecordObservation(context.Background(), author, 1, now.Add(-24*365*4*time.Hour)); err != nil {
					t.Fatalf("RecordObservation tenure: %v", err)
				}
				for k := int64(2); k <= 6; k++ {
					if err := alice.store.FirstSeen().RecordObservation(context.Background(), author, k, now); err != nil {
						t.Fatalf("RecordObservation kinds: %v", err)
					}
				}
			}

			// The moderation write, cast against carol by a third
			// party: the person-flag path must leave the opinion axes —
			// and therefore the feed order — untouched.
			iris.handleModule(t, "moderation", "flagPerson", moderation.FlagPersonRequest{
				Pubkey: carol.pubkey(), Namespace: "ugc", Value: "harassment", Reason: "wall 2 write",
			}, &moderation.FlagPersonResponse{})
		}

		var feed post.FeedResponse
		alice.handle(t, "feed", post.FeedRequest{
			Tag:  "golang",
			Rank: &post.FeedRankParams{},
		}, &feed)
		// Each build boots fresh identities, so event IDs cannot match
		// across runs; the CONTENT sequence is the identical order two
		// identical feeds produce.
		out := make([]string, 0, len(feed.Posts))
		for _, p := range feed.Posts {
			out = append(out, p.Note.Content)
		}
		// Guard the guard: the page must hold every post both times,
		// so an equality can never pass by both runs dropping content.
		if len(out) != 4 {
			t.Fatalf("feed returned %d posts, want 4 (withPolicy=%v): %v", len(out), withPolicy, out)
		}
		// And the opinion ordering must actually hold: bob's posts
		// above carol's, or the pin is asserting nothing.
		if out[0] != "bob two" || out[1] != "bob one" || out[2] != "carol two" || out[3] != "carol one" {
			t.Fatalf("opinion ordering absent (withPolicy=%v): %v", withPolicy, out)
		}
		return out
	}

	plain := build(false)
	loaded := build(true)
	for i := range plain {
		if plain[i] != loaded[i] {
			t.Fatalf("structure/role inputs moved the feed: position %d is %q plain, %q loaded\nplain:  %v\nloaded: %v", i, plain[i], loaded[i], plain, loaded)
		}
	}
}
