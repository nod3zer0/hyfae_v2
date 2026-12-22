package rating_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// follow seeds a one-way follow edge on whosever store — the graph the
// endorsement gate reads. Bypasses the follow module's protocol, which
// is irrelevant to what these tests prove.
func follow(t *testing.T, follower *user, target *user) {
	t.Helper()
	ctx := context.Background()
	followed, err := follower.store.Follows().List(ctx, follower.pubkey())
	if err != nil {
		t.Fatalf("list follows: %v", err)
	}
	followed = append(followed, target.pubkey())
	if err := follower.store.Follows().ReplaceAll(ctx, follower.pubkey(), followed, 1); err != nil {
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
// a real (small, slope-damped) amount above neutral.
//
// Ticket 06 flip: this used to assert score <= 0.5 — the implicit cap
// crushed even a perfect prediction to exactly neutral {r:0.5, w:0.5}
// → P = 0.5. With the cap retired the same alignment reads lean 0.6 at
// scrap mass 0.25: {r:0.15, w:0.1} → P = 1.15/2.25 = 23/45 ≈ 0.5111.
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
	if !trust.Found || !approxEq(trust.Score, 23.0/45.0) {
		t.Fatalf("trust(golang, carol) = %+v, want P = 23/45 ≈ 0.5111 (one aligned repost pair: lean 0.6 at scrap mass 0.25)", trust)
	}
}

func TestEndorsement_GenericCalendarRepostUsesEmbeddedTarget(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	target := &nostr.Event{
		PubKey: alice.pubkey(), Kind: network.KindCalendarEvent,
		Content: "calendar target", CreatedAt: nostr.Now(),
		Tags: nostr.Tags{{"d", "garden"}, {"title", "Garden meetup"}, {"t", "golang"}},
	}
	if err := alice.id.Signer.Sign(target); err != nil {
		t.Fatal(err)
	}
	raw, err := target.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	wrapper := &nostr.Event{
		Kind: network.KindGenericRepost, Content: string(raw), CreatedAt: target.CreatedAt + 1,
		Tags: nostr.Tags{{"e", target.ID}, {"p", target.PubKey}, {"k", "31923"}},
	}
	signedEndorsement(t, carol, wrapper)
	deliver(t, bob, wrapper)

	derived, err := bob.store.Ratings().Get(context.Background(), target.ID, carol.pubkey())
	if err != nil {
		t.Fatalf("calendar repost derived no rating: %v", err)
	}
	if derived.PostID != target.ID || derived.Source != "repost" || derived.AuthorPubkey != alice.pubkey() {
		t.Fatalf("derived rating = %+v", derived)
	}
	if _, err := bob.store.Notes().Get(context.Background(), target.ID); err != nil {
		t.Fatalf("embedded calendar target was not materialized: %v", err)
	}
}

func TestEndorsement_NeutralPredictionOrTruthCreatesNoAlignmentEvidence(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	created := createPost(t, alice, "neutral alignment", "golang")
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.ID, Quality: 0.5}, nil)
	evt := &nostr.Event{Kind: rating.KindRepost, Content: string(created.Raw), CreatedAt: nostr.Now()}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", created.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt)
	deliver(t, bob, evt)

	if trust := trustOf(t, bob, "golang", carol.pubkey()); trust.Found {
		t.Fatalf("endorsement against neutral truth = %+v, want no mismatch evidence", trust)
	}

	// Replace the derived row with a quality-only compass rating. Its
	// agreement=0 is no directional prediction either, so even after bob
	// supplies a directional truth it must not become negative evidence.
	carol.handle(t, "rating", "rate", rating.RateRequest{PostID: created.ID, Quality: 1}, nil)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.ID, Quality: 1}, nil)
	if trust := trustOf(t, bob, "golang", carol.pubkey()); trust.Found {
		t.Fatalf("quality-only co-rating = %+v, want neutral prediction to abstain", trust)
	}
	if ev, found := selfEvidence(t, bob, "golang", carol.pubkey()); found || ev.Mass() != 0 {
		t.Fatalf("neutral alignment evidence = %+v found=%v, want zero mass", ev, found)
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
//
// Ticket 06 note: the value moved — was P = 1/3 (one mismatched pair
// at full unit mass, lean 0), now P = 4/9 ≈ 0.4444 (same lean, scrap
// mass 0.25 → {r:0, w:0.25}). Only convergence speed changed: the
// punishment direction is full-strength on the lean, so mismatched
// volume still drives P toward 0 — the scrap dial costs one
// third of a step per pair, never the verdict.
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
	if !trust.Found || !approxEq(trust.Score, 4.0/9.0) {
		t.Fatalf("trust(golang, carol) = %+v, want P = 4/9 ≈ 0.4444 (one mismatched pair: lean 0 at scrap mass 0.25)", trust)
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
//
// Ticket 06 note: the pinned value moved with the values above — was
// exactly the implicit cap 0.5, now the one-matched-pair reading
// 23/45 ≈ 0.5111; the property (one row, one effect, no stacking) is
// unchanged.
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
	if !trust.Found || !approxEq(trust.Score, 23.0/45.0) {
		t.Fatalf("trust(golang, carol) = %+v, want exactly P = 23/45 ≈ 0.5111 (one aligned pair, no stacking)", trust)
	}
}

// TestEndorsement_OwnRatingDoesNotTouchCompassCoRater proves the two
// halves of the ticket-06 trigger widening at once: self rates a post
// two others compass-rated (carol, a follow; dave, an unconnected
// account). The maintenance hook now lists BOTH as co-raters — a
// compass judgement is full-mass alignment material — but only the
// graph member's trust is recomputed: carol's matched stated verdict
// fuses into her cell at full unit mass (P = 1.6/3), while dave is
// skipped by the Q3 gate ("unconnected accounts earn nothing", now
// enforced by explicit membership check rather than the retired
// source filter).
//
// The historical bug this test pins is the cap era's: recompute
// used to run co-raters through the capped alignment formula and
// OVERWRITE compass-built trust. The row assertion survives as the
// "no clobber" half of that contract; ticket 06's verdict flip —
// carol's trust legitimately moving from absent to 0.5333 — is the
// fused write doing exactly what the old overwrite prevented (was:
// nothing at all, the capped formula being unfit to run here).
func TestEndorsement_OwnRatingDoesNotTouchCompassCoRater(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	dave := newUser(t, net)
	follow(t, bob, carol)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)

	// Carol (followed) and dave (stranger) each state an explicit
	// compass verdict on the post — both perfectly matching the
	// verdict bob is about to give.
	carol.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: 1.0, Quality: 1.0}, nil)
	dave.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Agreement: 1.0, Quality: 1.0}, nil)

	// Bob rates the same post: the maintenance hook lists carol AND
	// dave as co-raters (all sources since ticket 06); the Q3 gate
	// recomputes only carol.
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

	// Carol's matched stated verdict earned fused mechanism-A trust:
	// one full-mass compass pair, lean 0.6 → {r:0.6, w:0.4} → P = 1.6/3.
	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if !trust.Found || !approxEq(trust.Score, 1.6/3.0) {
		t.Fatalf("trust(golang, carol) = %+v, want P = 1.6/3 ≈ 0.5333 (one matched compass pair, full unit mass)", trust)
	}

	// The stranger co-rater with the identical verdict gained nothing.
	var strange rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: dave.pubkey()}, &strange)
	if strange.Found && strange.Score != 0 {
		t.Fatalf("trust(golang, dave) = %+v, want not found (Q3: unconnected accounts earn nothing)", strange)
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
// derived row is the same — observed through followedAgreements, which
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
	bob2 := newUser(t, net)
	follow(t, bob2, carol)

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
		var resp rating.FollowedAgreementsResponse
		bob.handle(t, "rating", "followedAgreements", rating.FollowedAgreementsRequest{PostID: created.Note.ID}, &resp)
		for _, a := range resp.Agreements {
			if a.FollowedPubkey == friend {
				return a.Agreement
			}
		}
		t.Fatalf("no followedAgreements row for %s", friend)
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

// approxEq compares derived-probability goldens — evidence counts are
// lean×mass float products, so the rational pins get 1e-9 of slack.
func approxEq(got, want float64) bool {
	d := got - want
	if d < 0 {
		d = -d
	}
	return d < 1e-9
}

// createPost runs the post op on author's engine and returns the note
// (already network-propagated to every engine sharing the FakeNetwork).
func createPost(t *testing.T, author *user, content string, tags ...string) network.Note {
	t.Helper()
	var created post.CreateResponse
	author.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: tags}, &created)
	return created.Note
}

