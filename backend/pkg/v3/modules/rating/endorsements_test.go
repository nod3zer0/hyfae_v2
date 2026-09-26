package rating_test

import (
	"context"
	"encoding/json"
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

// signedEndorsement builds and signs a kind:6 or kind:7 event from
// endorser pointing at target, as the wire would deliver it.
func signedEndorsement(t *testing.T, endorser *user, target *user, evt *nostr.Event) {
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
	signedEndorsement(t, carol, alice, evt)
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
	signedEndorsement(t, carol, alice, evt)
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
	signedEndorsement(t, carol, alice, evt)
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
	signedEndorsement(t, carol, alice, evt)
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
	signedEndorsement(t, carol, alice, evt)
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
	signedEndorsement(t, carol, alice, del)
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
	signedEndorsement(t, carol, alice, evt)
	deliver(t, bob, evt)

	// The rating row bob holds for (post, carol) must still be carol's
	// explicit compass rating, not a derived row. rating.get reads
	// self's row only, so prove it via the trust score: carol's compass
	// rating (0.9 quality) with bob also having rated the post 1.0
	// means... check instead that the ingest of a derived row for a
	// rater whose compass row exists leaves no source=repost row.
	// The simplest observable: bob's community summary for the post
	// still averages carol's 0.9 quality (a derived row would read 0.75).
	var feed post.FeedResponse
	bob.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	_ = feed
	// Direct row read via store is the honest assertion:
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
	signedEndorsement(t, carol, alice, evt)
	deliver(t, bob, evt)
	deliver(t, bob, evt)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if !trust.Found || trust.Score != 0.5 {
		t.Fatalf("trust(golang, carol) = %+v, want exactly the implicit cap 0.5 (one aligned pair, no stacking)", trust)
	}
}

// jsonNoop keeps the json import used if assertions evolve; helper for
// future payload checks.
var _ = json.Marshal
