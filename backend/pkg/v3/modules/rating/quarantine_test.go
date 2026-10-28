// The vouching freeze (key-custody ticket 04, ADR 0041): a key its viewer has
// flagged as compromised stops adding to that viewer's trust, in both places
// where somebody else's testimony becomes trust here. Frozen and not erased —
// the second test pins that the history a flagged key earned is still there
// afterwards, which is what "the attacker does not get a cold start for free"
// means in a trust-ranked network.
package rating_test

import (
	"context"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	post "nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

// withModeration is newUser's module set plus the module that owns the
// quarantine predicate rating consults.
func withModeration() map[string]module.ModuleInfo {
	return map[string]module.ModuleInfo{
		"post":       (&post.Post{}).HyfaeModule(),
		"rating":     (&rating.Rating{}).HyfaeModule(),
		"moderation": (&moderation.Moderation{}).HyfaeModule(),
	}
}

// followAll seeds follower's follow list in ONE ReplaceAll, on the follower's
// store and on each target's (the halves followOnBothStores seeds for a
// single edge). One call matters: ReplaceAll installs a complete list, so two
// calls would leave the follower following only whoever came last, and a test
// about "the flagged one was declined" would pass for the wrong reason — the
// clean one simply stopped being followed.
func followAll(t *testing.T, follower *user, targets ...*user) {
	t.Helper()
	ctx := context.Background()
	names := make([]string, 0, len(targets))
	for _, tg := range targets {
		names = append(names, tg.pubkey())
	}
	if err := follower.store.Follows().ReplaceAll(ctx, follower.pubkey(), names, 1); err != nil {
		t.Fatalf("seed follow list: %v", err)
	}
	for _, tg := range targets {
		if err := tg.store.Follows().ReplaceAll(ctx, follower.pubkey(), []string{tg.pubkey()}, 1); err != nil {
			t.Fatalf("seed follow edge on the sender's store: %v", err)
		}
	}
}

// TestQuarantine_AFrozenEndorsementDerivesNothing runs the two cases against
// each other in one history: carol and dana both repost the same post bob
// rated, both followed by bob, one of them flagged partway through. The
// clean endorser's derived trust is the number the endorsements suite pins;
// the flagged one's must not exist at all — an endorsement issued under a
// stolen key endorses nothing.
func TestQuarantine_AFrozenEndorsementDerivesNothing(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUserModules(t, net, withModeration())
	bob := newUserModules(t, net, withModeration())
	carol := newUserModules(t, net, withModeration())
	dana := newUserModules(t, net, withModeration())
	followAll(t, bob, carol, dana)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post", Tags: []string{"golang"}}, &created)
	bob.handle(t, "rating", "rate", rating.RateRequest{PostID: created.Note.ID, Quality: 1.0}, nil)

	// The alarm has to reach bob before the endorsement does, so it goes out
	// through the network rather than being written into his store.
	dana.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{}, &moderation.DeclareCompromisedResponse{})

	repost := func(endorser *user) {
		evt := &nostr.Event{Kind: 6, Content: string(created.Note.Raw), CreatedAt: nostr.Now()}
		evt.Tags = append(evt.Tags, nostr.Tag{"e", created.Note.ID}, nostr.Tag{"p", alice.pubkey()})
		signedEndorsement(t, endorser, evt)
		deliver(t, bob, evt)
	}
	repost(carol)
	repost(dana)

	var clean rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &clean)
	if !clean.Found || !approxEq(clean.Score, 23.0/45.0) {
		t.Fatalf("clean endorser's derived trust = %+v, want the pinned 23/45 — the freeze must not reach unflagged keys", clean)
	}
	var frozen rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: dana.pubkey()}, &frozen)
	if frozen.Found {
		t.Fatalf("flagged endorser's derived trust = %+v, want nothing derived", frozen)
	}
}

// TestQuarantine_AFrozenTrustShareIsNotApplied is the same rule on the
// propagation path, which is the one that actually moves rank(): bob follows
// alice (flagged) and dave (clean), trusts both their judgment, and receives
// both broadcasts. Only dave's opinion of carol arrives.
func TestQuarantine_AFrozenTrustShareIsNotApplied(t *testing.T) {
	withShortDebounce(t)
	net := &enginetest.FakeNetwork{}
	alice := newUserModules(t, net, withModeration())
	dave := newUserModules(t, net, withModeration())
	bob := newUserModules(t, net, withModeration())
	carol := newUserModules(t, net, withModeration())
	erin := newUserModules(t, net, withModeration())
	followAll(t, bob, alice, dave)

	// Bob trusts both broadcasters equally: the freeze is the only difference
	// between the two legs.
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.8}, nil)
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: dave.pubkey(), Score: 0.8}, nil)

	var carolPost, erinPost post.CreateResponse
	carol.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &carolPost)
	erin.handle(t, "post", "create", post.CreateRequest{Content: "hi", Tags: []string{"golang"}}, &erinPost)

	alice.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{}, &moderation.DeclareCompromisedResponse{})
	alice.handle(t, "rating", "rate", rating.RateRequest{PostID: carolPost.Note.ID, Quality: 0.9}, nil)
	dave.handle(t, "rating", "rate", rating.RateRequest{PostID: erinPost.Note.ID, Quality: 0.9}, nil)

	// Both shares leave after rating.TrustShareDebounce; alice's is declined
	// at bob's door, not never sent.
	time.Sleep(5 * rating.TrustShareDebounce)

	// alice's rate also derived a row about carol on alice's own engine; that
	// is her business. What must not happen is her *share* landing in bob's
	// engine.
	var fromFrozen rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: carol.pubkey()}, &fromFrozen)
	if fromFrozen.Found && fromFrozen.Score > 0 {
		t.Fatalf("bob's trust in carol after a flagged broadcast = %+v, want no propagation", fromFrozen)
	}
	var fromClean rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: erin.pubkey()}, &fromClean)
	if !fromClean.Found || fromClean.Score <= 0 {
		t.Fatalf("bob's trust in erin after an unflagged broadcast = %+v, want a propagated score — the gate is the flag, not the share path", fromClean)
	}
}

// TestQuarantine_TheFreezeDoesNotEraseHistory is why this is a freeze and not
// a delete: a key whose owner is believed again, or who migrates, resumes
// where it stopped. Trust alice earned before her own alarm is still there
// after it, unread as vouching but present as standing.
func TestQuarantine_TheFreezeDoesNotEraseHistory(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUserModules(t, net, withModeration())
	bob := newUserModules(t, net, withModeration())

	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "golang", Person: alice.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "moderation", "declareCompromised", moderation.DeclareCompromisedRequest{}, &moderation.DeclareCompromisedResponse{})

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "golang", Person: alice.pubkey()}, &trust)
	// Above neutral is the claim: the standing alice earned is still in the
	// engine. The exact figure is the WoT's blend of the 0.9 override with
	// everything else bob's graph says about her, and this test is not about
	// that arithmetic.
	if !trust.Found || trust.Score <= 0.5 {
		t.Fatalf("bob's trust in a flagged alice = %+v, want the trust he set, still standing above neutral", trust)
	}
}
