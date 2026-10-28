package rating_test

// Ticket 08's forgetting at module scale: the module clock drives every
// stamp and every recompute horizon, so advancing it exercises the same
// timeline the app will feel — without wall-clock waits. All times are
// day-aligned to the wot package's day-granular DecayFactor (f = 2^(-d/180)).

import (
	"context"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

var decayT0 = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// fakeClock substitutes the module clock for the whole test, restoring
// real time on cleanup (withShortDebounce's exact pattern).
func fakeClock(t *testing.T) *time.Time {
	t.Helper()
	saved := rating.Now
	cur := decayT0
	rating.Now = func() time.Time { return cur }
	t.Cleanup(func() { rating.Now = saved })
	return &cur
}

// TestEndorsement_DecayGapAgesOldTestimonyByExactlyLambda is the
// ticket's module-scale acceptance pair in one run: testimony committed
// before a 180-day gap contributes exactly half the mass of identical
// testimony committed after it, and the trust a viewer reads decays
// further with no new input at all.
//
// Hand-computed (repost pairs are scrap mass 0.25; a matched pair votes
// "same side of neutral", so every pair here matches and the aggregate
// lean remaps to 0.5 + 0.2·0.5 = 0.6):
//
//   - t0:            pair1 mass 0.25, factor 2^(-180/180) = 0.5 at the
//     second recompute -> 0.125 each side's mass
//     t0 + 180d:     pair2 mass 0.25, factor 1      -> 0.25
//     pooled lean = (0.125+0.25)/(0.125+0.25) = 1 -> 0.6;
//     ev = {0.225, 0.15}; P = 1.225/2.375 = 49/95; score pin.
//   - The same two pairs with NO gap would be {0.3, 0.2}, P = 13/25
//     (the pre-ticket-08 goldens all pass unmodified, which is the
//     fresh-history equivalence: decay of a zero-age history is 1).
//   - t0 + 360d:     no new input; the stored cell decays one more
//     half-life: {0.1125, 0.075}; P = 1.1125/2.1875 = 89/175 and the
//     cell is thinning toward absence, never flipping.
func TestEndorsement_DecayGapAgesOldTestimonyByExactlyLambda(t *testing.T) {
	cur := fakeClock(t)

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)
	carol := newUser(t, net)
	follow(t, bob, carol)

	// Prediction 1 at t0: bob's own compass verdict, carol's repost
	// matching it.
	var post1 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "p1", Tags: []string{"golang"}}, &post1)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: post1.Note.ID, Quality: 1.0}, nil)

	evt := &nostr.Event{Kind: 6, Content: string(post1.Note.Raw), CreatedAt: nostr.Timestamp(cur.Unix())}
	evt.Tags = append(evt.Tags, nostr.Tag{"e", post1.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt)
	deliver(t, bob, evt)

	// 180 days pass.
	*cur = decayT0.AddDate(0, 0, 180)

	// Prediction 2: identical shape, identical tag — but fresh.
	var post2 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "p2", Tags: []string{"golang"}}, &post2)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: post2.Note.ID, Quality: 1.0}, nil)

	evt2 := &nostr.Event{Kind: 6, Content: string(post2.Note.Raw), CreatedAt: nostr.Timestamp(cur.Unix())}
	evt2.Tags = append(evt2.Tags, nostr.Tag{"e", post2.Note.ID}, nostr.Tag{"p", alice.pubkey()})
	signedEndorsement(t, carol, evt2)
	deliver(t, bob, evt2)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if !trust.Found || !approxEq(trust.Score, 1.225/2.375) {
		t.Fatalf("trust(golang, carol) after the gap = %+v, want P = 1.225/2.375 = 49/95 ≈ 0.5158 (the older pair carrying exactly half the newer pair's mass)", trust)
	}

	// The write stamped the cell at (fake) now: one more half-life with
	// no new input thins it again, and the store's stamp is the timeline.
	stamped, err := bob.store.WoT().LoadSelfVectorStamped(context.Background())
	if err != nil {
		t.Fatalf("load stamped vector: %v", err)
	}
	foundStamp := false
	for _, c := range stamped {
		if c.Tag == "golang" && c.Target == carol.pubkey() {
			foundStamp = true
			if !c.MaterializedAt.Equal(*cur) {
				t.Fatalf("cell stamp = %v, want the write's moment %v", c.MaterializedAt, *cur)
			}
		}
	}
	if !foundStamp {
		t.Fatal("no stamped (golang, carol) cell in the store")
	}

	*cur = decayT0.AddDate(0, 0, 360)
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &trust)
	if !trust.Found || !approxEq(trust.Score, 1.1125/2.1875) {
		t.Fatalf("trust(golang, carol) one half-life stale = %+v, want P = 1.1125/2.1875 = 89/175 ≈ 0.5086 (relaxed toward, never past, the base rate)", trust)
	}
}

// TestEndorsement_DecayGapMadeNewest... the compass slice faces the
// same arithmetic: equal-quality ratings committed before and after a
// 180-day gap pool with exactly the half-life ratio.
//
// Hand-computed (mechanism B only — the author endorses nothing, so
// the alignment slice is empty): q = 1.0 at t0 -> {1,0} decayed to
// {0.5, 0}; q = 0.0 at t0+180d -> {0, 1}. Pooled: {0.5, 1}; mass 1.5;
// P = (0.5+1)/3.5 = 3/7 ≈ 0.4286.
func TestEndorsement_DecayGapPoolsTheCompassSliceByLambda(t *testing.T) {
	cur := fakeClock(t)

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	bob := newUser(t, net)

	var post1 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "p1", Tags: []string{"golang"}}, &post1)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: post1.Note.ID, Quality: 1.0}, nil)

	*cur = decayT0.AddDate(0, 0, 180)

	var post2 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "p2", Tags: []string{"golang"}}, &post2)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: post2.Note.ID, Quality: 0.0}, nil)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &trust)
	if !trust.Found || !approxEq(trust.Score, 3.0/7.0) {
		t.Fatalf("trust(golang, alice) = %+v, want P = 3/7 ≈ 0.4286 (compass slice: λ-decayed good rating pooled with a fresh bad one)", trust)
	}
}
