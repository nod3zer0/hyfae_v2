package rating_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// follow seeds a one-way follow edge on whosever store — the graph the
// endorsement gate reads. Bypasses the follow module's protocol, which
// is irrelevant to what these tests prove.
func follow(t *testing.T, follower *user, target *user) {
	t.Helper()
	if err := follower.store.Follows().ReplaceAll(context.Background(), follower.pubkey(), []string{target.pubkey()}, 1); err != nil {
		t.Fatalf("seed follow: %v", err)
	}
}

// deliver pushes a signed event straight into the engine's subscription
// dispatch, the shape the pump uses in production.
func deliver(t *testing.T, u *user, evt *nostr.Event) {
	t.Helper()
	u.engine.DeliverEvent(evt)
}

// signedEndorsement signs a kind:6/7/5 event as endorser, as the wire
// would deliver it. The event's Tags carry the target.
func signedEndorsement(t *testing.T, endorser *user, evt *nostr.Event) {
	t.Helper()
	evt.PubKey = endorser.pubkey()
	if err := endorser.id.Signer.Sign(evt); err != nil {
		t.Fatalf("sign endorsement: %v", err)
	}
}

// TestEndorsement_RepostFromFollowedAuthorDerivesTrust proves mechanism
// A end-to-end: bob follows carol; carol reposts alice's post; bob has
// independently compass-rated that same post high; carol's lean agreed
// with bob's verdict, so carol's derived trust in the post's tag rises
// to the implicit cap.
func TestEndorsement_RepostFromFollowedAuthorDerivesTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	// Bob's own compass verdict: high quality. Carol's repost is a
	// prediction of exactly this verdict.
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1.0}, nil)

	evt := &nostr.Event{Kind: 6, Content: string(created.Note.Raw), CreatedAt: nostr.Now()}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt)
	deliver(t, bob, evt)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if !trust.Found || trust.Score == 0 {
		t.Fatalf("trust(golang, carol) = %+v, want found (repost aligned with bob's own verdict)", trust)
	}
	if trust.Score > 0.5 {
		t.Fatalf("trust(golang, carol) = %v, want <= implicit cap 0.5", trust.Score)
	}
}

// TestEndorsement_RepostFromStrangerDerivesNothing proves Q3's scoping:
// a repost from someone bob does not follow changes nothing.
func TestEndorsement_RepostFromStrangerDerivesNothing(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1.0}, nil)

	evt := &nostr.Event{Kind: 6, Content: string(created.Note.Raw), CreatedAt: nostr.Now()}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt)
	deliver(t, bob, evt)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if trust.Found && trust.Score != 0 {
		t.Fatalf("trust(golang, carol) = %+v, want not found (strangers derive nothing)", trust)
	}
}

// TestEndorsement_NegativeReactionLowersDerivedTrust proves the
// opposition leg: carol's "-" reaction on a post bob rated high is a
// wrong prediction, so carol's derived trust falls below the neutral
// baseline.
func TestEndorsement_NegativeReactionLowersDerivedTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1.0}, nil)

	evt := &nostr.Event{Kind: 7, Content: "-", CreatedAt: nostr.Now()}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt)
	deliver(t, bob, evt)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if trust.Found && trust.Score >= 0.5 {
		t.Fatalf("trust(golang, carol) = %+v, want < 0.5 (opposition to bob's verdict)", trust)
	}
}

// TestEndorsement_EmojiReactionIsIgnored proves Q1's no-sentiment-
// guessing rule: a non +/-/empty reaction content derives nothing.
func TestEndorsement_EmojiReactionIsIgnored(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1.0}, nil)

	evt := &nostr.Event{Kind: 7, Content: "👍", CreatedAt: nostr.Now()}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt)
	deliver(t, bob, evt)

	// The derived row must not exist at all. rating.get reads self's own
	// row, so prove absence through the alignment effect: an emoji
	// reaction derives nothing, and the community summary still shows
	// only bob's own rating (numRaters 1, not 2).
	var feed post.FeedResponse
	bob.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Posts) == 0 {
		t.Fatal("golang feed empty after rating")
	}
	if feed.Posts[0].NumRaters != 1 {
		t.Fatalf("numRaters = %d, want 1 (emoji reaction must not derive a row)", feed.Posts[0].NumRaters)
	}
}