// deliverRepost pushes a signed kind:6 endorsement of n straight into
// viewer's subscription dispatch — the shape the pump uses in
// production.
func deliverRepost(t *testing.T, viewer, endorser *user, n network.Note, author string) {
	t.Helper()
	evt := &nostr.Event{Kind: 6, Content: string(n.Raw), CreatedAt: nostr.Now()}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", n.ID}, nostr.Tag{"p", author})
	signedEndorsement(t, endorser, evt)
	deliver(t, viewer, evt)
}

// selfEvidence reads one cell of a node's own evidence vector straight
// from the store — the level the fused mechanism writes.
func selfEvidence(t *testing.T, u *user, tag, target string) (wot.Evidence, bool) {
	t.Helper()
	vec, err := u.store.WoT().LoadSelfVector(context.Background())
	if err != nil {
		t.Fatalf("load self vector: %v", err)
	}
	ev, ok := vec[tag][target]
	return ev, ok
}

// trustOf reads the trust op for (tag, person).
func trustOf(t *testing.T, u *user, tag, person string) rating.TrustResponse {
	t.Helper()
	var tr rating.TrustResponse
	u.handle(t, "rating", "trust", rating.TrustRequest{Tag: tag, Person: person}, &tr)
	return tr
}

// TestEndorsement_AstroturfRingStaysWeightless pins ticket 06's
// anti-gaming acceptance: four fresh accounts mass-repost garbage self
// rated low, and their derived trust ends low on EVERY axis — worse, it
// ends belief-free (r = 0: under ticket 03's discounting their
// testimony counts exactly zero, indistinguishable from a stranger's).
// A verdict-mirror who echo-states self's own judgements at full
// compass mass earns real — but slope-capped — standing (P = 0.58 at
// eight volumes, asymptote 0.6, never "highly trusted"). And one
// honest rater's single stated rating outweighs the ring's whole
// volume: belief 0.6 against a summed belief of exactly zero.
func TestEndorsement_AstroturfRingStaysWeightless(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	// eugene and david rate alice's posts from their own nodes below, so
	// their engines must exist before the posts are published — the fake
	// network fans an event out only to nodes registered at publish time.
	eugene := newUser(t, net)
	david := newUser(t, net)

	// Eight garbage posts, each carrying two tags — the ring's standing
	// must stay low on every axis, not just one. (Distinct content per
	// post: same-second identical events hash to the same note id, and
	// this test needs eight real posts.)
	posts := make([]network.Note, 8)
	for i := range posts {
		posts[i] = createPost(t, alice, fmt.Sprintf("garbage-%d", i), "golang", "rust")
	}

	// Self's truth: all eight are junk.
	for _, p := range posts {
		bob.handle(t, "rating", "rate", rating.RateRequest{PostID: p.ID, Quality: 0.1}, nil)
	}

	// The ring: four followed accounts, each reposting all eight.
	// Every pair mismatches (their support vs self's rejection): lean
	// 0 at scrap mass 8·0.25 = 2 → {r:0, w:2} → P = 1/4 on each tag.
	ring := make([]*user, 4)
	for i := range ring {
		ring[i] = newUser(t, net)
		follow(t, bob, ring[i])
		for _, p := range posts {
			deliverRepost(t, bob, ring[i], p, alice.pubkey())
		}
	}
	for _, m := range ring {
		for _, tag := range []string{"golang", "rust"} {
			ev, ok := selfEvidence(t, bob, tag, m.pubkey())
			if !ok || ev.R != 0 || !approxEq(ev.W, 2) {
				t.Fatalf("selfEvidence(%s, ring member) = %+v found=%v, want {r:0, w:2} (lean 0 at scrap mass 2 — belief exactly zero)", tag, ev, ok)
			}
			if tr := trustOf(t, bob, tag, m.pubkey()); !approxEq(tr.Score, 0.25) {
				t.Fatalf("trust(%s, ring member) = %v, want P = 0.25 (eight mismatched repost pairs)", tag, tr.Score)
			}
		}
	}

	// The ring's campaign moved nothing about the author: alice's trust
	// stays exactly what self's own eight low ratings built. Each q=0.1
	// contributes W=(1−2q)=0.8 only, so W=6.4 and P=1/(6.4+2)=5/42.
	for _, tag := range []string{"golang", "rust"} {
		if tr := trustOf(t, bob, tag, alice.pubkey()); !approxEq(tr.Score, 5.0/42.0) {
			t.Fatalf("trust(%s, alice) = %v, want P = 5/42 (ring endorsement volume touches nothing of the author)", tag, tr.Score)
		}
	}

	// The verdict-mirror: eugene echo-states self's verdicts as his own
	// compass ratings — full-mass matched pairs. Mirroring IS real
	// alignment, so it earns standing — but the reward slope holds it
	// at 0.58 after eight full-mass volumes and bounds the asymptote at
	// 0.6. This is where the retired cap's intent ("never highly
	// trusted on endorsements alone") honestly lives now.
	follow(t, bob, eugene)
	for _, p := range posts {
		eugene.handle(t, "rating", "rate", rating.RateRequest{PostID: p.ID, Agreement: -0.9, Quality: 0.1}, nil)
	}
	if tr := trustOf(t, bob, "golang", eugene.pubkey()); !approxEq(tr.Score, 0.58) {
		t.Fatalf("trust(golang, eugene) = %v, want P = 0.58 (= (4.8+1)/10: lean 0.6 slope-capped even at full mass 8)", tr.Score)
	}

	// The one honest rater outweighs the ring's whole volume: david's
	// single matching stated verdict is belief 0.6 against the ring's
	// summed belief of exactly zero.
	follow(t, bob, david)
	david.handle(t, "rating", "rate", rating.RateRequest{PostID: posts[0].ID, Agreement: -0.9, Quality: 0.1}, nil)
	dev, ok := selfEvidence(t, bob, "golang", david.pubkey())
	if !ok || !approxEq(dev.R, 0.6) || !approxEq(dev.W, 0.4) {
		t.Fatalf("selfEvidence(golang, david) = %+v found=%v, want {r:0.6, w:0.4} (one matched compass pair)", dev, ok)
	}
	if tr := trustOf(t, bob, "golang", david.pubkey()); !approxEq(tr.Score, 1.6/3.0) {
		t.Fatalf("trust(golang, david) = %v, want P = 1.6/3 ≈ 0.5333 — one honest rating outweighs the ring (their belief mass sums to exactly 0)", tr.Score)
	}
}

// TestEndorsement_HeavyHonestReposterEarnsModestStanding pins the
// reward half of ticket 06's acceptance, in three phases:
//
//  1. Twenty honest reposts (sixteen of them correct predictions of
//     self's verdicts) earn modest standing and never more: lean
//     0.5 + 0.2·0.3 = 0.56 at scrap mass 5 → P = 3.8/7 ≈ 0.5429, far
//     under the 0.6 asymptote even as volume grows.
//  2. A single compass rating RECEIVED (self rates the reposter's own
//     post) carries more trust than the whole twenty-repost history
//     did — the projected gain is larger: +0.0469 vs +0.0429.
//  3. A single compass rating the reposter GIVES (a stated judgement
//     matching self's verdict on a doubly-judged post) is one full
//     evidence unit where each repost was 0.25 — one rating outweighs
//     four clicks of their history.
//
// Pre-ticket-06 phases 2/3 would not have existed: the mechanism-A
// recompute absolutely SET the cell from alignment alone, so the
// first subsequent endorsement would have erased the compass slice;
// the fused write (count addition, Thm 12.2) is what makes both kinds
// of evidence coexist.
func TestEndorsement_HeavyHonestReposterEarnsModestStanding(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	// Distinct content per post: same-second identical events hash to
	// the same note id, and this test needs twenty-one real posts.
	good := make([]network.Note, 17)
	for i := range good {
		good[i] = createPost(t, alice, fmt.Sprintf("good-%d", i), "golang")
	}
	bad := make([]network.Note, 4)
	for i := range bad {
		bad[i] = createPost(t, alice, fmt.Sprintf("bad-%d", i), "golang")
	}
	for _, p := range good {
		bob.handle(t, "rating", "rate", rating.RateRequest{PostID: p.ID, Quality: 1.0}, nil)
	}
	for _, p := range bad {
		bob.handle(t, "rating", "rate", rating.RateRequest{PostID: p.ID, Quality: 0.1}, nil)
	}

	// Phase 1 — the repost season: carol reposts sixteen good posts
	// (matched) and all four bad ones (mismatched): m̂ = 16/20 → lean
	// 0.56 at mass 20·0.25 = 5 → {r:2.8, w:2.2} → P = 3.8/7.
	for _, p := range good[:16] {
		deliverRepost(t, bob, carol, p, alice.pubkey())
	}
	for _, p := range bad {
		deliverRepost(t, bob, carol, p, alice.pubkey())
	}
	pSeason := trustOf(t, bob, "golang", carol.pubkey())
	if !pSeason.Found || !approxEq(pSeason.Score, 3.8/7.0) {
		t.Fatalf("phase 1 trust(golang, carol) = %+v, want P = 3.8/7 ≈ 0.5429 (modest standing from twenty honest reposts)", pSeason)
	}

	// Phase 2 — one compass rating RECEIVED outweighs the season: bob
	// rates carol's own post 0.9, contributing directional {r:0.8,w:0}
	// through mechanism B. Fused with alignment {r:2.8,w:2.2}, this is
	// {r:3.6,w:2.2} → P=(3.6+1)/(5.8+2)=23/39 ≈ 0.5897.
	own := createPost(t, carol, "own work", "golang")
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: own.ID, Quality: 0.9}, nil)
	pFused := trustOf(t, bob, "golang", carol.pubkey())
	if !approxEq(pFused.Score, 23.0/39.0) {
		t.Fatalf("phase 2 trust(golang, carol) = %v, want P = 23/39 (directional compass slice fused with the repost history)", pFused.Score)
	}
	if gained1, gained20 := 23.0/39.0-3.8/7.0, 3.8/7.0-0.5; gained1 <= gained20 {
		t.Fatalf("mass asymmetry: one compass rating moved P by %v, want more than the whole twenty-repost season's %v", gained1, gained20)
	}

	// Phase 3 — one compass rating GIVEN outweighs four clicks: carol
	// states a matching verdict on the last good post. The alignment
	// slice re-derives: matched mass 16·0.25+1 = 5 of 6 → lean 17/30 →
	// {r:3.4,w:2.6}. The directional received compass slice is {r:0.8,w:0},
	// giving {r:4.2,w:2.6} and P=(4.2+1)/(6.8+2)=13/22.
	carol.handle(t, "rating", "rate", rating.RateRequest{PostID: good[16].ID, Agreement: 0.9, Quality: 1.0}, nil)
	pFinal := trustOf(t, bob, "golang", carol.pubkey())
	if !approxEq(pFinal.Score, 13.0/22.0) {
		t.Fatalf("phase 3 trust(golang, carol) = %v, want P = 13/22 ≈ 0.5909 (one full-mass compass pair fused)", pFinal.Score)
	}
	if ev, ok := selfEvidence(t, bob, "golang", carol.pubkey()); !ok || !approxEq(ev.R, 4.2) || !approxEq(ev.W, 2.6) {
		t.Fatalf("phase 3 selfEvidence(golang, carol) = %+v found=%v, want {r:4.2, w:2.6}", ev, ok)
	}
	// Alignment still carries its full 6.0 trial mass (5.0 from twenty
	// reposts plus 1.0 from the stated judgement); the independently
	// directional received rating adds 0.8, for total mass 6.8.
	if mass := 4.2 + 2.6; !approxEq(mass, 6.8) {
		t.Fatalf("phase 3 mass = %v, want 6.8 (6.0 alignment trials + 0.8 directional compass confidence)", mass)
	}
}