// TestEndorsement_DeletionRetractsDerivedSignal proves Q6: a NIP-09
// kind:5 deletion naming the endorsement event retracts the derived row
// and recomputes the endorser's trust back toward unknown.
func TestEndorsement_DeletionRetractsDerivedSignal(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1.0}, nil)

	evt := &nostr.Event{Kind: 6, Content: string(created.Note.Raw), CreatedAt: nostr.Now()}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt)
	deliver(t, bob, evt)

	// Sanity: derived row exists and trust moved.
	var before rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &before)
	if !before.Found {
		t.Fatal("derived trust missing before deletion (setup failed)")
	}

	// NIP-09 deletion from carol naming her endorsement event.
	del := &nostr.Event{Kind: nostr.KindDeletion, Content: "", CreatedAt: nostr.Now()}
	del.Tags = append(del.Tags, nostr.Tag{"e", evt.ID})
	signedEndorsement(t, carol, del)
	deliver(t, bob, del)

	// After retraction the endorser's only alignment pair is gone, so
	// their derived trust reverts to not-found (no doubly-judged posts
	// remain: the pair (post, carol) row was the sole material).
	var after rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &after)
	if after.Found && after.Score != 0 {
		t.Fatalf("trust(golang, carol) after retraction = %+v, want not-found (signal retracted)", after)
	}
}

// TestEndorsement_CompassOutranksDerived proves Q7's collapse rule:
// an explicit compass rating by the same rater is never overwritten by
// a later derived signal on the same post.
func TestEndorsement_CompassOutranksDerived(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	// Carol's explicit compass rating first.
	carol.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: 0.9, Quality: 0.9}, nil)

	// Then carol's repost of the same post arrives on bob's wire.
	evt := &nostr.Event{Kind: 6, Content: string(created.Note.Raw), CreatedAt: nostr.Now()}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt)
	deliver(t, bob, evt)

	// The rating row bob holds for (post, carol) must still be carol's
	// explicit compass rating, not a derived row — the direct store
	// read is the honest assertion (rating.get reads self's row only,
	// so it can't observe carol's).
	row, err := bob.store.Ratings().Get(context.Background(), created.Note.ID, carol.pubkey())
	if err != nil {
		t.Fatalf("get rating row: %v", err)
	}
	if row.Source != "compass" || row.Quality != 0.9 {
		t.Fatalf("rating row = %+v, want compass source with quality 0.9 (compass outranks derived)", row)
	}
}

// TestEndorsement_ReplayDoesNotStack proves idempotence: the same
// endorsement event delivered twice stores one row, one trust effect.
func TestEndorsement_ReplayDoesNotStack(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1.0}, nil)

	evt := &nostr.Event{Kind: 6, Content: string(created.Note.Raw), CreatedAt: nostr.Now()}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt)
	deliver(t, bob, evt)
	deliver(t, bob, evt)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if !trust.Found || trust.Score != 0.5 {
		t.Fatalf("trust(golang, carol) = %+v, want exactly the implicit cap 0.5 (one aligned pair, no stacking)", trust)
	}
}

// TestEndorsement_OwnRatingDoesNotTouchCompassCoRater proves the
// mechanism-A maintenance hook stays scoped to derived rows: when self
// rates a post a friend rated with the compass (no endorsement
// involved), the friend's compass-built trust must survive the
// post-rating maintenance recompute untouched. The bug this pins:
// recomputeAfterOwnRating used to recompute every co-rater through the
// capped alignment formula, overwriting explicit-rating trust.
func TestEndorsement_OwnRatingDoesNotTouchCompassCoRater(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	// Carol's explicit compass rating builds her trust through the
	// ordinary aggregation path — the kind of trust mechanism A never
	// built.
	carol.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: 1.0, Quality: 1.0}, nil)

	// Bob rates the same post: the maintenance hook fires for every
	// co-rater, but only derived-row raters may be recomputed.
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1.0}, nil)

	// Carol's row is still her compass rating, not an alignment
	// overwrite (the store read is the honest observable).
	row, err := bob.store.Ratings().Get(context.Background(), created.Note.ID, carol.pubkey())
	if err != nil {
		t.Fatalf("get carol's rating row: %v", err)
	}
	if row.Source != "compass" || row.Quality != 1.0 {
		t.Fatalf("carol's row = %+v, want untouched compass 1.0", row)
	}
}