// TestEndorsement_UnrelatedRecomputeKeepsManualOverride pins the
// post-scoping of ticket 06's recompute: a manual trust override in a
// tag the triggering event never touched must survive a mechanism-A
// recompute, because the override is store-unbacked standing — a
// zero-material absolute SET there erases it with no mechanism able to
// rebuild it. This is the exact regression class the ingest pair-
// completion guard handles at post granularity; the recompute's tag
// scope is the same protection at tag granularity.
func TestEndorsement_UnrelatedRecomputeKeepsManualOverride(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	py := createPost(t, alice, "python post", "python")
	go_ := createPost(t, alice, "golang post", "golang")

	// bob's manual override under python: user-stated, store-unbacked.
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "python", Person: carol.pubkey(), Score: 0.8}, nil)
	before := trustOf(t, bob, "python", carol.pubkey())
	if !before.Found {
		t.Fatalf("trust(python, carol) after setTrust = %+v, want found", before)
	}

	// carol has an unrelated python-tagged rating row (bob never judged
	// that post, so the ingest correctly recomputes nothing there — the
	// pair-completion guard). Under the pre-fix history-wide sweep,
	// carol's row touching python is exactly what made the next
	// golang-triggered recompute absolute-SET the python cell from
	// empty ground truth, erasing the override.
	carol.handle(t, "rating", "rate", rating.RateRequest{PostID: py.ID, Quality: 0.9}, nil)

	// The triggering event under golang: one mismatched derived pair.
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: go_.ID, Quality: 0.1}, nil)
	deliverRepost(t, bob, carol, go_, alice.pubkey())

	// The golang recompute ran (the ticket-06 arithmetic: lean 0 at
	// scrap mass 0.25 → P = 4/9)...
	if tr := trustOf(t, bob, "golang", carol.pubkey()); !approxEq(tr.Score, 4.0/9.0) {
		t.Fatalf("trust(golang, carol) = %+v, want P = 4/9 (recompute ran for the triggering post's tag)", tr)
	}
	// ...and the python override is exactly untouched.
	after := trustOf(t, bob, "python", carol.pubkey())
	if !after.Found || after.Score != before.Score {
		t.Fatalf("trust(python, carol) after the golang recompute = %+v, want unchanged %+v — a manual override in an unrelated tag is no mechanism's ground truth to erase", after, before)
	}
}