// TestEndorsement_StaleReplayDoesNotOverwriteNewerDerivedRow proves
// Q6's created_at guard discipline on the derived path: rows key by
// (post, rater), so a kind:6 and a later kind:7 from the same endorser
// collide — whichever event is newer must win, regardless of arrival
// order. A replayed older event overwrites nothing.
func TestEndorsement_StaleReplayDoesNotOverwriteNewerDerivedRow(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	// The older signal first: carol's repost at t.
	repost := &nostr.Event{Kind: 6, Content: string(created.Note.Raw), CreatedAt: nostr.Now()}
	repost.Tags = append(repost.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, repost)
	deliver(t, bob, repost)

	// The newer signal: carol's "-" reaction at t+100, arriving later.
	reaction := &nostr.Event{Kind: 7, Content: "-", CreatedAt: nostr.Now() + 100}
	reaction.Tags = append(reaction.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, reaction)
	deliver(t, bob, reaction)

	// The stale replay of the older repost, after the newer row landed.
	deliver(t, bob, repost)

	row, err := bob.store.Ratings().Get(context.Background(), created.Note.ID, carol.pubkey())
	if err != nil {
		t.Fatalf("get derived row: %v", err)
	}
	if row.Source != "reaction" {
		t.Fatalf("row source = %q, want reaction (newer signal wins over stale replay)", row.Source)
	}
	if row.SourceEventID != reaction.ID {
		t.Fatalf("row sourceEventId = %q, want the reaction's event id", row.SourceEventID)
	}
}

// TestEndorsement_SameSecondTieIsArrivalOrderIndependent pins the
// replay guard's tie-break: Nostr timestamps are second-granular, so
// a reaction and a repost from the same endorser inside one second is
// reachable without clock games. The guard drops strictly-older
// events, and the store's upsert is unconditional (precedence is
// module-layer policy by its own comment), so without a same-second
// tie-break the LAST-DELIVERED event won regardless of which actually
// happened last. The events' own ids break the tie lexicographically:
// whichever order the two same-second events arrive in, the final
// derived row is the same — observed through friendAgreements, which
// reads the friend's stored row at full precision.
func TestEndorsement_SameSecondTieIsArrivalOrderIndependent(t *testing.T) {
	// One scenario, two observers: the signed events (and therefore
	// their ids, the tie-break's input) are built ONCE and delivered
	// to two engines in opposite orders. The original shape built a
	// fresh scenario per order with fresh identities per run, so
	// WHICH event carried the higher id differed run to run — each
	// scenario was internally deterministic but the cross-scenario
	// assertion flipped with the key draw (~50% flake, verified
	// pre-existing at the parent commit of the change that found it).
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	carol := newUser(t, net)
	// Two observers, both following and befriending carol, each with
	// their own engine — the same endorsement pair judged twice.
	bob1 := newUser(t, net)
	follow(t, bob1, carol)
	befriend(t, bob1, carol)
	bob2 := newUser(t, net)
	follow(t, bob2, carol)
	befriend(t, bob2, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	ts := nostr.Now()
	// A negative reaction and a support repost, same second, same
	// endorser, same target — differing only in id (their contents
	// differ, so the signed ids differ).
	rx := &nostr.Event{Kind: 7, Content: "-", CreatedAt: ts}
	rx.Tags = append(rx.Tags, nostr.Tag{"e", created.Note.ID})
	signedEndorsement(t, carol, rx)

	rp := &nostr.Event{Kind: 6, Content: string(created.Note.Raw), CreatedAt: ts}
	rp.Tags = append(rp.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, rp)

	agreementFor := func(t *testing.T, bob *user, friend string) float64 {
		var resp rating.FriendAgreementsResponse
		bob.handle(t, "rating", "friendAgreements", rating.FriendAgreementsRequest{PostID: created.Note.ID}, &resp)
		for _, a := range resp.Agreements {
			if a.FriendPubkey == friend {
				return a.Agreement
			}
		}
		t.Fatalf("no friendAgreements row for %s", friend)
		return 0
	}

	// Order 1: reaction delivered first, repost second.
	deliver(t, bob1, rx)
	deliver(t, bob1, rp)

	// Order 2: repost delivered first, reaction second.
	deliver(t, bob2, rp)
	deliver(t, bob2, rx)

	a1 := agreementFor(t, bob1, carol.pubkey())
	a2 := agreementFor(t, bob2, carol.pubkey())
	if a1 != a2 {
		t.Fatalf("same-second tie resolved by delivery order: order1 agreement = %v, order2 = %v (want identical, the higher-id event wins either way)", a1, a2)
	}
}