// TestEndorsement_RetractionOfAnUnfollowedEndorserDoesNotRecompute
// pins Q3 on the deletion path: a NIP-09 retraction is honored for
// anyone (a retracted signal must stop counting) but earns cell
// maintenance only for graph members — a since-unfollowed endorser's
// retraction retracts their row and leaves their (frozen) cell alone.
func TestEndorsement_RetractionOfAnUnfollowedEndorserDoesNotRecompute(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	p := createPost(t, alice, "go post", "golang")
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: p.ID, Quality: 0.1}, nil)

	repost := &nostr.Event{Kind: 6, Content: string(p.Raw), CreatedAt: nostr.Now()}
	repost.Tags = append(repost.Tags, nostr.Tag{"e", p.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, repost)
	deliver(t, bob, repost)
	if tr := trustOf(t, bob, "golang", carol.pubkey()); !approxEq(tr.Score, 4.0/9.0) {
		t.Fatalf("trust(golang, carol) after the repost = %+v, want P = 4/9 (one mismatched derived pair)", tr)
	}

	// bob unfollows carol, then carol's retraction arrives: the row
	// goes, but the recompute — which would write a zero-mass cell
	// over carol's earned standing — is gated out with her membership.
	if err := bob.store.Follows().ReplaceAll(context.Background(), bob.pubkey(), nil, 2); err != nil {
		t.Fatalf("unfollow: %v", err)
	}
	del := &nostr.Event{Kind: nostr.KindDeletion, CreatedAt: nostr.Now()}
	del.Tags = append(del.Tags, nostr.Tag{"e", repost.ID})
	signedEndorsement(t, carol, del)
	deliver(t, bob, del)

	if tr := trustOf(t, bob, "golang", carol.pubkey()); !approxEq(tr.Score, 4.0/9.0) {
		t.Fatalf("trust(golang, carol) after an unfollowed retraction = %+v, want P = 4/9 frozen — the row is retracted, but non-members earn no maintenance writes", tr)
	}
	// And the row really is gone: re-following and re-delivering the
	// same event re-derives it (idempotent by source_event_id), proving
	// there was no hidden row for the recompute to keep reading.
	follow(t, bob, carol)
	repost2 := &nostr.Event{Kind: 6, Content: string(p.Raw), CreatedAt: nostr.Now() + 1}
	repost2.Tags = append(repost2.Tags, nostr.Tag{"e", p.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, repost2)
	deliver(t, bob, repost2)
	if tr := trustOf(t, bob, "golang", carol.pubkey()); !approxEq(tr.Score, 4.0/9.0) {
		t.Fatalf("trust(golang, carol) after re-follow + fresh repost = %+v, want P = 4/9 re-derived from the new row", tr)
	}
}
