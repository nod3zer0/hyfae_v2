// Package moderation_test exercises the moderation module against real
// engines over a FakeNetwork, the same shape every module suite here
// uses: one engine+store per user, cross-delivery by the network.
package moderation_test

import (
	"context"
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// user bundles one identity's engine and store, mirroring the other
// modules' own test setup.
type user struct {
	id     *identity.Identity
	store  *sqlstore.SQLStore
	engine *engine.Engine
}

// newModules is the module set each engine boots: moderation always,
// plus whatever a test's read paths need (rating for trust, post for
// the flagged feed surface, wiki for revision-rooted flags).
func newModules(withPost, withRating, withWiki bool) map[string]module.ModuleInfo {
	mods := map[string]module.ModuleInfo{
		"moderation": (&moderation.Moderation{}).HyfaeModule(),
	}
	if withPost {
		mods["post"] = (&post.Post{}).HyfaeModule()
	}
	if withRating {
		mods["rating"] = (&rating.Rating{}).HyfaeModule()
	}
	if withWiki {
		mods["wiki"] = (&wiki.Wiki{}).HyfaeModule()
	}
	return mods
}

// testNet is everything newUser needs from a network: the publisher the
// engine sends through and the registration hook both FakeNetwork and
// RecordingNet provide.
type testNet interface {
	Register(e *engine.Engine)
	Publish(ctx context.Context, evt nostr.Event) error
}

func newUser(t *testing.T, net testNet, withPost, withRating bool) *user {
	return newUserModules(t, net, newModules(withPost, withRating, false))
}

// newUserModules boots an engine with an explicit module set, for the
// tests whose flag targets need a module the standard newUser does not
// boot (wiki, for revision-rooted flags).
func newUserModules(t *testing.T, net testNet, mods map[string]module.ModuleInfo) *user {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	e, err := engine.New(mods,
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)

	return &user{id: id, store: store, engine: e}
}

func (u *user) pubkey() string { return u.id.Signer.Pubkey() }

func (u *user) handle(t *testing.T, mod, op string, req, resp any) {
	t.Helper()
	payload, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	out, err := u.engine.Handle(context.Background(), mod, op, payload)
	if err != nil {
		t.Fatalf("Handle(%s/%s): %v", mod, op, err)
	}
	if resp != nil {
		if err := json.Unmarshal(out, resp); err != nil {
			t.Fatalf("unmarshal response: %v", err)
		}
	}
}

// TestModeration_FlagPublishesKind1985 proves the write half: flagging
// is a signed kind:1985 NIP-32 label event on the wire, with the L
// namespace tag and an l value tag carrying the label, plus the e tag
// naming the post — not merely a local-only action.
func TestModeration_FlagPublishesKind1985(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, false)
	bob := newUser(t, net, true, false) // the post's author: alice flags someone else's post

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	var flagged moderation.FlagResponse
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: created.Note.ID, Namespace: "ugc", Value: "spam", Reason: "unsolicited crypto link",
	}, &flagged)
	if !flagged.Published {
		t.Fatalf("flag = %+v, want published", flagged)
	}

	events := net.OfKind(moderation.KindLabel)
	if len(events) != 1 {
		t.Fatalf("kind:1985 events on the wire = %d, want 1", len(events))
	}
	evt := events[0]
	if evt.PubKey != alice.pubkey() {
		t.Fatalf("label published by %s, want the flagger", evt.PubKey)
	}
	if l := evt.Tags.Find("L"); len(l) < 2 || l[1] != "ugc" {
		t.Fatalf("L tag = %v, want the ugc namespace", evt.Tags.Find("L"))
	}
	if l := evt.Tags.Find("l"); len(l) < 2 || l[1] != "spam" || l[2] != "ugc" {
		t.Fatalf("l tag = %v, want (spam, ugc)", evt.Tags.Find("l"))
	}
	if e := evt.Tags.Find("e"); len(e) < 2 || e[1] != created.Note.ID {
		t.Fatalf("e tag = %v, want the flagged post", e)
	}
	// The flag is stored locally too — the labeler's own flag list.
	labels, err := alice.store.Notes().ListLabels(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if len(labels) != 1 || labels[0].Value != "spam" {
		t.Fatalf("local labels = %+v, want the stored flag", labels)
	}
}

// TestModeration_FlagRejectsUnknownNamespace proves the namespace is
// the mechanism-level severity (ADR 0022 as amended): exactly three,
// not an open set — while any value under a known namespace is valid.
func TestModeration_FlagRejectsUnknownNamespace(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, false)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	payload, _ := json.Marshal(moderation.FlagRequest{PostID: created.Note.ID, Namespace: "nsfw", Value: "racy"})
	if _, err := alice.engine.Handle(context.Background(), "moderation", "flag", payload); err == nil {
		t.Fatal("flag with an unknown namespace should be rejected")
	}

	// A novel value under a known namespace is fine (open vocabulary).
	var ok moderation.FlagResponse
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "cw-self-harm"}, &ok)
}

// TestModeration_FlagIngestedViaSubscription proves the read half of
// the wire: another user's flag arrives via the kind:1985 subscription
// and lands in their store, latest-per-labeler.
func TestModeration_FlagIngestedViaSubscription(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, false)
	bob := newUser(t, net, true, false)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	labels, err := alice.store.Notes().ListLabels(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatalf("ListLabels: %v", err)
	}
	if len(labels) != 1 || labels[0].LabelerPubkey != bob.pubkey() || labels[0].Value != "spam" {
		t.Fatalf("alice's labels = %+v, want bob's ingested flag", labels)
	}
}

// TestModeration_TrustedFlagsCarryWeight proves the WoT weighting: a
// flag's effect on what a viewer sees depends on how much that viewer
// trusts the flagger. Alice trusts bob (0.8) but not carol; both flag
// the same post; the post's weighted label summary carries bob's flag,
// not carol's. A stranger's flag has no effect.
func TestModeration_TrustedFlagsCarryWeight(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// Alice directly trusts bob under the post's tag, not carol.
	// Overall (empty-tag) trust, the same vector the wiki DAG and
	// moderation reads consult: a flagger's trustworthiness is not
	// tag-scoped.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.8}, nil)

	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "harassment"}, nil)

	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if len(summary.Trusted) != 1 || summary.Trusted[0].LabelerPubkey != bob.pubkey() {
		t.Fatalf("trusted labels = %+v, want only bob's (trusted)", summary.Trusted)
	}
	if len(summary.Untrusted) != 1 || summary.Untrusted[0].LabelerPubkey != carol.pubkey() {
		t.Fatalf("untrusted labels = %+v, want only carol's (a stranger to alice)", summary.Untrusted)
	}
}

// TestModeration_FriendFlaggedSurface proves the prompt surface: alice
// sees when a direct friend has been flagged by people she trusts. Bob
// is alice's accepted friend; carol is trusted by alice; carol flags a
// post authored by bob.
func TestModeration_FriendFlaggedSurface(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)
	// Dan flags later; registered here so bob's post reaches him too.
	dan := newUser(t, net, true, true)

	var bobPost post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "bob's post", Tags: []string{"golang"}}, &bobPost)

	// Alice accepts bob as a friend.
	alice.store.Friendship().Upsert(context.Background(), friendshipAccepted(t, bob.pubkey()))
	// Alice trusts carol, who flags bob's post.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: bobPost.Note.ID, Namespace: "ugc", Value: "misinformation"}, nil)

	var flagged moderation.FriendFlagsResponse
	alice.handle(t, "moderation", "friendFlags", moderation.FriendFlagsRequest{}, &flagged)
	if len(flagged.Flags) != 1 {
		t.Fatalf("friend flags = %+v, want one (bob flagged by trusted carol)", flagged.Flags)
	}
	f := flagged.Flags[0]
	if f.FriendPubkey != bob.pubkey() || f.LabelerPubkey != carol.pubkey() || f.Label.Value != "misinformation" {
		t.Fatalf("friend flag = %+v, want bob flagged by carol with misinformation", f)
	}

	// A flag from someone alice does NOT trust must not surface here:
	// the surface exists to prompt a trust decision, not to amplify
	// strangers.
	dan.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: bobPost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	alice.handle(t, "moderation", "friendFlags", moderation.FriendFlagsRequest{}, &flagged)
	if len(flagged.Flags) != 1 {
		t.Fatalf("friend flags after a stranger's flag = %+v, want still one (strangers don't surface)", flagged.Flags)
	}
}

// friendshipAccepted builds the store-level friendship a test needs —
// the surface-level friend request flow is ticket 06's own suite.
func friendshipAccepted(t *testing.T, peer string) repository.Friendship {
	t.Helper()
	return repository.Friendship{
		PeerPubkey: peer,
		Direction:  repository.FriendshipIncoming,
		Status:     repository.FriendshipAccepted,
		UpdatedAt:  time.Now().Unix(),
	}
}

// seedFollow installs follower -> followed at the store level, the
// benefit-of-the-doubt term's graph edge. Seeded into u's store — the
// viewer's own view of the graph — because a node only knows another's
// follow list if it ingested their kind-3 (a one-hop edge; a two-hop
// path needs one seed on the middle node too).
func seedFollow(t *testing.T, u *user, follower string, followed ...string) {
	t.Helper()
	if err := u.store.Follows().ReplaceAll(context.Background(), follower, followed, time.Now().Unix()); err != nil {
		t.Fatalf("ReplaceAll: %v", err)
	}
}

// findApplied returns the applied-tier row for value, or nil.
func findApplied(resp moderation.PostLabelsResponse, value string) *moderation.AppliedLabel {
	for i := range resp.Applied {
		if resp.Applied[i].Value == value {
			return &resp.Applied[i]
		}
	}
	return nil
}

// findPrompted returns the prompt-tier row for value, or nil.
func findPrompted(resp moderation.PostLabelsResponse, value string) *moderation.AppliedLabel {
	for i := range resp.Prompt {
		if resp.Prompt[i].Value == value {
			return &resp.Prompt[i]
		}
	}
	return nil
}

// TestModeration_WeightedTallyTiers proves the three-tier tally: a
// wholly unscored stranger outside the follow graph is invisible; one
// friend-of-friend flag is still invisible (0.015 < promptThreshold);
// three friend-of-friend flags reach the prompt tier (the middle tier
// with the flag count); one flag at/above flagThreshold applies
// outright; and the viewer's own flag applies at weight 1.
func TestModeration_WeightedTallyTiers(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)   // alice's direct follow
	carol := newUser(t, net, true, true) // followed by bob: alice's friend-of-friend
	dan := newUser(t, net, true, true)   // another friend-of-friend
	erin := newUser(t, net, true, true)  // a third friend-of-friend
	hank := newUser(t, net, true, true)  // a fourth friend-of-friend
	frank := newUser(t, net, true, true) // a stranger outside the graph
	gail := newUser(t, net, true, true)  // trusted at 0.8

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// The follow graph as alice's node knows it: alice -> bob ->
	// {carol, dan, erin}. Nobody has any WoT trust — the
	// benefit-of-the-doubt term is the only weight. Bob's list is
	// seeded into alice's store: the walk reads the viewer's own
	// ingested graph, not bob's local truth.
	seedFollow(t, alice, alice.pubkey(), bob.pubkey())
	seedFollow(t, alice, bob.pubkey(), carol.pubkey(), dan.pubkey(), erin.pubkey())
	// Gail is trusted at 0.8 (overall axis).
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: gail.pubkey(), Score: 0.8}, nil)

	// A stranger outside the graph flags: invisible.
	frank.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "stranger-value"}, nil)

	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findApplied(summary, "stranger-value") != nil || findPrompted(summary, "stranger-value") != nil {
		t.Fatalf("a stranger's flag surfaced: %+v", summary)
	}

	// One friend-of-friend flag: 0.03/2 = 0.015, still invisible.
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "one-fof"}, nil)
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findPrompted(summary, "one-fof") != nil {
		t.Fatalf("a lone friend-of-friend flag reached the prompt tier: %+v", summary.Prompt)
	}

	// Three friend-of-friend flags: 3*0.015 = 0.045 >= 0.03, prompt
	// tier. Hank is a fourth friend-of-friend so the three carriers
	// (dan, erin, hank) never need a same-second relabel of carol's
	// one-fof row.
	seedFollow(t, alice, bob.pubkey(), carol.pubkey(), dan.pubkey(), erin.pubkey(), hank.pubkey())
	dan.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "three-fof"}, nil)
	erin.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "three-fof"}, nil)
	hank.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "three-fof"}, nil)
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	prompted := findPrompted(summary, "three-fof")
	if prompted == nil {
		t.Fatalf("three friend-of-friend flags never prompted: %+v", summary)
	}
	if prompted.FlagCount != 3 {
		t.Fatalf("prompt flag count = %d, want 3", prompted.FlagCount)
	}

	// A trusted flagger applies outright — the pre-ticket-02 rule,
	// preserved by the any-trusted-carrier disjunction.
	gail.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "trusted-value"}, nil)
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findApplied(summary, "trusted-value") == nil {
		t.Fatalf("a trusted flagger's flag never applied: %+v", summary)
	}
}

// TestModeration_VoteAgreeAppliesAndAccrues proves the agree vote: the
// label applies for the voter (their own label row, weight 1), the
// flagger's flagging-trust rises past the apply threshold on its own,
// and the vote is a published kind:8805 event, not a local-only action.
func TestModeration_VoteAgreeAppliesAndAccrues(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// Bob (a stranger to alice) flags: prompt tier via nothing — his
	// weight is 0, so the tally is invisible entirely until the vote.
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	var voted moderation.VoteResponse
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
	}, &voted)
	if !voted.Published {
		t.Fatalf("vote = %+v, want published", voted)
	}
	events := net.OfKind(moderation.KindVote)
	if len(events) != 1 {
		t.Fatalf("kind:8805 events on the wire = %d, want 1", len(events))
	}
	evt := events[0]
	if evt.PubKey != alice.pubkey() {
		t.Fatalf("vote published by %s, want the voter", evt.PubKey)
	}
	if p := evt.Tags.Find("p"); len(p) < 2 || p[1] != bob.pubkey() {
		t.Fatalf("p tag = %v, want the flagger", evt.Tags.Find("p"))
	}

	// The label now applies for alice: her own agreed label row counts
	// at weight 1.
	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findApplied(summary, "spam") == nil {
		t.Fatalf("the agreed label never applied for the voter: %+v", summary)
	}

	// The flagger's flagging-trust accrued on both axes (overall "flag"
	// 0.2 + value-specific "flag:spam" 0.2 = 0.4 weight): bob's next
	// flag on another post applies outright, with no WoT trust in him
	// at all.
	var second post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "another post", Tags: []string{"golang"}}, &second)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: second.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	var secondSummary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: second.Note.ID}, &secondSummary)
	if findApplied(secondSummary, "spam") == nil {
		t.Fatalf("an endorsed flagger's flag never applied: %+v", secondSummary)
	}
}

// TestModeration_VoteDisagreeLowersTrust proves the disagree vote (the
// distributed undo): the flagger's accrued flagging-trust falls, and
// their next flag drops out of the prompt tier.
func TestModeration_VoteDisagreeLowersTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// Alice agrees once (bob accrues 0.2), then disagrees (back to 0,
	// pruned by the engine's own threshold).
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	var afterAgree moderation.VoteResponse
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, &afterAgree)
	if afterAgree.FlaggerTrust != 0 {
		t.Fatalf("flagger trust after disagree = %v, want 0 (pruned)", afterAgree.FlaggerTrust)
	}

	var second post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "another post", Tags: []string{"golang"}}, &second)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: second.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: second.Note.ID}, &summary)
	if findPrompted(summary, "spam") != nil || findApplied(summary, "spam") != nil {
		t.Fatalf("a disagreed-away flagger still surfaced: %+v", summary)
	}
}

// TestModeration_ForeignVoteGatedOnVoterTrust proves the distributed
// half: another node's vote event adjusts this node's flagging-trust
// for the flagger only when this node trusts the voter.
func TestModeration_ForeignVoteGatedOnVoterTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)   // the flagger
	carol := newUser(t, net, true, true) // a voter alice trusts
	dan := newUser(t, net, true, true)   // a voter alice does not

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// Carol is trusted; dan is not. Both vote agree on bob's flag.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	dan.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	// Bob's flagging-trust at alice: carol's trusted vote moved the
	// axes — overall "flag", value-specific "flag:spam", and the
	// moderated post's domain axis "flag:tag/golang" — by a
	// trust-scaled step: 0.2 · foreignVoteScale(0.9) = 0.19. Scaling is
	// the weighted-vote rule applied to the votes-about-flags layer:
	// the gate decides whether a foreign voter counts at all, their
	// trust decides how far their word moves the needle. The shrinkage
	// blend (ticket 05's answer 2) reads the equal axes back unchanged.
	// Dan's vote contributed nothing: one trusted vote, not two (two
	// would move the axes to ~0.38 blended).
	var second post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "another post", Tags: []string{"golang"}}, &second)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: second.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: second.Note.ID}, &summary)
	applied := findApplied(summary, "spam")
	if applied == nil {
		t.Fatalf("the trusted voter's endorsement never accrued: %+v", summary)
	}
	// The voter's 0.9 standing is stored as evidence (FromLean at
	// OverrideMass 4) and the scale reads its projection P = (0.9·4+1)/6;
	// the accrued lean step lands at the same override mass and the tally
	// reads back its P (ADR 0038 interim semantics — ticket 05 retunes
	// the accrual onto real counts).
	trustP := (0.9*4 + 1) / 6
	lean := 0.2 * (0.5 + trustP/2) // voteTrustStep · foreignVoteScale(trustP)
	if want := (lean*4 + 1) / 6; math.Abs(applied.Tally-want) > 1e-9 {
		t.Fatalf("accrued weight = %v, want one trusted vote's scaled step projected (%v)", applied.Tally, want)
	}
}

// TestModeration_SelfLabelRules proves the poster self-label decision:
// the author's own nsfw claim applies (weight 1, the content-warning
// use), while an author's off-topic flag is rejected outright — the
// untag is their own off-topic mechanism.
func TestModeration_SelfLabelRules(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true) // the viewer who has never heard of alice

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// The author's own nsfw label: allowed, applies for a viewer who
	// has never heard of them.
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "nsfw"}, nil)
	var summary moderation.PostLabelsResponse
	bob.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	applied := findApplied(summary, "nsfw")
	if applied == nil || !applied.SelfLabel {
		t.Fatalf("the author's own nsfw claim never applied as a self-label: %+v", summary)
	}

	// The author's off-topic label: rejected.
	payload, _ := json.Marshal(moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "off-topic/golang"})
	if _, err := alice.engine.Handle(context.Background(), "moderation", "flag", payload); err == nil {
		t.Fatal("an author's off-topic self-label should be rejected")
	}

	// The author's spam label: rejected too (the code review's
	// finding) — spam is a community verdict, not an own-content
	// warning; an author "self-flagging" spam is gaming the tally's
	// self-label weight-1 rule, not warning anyone.
	payload, _ = json.Marshal(moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"})
	if _, err := alice.engine.Handle(context.Background(), "moderation", "flag", payload); err == nil {
		t.Fatal("an author's spam self-label should be rejected")
	}
}

// TestModeration_OffTopicDetachesTag proves the strongest effect: an
// applied-tier off-topic/<tag> label removes the post from that tag's
// feed at read time — the post keeps existing, keeps its stored tags,
// and stays in the All feed and its other tag feeds.
func TestModeration_OffTopicDetachesTag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUserModules(t, net, newModules(true, true, false))
	bob := newUserModules(t, net, newModules(true, true, false))
	carol := newUserModules(t, net, newModules(true, true, false))

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang", "rust"}}, &created)

	// Carol (trusted by alice) flags the post off-topic for golang.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "off-topic/golang"}, nil)

	// The golang feed drops the post; the rust feed and the All feed
	// keep it.
	var golangFeed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &golangFeed)
	if len(golangFeed.Posts) != 0 {
		t.Fatalf("golang feed after the detach = %d posts, want 0", len(golangFeed.Posts))
	}
	var rustFeed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "rust"}, &rustFeed)
	if len(rustFeed.Posts) != 1 {
		t.Fatalf("rust feed after the detach = %d posts, want 1 (only golang detached)", len(rustFeed.Posts))
	}
	var allFeed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{}, &allFeed)
	if len(allFeed.Posts) != 1 {
		t.Fatalf("all feed after the detach = %d posts, want 1 (the post still exists)", len(allFeed.Posts))
	}
	if _, err := alice.store.Notes().Get(context.Background(), created.Note.ID); err != nil {
		t.Fatalf("the detached post no longer exists: %v", err)
	}
}

// TestModeration_EffectsKillSwitch proves the settings decision: with
// the acting effects disabled, the off-topic detach stops applying (the
// label is still there — badges only, never a silent removal of the
// flag itself).
func TestModeration_EffectsKillSwitch(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUserModules(t, net, newModules(true, true, false))
	carol := newUserModules(t, net, newModules(true, true, false))

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "off-topic/golang"}, nil)

	// Effects on by default: the post left the golang feed.
	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("golang feed before the kill-switch = %d posts, want 0", len(feed.Posts))
	}

	alice.handle(t, "moderation", "setEffects", moderation.SetEffectsRequest{Enabled: false}, nil)
	var effects moderation.EffectsResponse
	alice.handle(t, "moderation", "getEffects", moderation.EffectsRequest{}, &effects)
	if effects.Enabled {
		t.Fatal("effects kill-switch did not persist off")
	}

	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("golang feed after the kill-switch = %d posts, want 1 (badges only, no acting effects)", len(feed.Posts))
	}
	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if summary.EffectsEnabled {
		t.Fatal("postLabels still reports effects enabled after the kill-switch")
	}
	if findApplied(summary, "off-topic/golang") == nil {
		t.Fatalf("the label itself vanished with the kill-switch: %+v", summary)
	}
}

// TestModeration_FlagNeverRemovesContent pins the architectural
// boundary (ADR 0022): flagging is filter-only. After a trusted user's
// flag, the post still exists, still feeds, still serves — the flag is
// an annotation the viewer's own filtering may consult, never a
// removal.
func TestModeration_FlagNeverRemovesContent(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, false)
	bob := newUser(t, net, true, false)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// Bob flags alice's post. Alice ingests the flag via subscription.
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	// The post is still there and still feeds.
	if _, err := alice.store.Notes().Get(context.Background(), created.Note.ID); err != nil {
		t.Fatalf("flagged post no longer retrievable: %v", err)
	}
	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != created.Note.ID {
		t.Fatalf("feed after a flag = %+v, want the flagged post still present (filtering is the viewer's call)", feed.Posts)
	}
}

// TestModeration_FlagAcceptsWikiRevision proves the wiki half of the
// root lookup (ui-rework ticket 09's whole-article labels): a flag whose
// target is a wiki revision event id resolves through the wiki store,
// not the notes store, and publishes the same kind:1985 label it would
// for a post. The label is whole-content — a revision id is the only
// immutable thing to point at — and postLabels on that id reads it back
// the same way.
func TestModeration_FlagAcceptsWikiRevision(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUserModules(t, net, newModules(false, false, true))

	var published wiki.PublishResponse
	alice.handle(t, "wiki", "publish", wiki.PublishRequest{
		DTag: "mycology-101", Title: "Mycology 101", Content: "fruiting bodies", Tags: []string{"fungi"},
	}, &published)

	var flagged moderation.FlagResponse
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: published.Revision.ID, Namespace: "annotation", Value: "missing-source", Reason: "no citations",
	}, &flagged)
	if !flagged.Published {
		t.Fatalf("flag = %+v, want published", flagged)
	}
	if flagged.Label.PostID != published.Revision.ID {
		t.Fatalf("label PostID = %q, want the revision id", flagged.Label.PostID)
	}

	var labels moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: published.Revision.ID}, &labels)
	if len(labels.Trusted) != 1 || labels.Trusted[0].Value != "missing-source" {
		t.Fatalf("postLabels on the revision = %+v, want the stored flag", labels.Trusted)
	}
}

// TestModeration_OffTopicSetDetachRespectsMatchMode (code-review fix
// over ticket 04): a tag SET detaches per its matching mode — any-of
// keeps a note while one member it carries still stands (detaching
// #golang must not evict the note from #rust's slice too), all-of
// drops on any member revoked (the whole-membership match is what
// put the note in the feed).
func TestModeration_OffTopicSetDetachRespectsMatchMode(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUserModules(t, net, newModules(true, true, false))
	carol := newUserModules(t, net, newModules(true, true, false))

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang", "rust"}}, &created)

	// Carol (trusted by alice) flags the post off-topic for golang.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "off-topic/golang"}, nil)

	// Any-of {golang, rust}: the note still matches on rust, so it
	// stays — the golang detach must not spill into rust's slice.
	var anyOf post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tags: []string{"golang", "rust"}}, &anyOf)
	if len(anyOf.Posts) != 1 {
		t.Fatalf("any-of set after the golang detach = %d posts, want 1 (rust still carries it)", len(anyOf.Posts))
	}

	// All-of {golang, rust}: the whole-membership match is broken by
	// the golang detach, so the set drops the note.
	var allOf post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tags: []string{"golang", "rust"}, MatchAll: true}, &allOf)
	if len(allOf.Posts) != 0 {
		t.Fatalf("all-of set after the golang detach = %d posts, want 0 (the match itself is broken)", len(allOf.Posts))
	}
}

// TestModeration_SelfLabelRulesHoldForWikiRevisions pins the revision
// leg of the self-label rule (codebase-review round 1): postAuthor
// used to return "" for wiki revisions, so the revision's own author
// fell through checkSelfLabel's "no author rule applies" and could
// off-topic or community-verdict flag their own revision — the exact
// assertion the note-side guard exists to forbid. The author rule now
// resolves through the wiki store too, same two-leg shape rootExists
// already had.
func TestModeration_SelfLabelRulesHoldForWikiRevisions(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUserModules(t, net, newModules(false, false, true))

	var published wiki.PublishResponse
	alice.handle(t, "wiki", "publish", wiki.PublishRequest{
		DTag: "self-label-test", Title: "T", Content: "C", Tags: []string{"t"},
	}, &published)

	// The author's own nsfw label on their own revision: allowed (a
	// genuine own-content warning).
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{
		PostID: published.Revision.ID, Namespace: "annotation", Value: "nsfw",
	}, nil)

	// The author's off-topic label on their own revision: rejected.
	payload, _ := json.Marshal(moderation.FlagRequest{PostID: published.Revision.ID, Namespace: "annotation", Value: "off-topic/t"})
	if _, err := alice.engine.Handle(context.Background(), "moderation", "flag", payload); err == nil {
		t.Fatal("an author's off-topic self-label on their own revision should be rejected")
	}

	// The author's spam label on their own revision: rejected.
	payload, _ = json.Marshal(moderation.FlagRequest{PostID: published.Revision.ID, Namespace: "ugc", Value: "spam"})
	if _, err := alice.engine.Handle(context.Background(), "moderation", "flag", payload); err == nil {
		t.Fatal("an author's spam self-label on their own revision should be rejected")
	}
}

func feedHas(feed post.FeedResponse, id string) bool {
	for _, pwe := range feed.Posts {
		if pwe.Note.ID == id {
			return true
		}
	}
	return false
}

func feedCard(feed post.FeedResponse, id string) *post.PostWithEngagement {
	for i, pwe := range feed.Posts {
		if pwe.Note.ID == id {
			return &feed.Posts[i]
		}
	}
	return nil
}

// TestModeration_HonoredFlagHidesFromFeed is the ADR 0030 reach-decay
// regression pin — the one the unfiltered "All" branch used to defeat:
// a spam flag from a flagger the viewer trusts drops the post from
// that viewer's All feed AND its tag feed, while every other viewer
// (one who has never heard of the flagger) keeps seeing it, and the
// post itself survives untouched: the get op still returns it. Per-
// viewer suppression, never network-wide removal — ADR 0022's
// boundary, with the honoring finally wired.
func TestModeration_HonoredFlagHidesFromFeed(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true) // the author
	bob := newUser(t, net, true, true)   // the flagger alice trusts
	carol := newUser(t, net, true, true) // a viewer who knows nobody

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "buy my coin", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	var aliceFeed, carolFeed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{}, &aliceFeed)
	carol.handle(t, "post", "feed", post.FeedRequest{}, &carolFeed)
	if feedHas(aliceFeed, created.Note.ID) {
		t.Fatalf("the honored spam flag never decayed reach on the All branch: %+v", aliceFeed.Posts)
	}
	if !feedHas(carolFeed, created.Note.ID) {
		t.Fatal("the stranger's view lost the post (that would be network-wide removal)")
	}

	// The same verdict the All branch honored, the tag branch honors:
	// one weighted pass, one answer.
	var aliceTagFeed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &aliceTagFeed)
	if feedHas(aliceTagFeed, created.Note.ID) {
		t.Fatal("the tag feed rendered what the viewer's trust applied")
	}

	// Nothing was deleted: the single-post read still answers for the
	// post. A feed absence is the viewer's reading, not a fact about
	// the network.
	var got post.GetResponse
	alice.handle(t, "post", "get", post.GetRequest{PostID: created.Note.ID}, &got)
	if got.Post.Note.ID != created.Note.ID {
		t.Fatalf("the hidden post stopped existing: %+v", got)
	}
	// And it hides from the flagger's own feed too — his own label is
	// his own honored input (the self rule), which is only sound
	// because hiding is per-viewer and reversible by retracting the
	// label: a flag you cast is a reading of your feed, not a deletion.
	var bobFeed post.FeedResponse
	bob.handle(t, "post", "feed", post.FeedRequest{}, &bobFeed)
	if feedHas(bobFeed, created.Note.ID) {
		t.Fatal("the flagger's own view honors his own applied label inconsistently")
	}
}

// TestModeration_CwFlagBlursNotHides pins the value-based split the
// hide test can't show alone: a cw-* verdict keeps the post in the
// list, flagged for warning rendering — the viewer's Blurred card —
// while the same machinery hides spam. Same flagger, same trust,
// opposite effects, decided by the value alone.
func TestModeration_CwFlagBlursNotHides(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var spider, coin post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "terrarium tour", Tags: []string{"pets"}}, &spider)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "buy my coin", Tags: []string{"crypto"}}, &coin)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: spider.Note.ID, Namespace: "ugc", Value: "cw-spiders"}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: coin.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	warned := feedCard(feed, spider.Note.ID)
	if warned == nil {
		t.Fatal("a cw warning never hides — the post vanished")
	}
	if !warned.Blurred {
		t.Fatal("the cw card is not flagged for warning rendering")
	}
	if feedHas(feed, coin.Note.ID) {
		t.Fatal("the spam verdict blurred instead of hiding")
	}
}

// TestModeration_PromptTierFlagIsProposalNotEnforcement is the
// ticket's core sentence on the feed path: below the apply line a
// flag changes nothing a viewer sees. A lone direct-follow flag from a
// wholly unscored flagger (the benefit-of-the-doubt 0.03) lands in the
// prompt tier — the agree/disagree question the wire carries — and
// the feed renders the post exactly as if the flag had never arrived.
func TestModeration_PromptTierFlagIsProposalNotEnforcement(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true) // the author
	bob := newUser(t, net, true, true)   // alice's direct follow, never scored

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "hello", Tags: []string{"golang"}}, &created)
	seedFollow(t, alice, alice.pubkey(), bob.pubkey())
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findPrompted(summary, "spam") == nil {
		t.Fatalf("setup: a lone direct-follow flag should prompt: %+v", summary)
	}
	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	card := feedCard(feed, created.Note.ID)
	if card == nil {
		t.Fatal("a prompt-tier flag enforced itself on the feed")
	}
	if card.Blurred {
		t.Fatal("a prompt-tier flag blurred the card — prompting is a question, not an effect")
	}
}

// TestModeration_EffectsKillSwitchStopsHiding pins the kill-switch's
// widened reach: with the acting effects off, even a trusted flagger's
// applied spam verdict lists the post again — the verdict stays
// reported on the wire, feed suppression stops, no restart needed.
func TestModeration_EffectsKillSwitchStopsHiding(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "buy my coin", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	var before post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{}, &before)
	if feedHas(before, created.Note.ID) {
		t.Fatal("setup: the honored flag should hide the post first")
	}
	alice.handle(t, "moderation", "setEffects", moderation.SetEffectsRequest{Enabled: false}, nil)
	var after post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{}, &after)
	if !feedHas(after, created.Note.ID) {
		t.Fatal("the kill switch did not stop feed suppression")
	}
	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if summary.EffectsEnabled || findApplied(summary, "spam") == nil {
		t.Fatalf("with effects off the verdict stays reported, unenforced: %+v", summary)
	}
}

// selfVector reads a node's raw persisted self vector (tag → target →
// lean), the same store the flagging-trust axes live in. Since ADR 0038
// the store holds evidence counts; tests read the projected probability
// (the scalar the old snapshot asserted), which is P per wot.Evidence.
func selfVector(t *testing.T, u *user) map[string]map[string]float64 {
	t.Helper()
	v, err := u.store.WoT().LoadSelfVector(context.Background())
	if err != nil {
		t.Fatalf("load self vector: %v", err)
	}
	out := make(map[string]map[string]float64, len(v))
	for tag, targets := range v {
		out[tag] = make(map[string]float64, len(targets))
		for target, ev := range targets {
			out[tag][target] = ev.P()
		}
	}
	return out
}

// TestModeration_VoterAccruesJudgmentSkill proves the loop the vote
// tally was missing: everyone who votes accrues judgment skill on
// their own axes — overall, value, and the moderated post's domain.
// The accrual is positive-only and unconditional: a dissent adds to
// the voter's practice like an endorsement does, and the penalty side
// of a verdict stays where it belongs, on the flagger.
func TestModeration_VoterAccruesJudgmentSkill(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	// One vote already accrues skill on all three axes.
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	// Steps accrue as lean at OverrideMass 4; the vector reads project
	// to P, so a lean of 0.1 shows as (0.1·4+1)/6 and 0.2 as 1.8/6
	// (ADR 0038 interim semantics — ticket 05 retunes the accrual).
	v := selfVector(t, alice)
	for _, tag := range []string{"flag", "flag:spam", "flag:tag/golang"} {
		if got := v[tag][alice.pubkey()]; math.Abs(got-(0.1*4+1)/6) > 1e-9 {
			t.Fatalf("voter skill on %s = %v, want P(lean 0.1) = (0.1·4+1)/6 after one vote (vector %+v)", tag, got, v)
		}
	}
	if got := v["flag"][bob.pubkey()]; math.Abs(got-(0.2*4+1)/6) > 1e-9 {
		t.Fatalf("endorsed flagger trust = %v, want P(lean 0.2) = 1.8/6 (vector %+v)", got, v)
	}

	// Dissenting adds to the voter too and subtracts from the flagger.
	var second post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "another", Tags: []string{"golang"}}, &second)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: second.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: second.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)

	v = selfVector(t, alice)
	for _, tag := range []string{"flag", "flag:spam", "flag:tag/golang"} {
		if got := v[tag][alice.pubkey()]; math.Abs(got-(0.2*4+1)/6) > 1e-9 {
			t.Fatalf("voter skill on %s = %v, want P(lean 0.2) = 1.8/6 — a dissent adds practice too (vector %+v)", tag, got, v)
		}
	}
	if got := v["flag"][bob.pubkey()]; got > 1e-9 {
		t.Fatalf("flagger trust after the disagree = %v, want 0 — the penalty lands on the flagger", got)
	}
}

// TestModeration_ForeignVoteAccruesFlaggerNotVoter pins the per-node
// half of voter skill: judgment skill is recorded on the voter's own
// node only. A foreign node weights the flagger by the vote (trust
// gating, trust scaling), but never accrues skill on the stranger's
// behalf — carol's skill rides carol's vector, and travels outward
// through her ordinary self-vector shares.
func TestModeration_ForeignVoteAccruesFlaggerNotVoter(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)   // the flagger
	carol := newUser(t, net, true, true) // a voter alice trusts

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	v := selfVector(t, alice)
	if got := v["flag"][bob.pubkey()]; got <= 0 {
		t.Fatalf("the foreign trusted vote never moved the flagger's trust at alice: %+v", v)
	}
	for _, tag := range []string{"flag", "flag:spam", "flag:tag/golang"} {
		if _, ok := v[tag][carol.pubkey()]; ok {
			t.Fatalf("alice accrued judgment skill on foreign voter carol's axis %q: %+v", tag, v[tag])
		}
	}

	// carol's own node recorded the accrual for the vote she cast.
	cv := selfVector(t, carol)
	if got := cv["flag"][carol.pubkey()]; math.Abs(got-(0.1*4+1)/6) > 1e-9 {
		t.Fatalf("carol's own skill row = %v, want P(lean 0.1) = (0.1·4+1)/6 (vector %+v)", got, cv["flag"])
	}
}

// TestModeration_DomainAxisIsolatesJudgment proves the per-domain
// half of per-domain distrust: a verdict lands in the moderated
// post's domain (its primary tag) and nowhere else — a second-round
// endorsement in another domain leaves the first domain exactly where
// the dissent left it.
func TestModeration_DomainAxisIsolatesJudgment(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var golangPost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "generics", Tags: []string{"golang", "rust"}}, &golangPost)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: golangPost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: golangPost.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)

	v := selfVector(t, alice)
	if got := v["flag:tag/golang"][bob.pubkey()]; got > 1e-9 {
		t.Fatalf("the disagree never moved the domain axis: %v", got)
	}
	if _, ok := v["flag:tag/rust"][bob.pubkey()]; ok {
		t.Fatal("a golang-domain (primary-tag) dissent must never touch the rust axis")
	}

	// An endorsement in a rust-primary post accrues in rust alone.
	var rustPost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "lifetimes", Tags: []string{"rust"}}, &rustPost)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: rustPost.Note.ID, Namespace: "annotation", Value: "hype"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: rustPost.Note.ID, Labeler: bob.pubkey(), Namespace: "annotation", Value: "hype", Agree: true}, nil)

	v = selfVector(t, alice)
	if got := v["flag:tag/rust"][bob.pubkey()]; math.Abs(got-(0.2*4+1)/6) > 1e-9 {
		t.Fatalf("rust domain axis = %v, want P(lean 0.2) = 1.8/6 (vector %+v)", got, v["flag:tag/rust"])
	}
	if got := v["flag:tag/golang"][bob.pubkey()]; got > 1e-9 {
		t.Fatalf("the rust endorsement leaked into the golang domain: %v", got)
	}
}

// TestModeration_DomainStandingRepricesTheSameFlagger is the ADR 0030
// headline in one read: the same flagger, the same value, the same
// viewer — and opposite tallies, because the viewer's domain-specific
// history with that flagger differs. Alice earned bob's flagging trust
// overall (one agree on a third post, so neither tally below carries
// her own label), then made her domain views explicit: sharp about
// rust (0.9), discredited about golang (0.1). The blend prices bob's
// identical spam flags 0.55 on the rust post and 0.15 on the golang
// one — skill and not reputation, made arithmetical.
func TestModeration_DomainStandingRepricesTheSameFlagger(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	// Bob earns general flagging trust on a post nobody tallies below.
	var votePost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "cgo", Tags: []string{"golang"}}, &votePost)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: votePost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: votePost.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	// Alice's explicit domain standing toward bob.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "flag:tag/rust", Person: bob.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "flag:tag/golang", Person: bob.pubkey(), Score: 0.1}, nil)

	// Bob's identical spam flags on one post per domain.
	var golangPost, rustPost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "generics", Tags: []string{"golang"}}, &golangPost)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "lifetimes", Tags: []string{"rust"}}, &rustPost)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: golangPost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: rustPost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	// Pre-domain weight is the blended flag axes (0.2); the domain leg
	// then shrinks or carries it at the softer domainBlendWeight.
	var gSummary, rSummary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: golangPost.Note.ID}, &gSummary)
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: rustPost.Note.ID}, &rSummary)
	g, r := findApplied(gSummary, "spam"), findApplied(rSummary, "spam")
	if g == nil || r == nil {
		t.Fatalf("neither flag applied: golang %+v, rust %+v", gSummary.Applied, rSummary.Applied)
	}
	// Both blends read projections: the explicit standing writes
	// FromLean(s, OverrideMass) so 0.1 reads P = 1.4/6 and 0.9 reads
	// 4.6/6, and the accrued general weight (lean 0.2) reads 1.8/6.
	if want := 0.5*(0.1*4+1)/6 + 0.5*(0.2*4+1)/6; math.Abs(g.Tally-want) > 1e-9 {
		t.Fatalf("golang tally = %v, want the discounted blend (%v)", g.Tally, want)
	}
	if want := 0.5*(0.9*4+1)/6 + 0.5*(0.2*4+1)/6; math.Abs(r.Tally-want) > 1e-9 {
		t.Fatalf("rust tally = %v, want the carried blend (%v)", r.Tally, want)
	}
}

// TestModeration_VoteBroadcastsFlagTrust pins the live-seam routing:
// flag-trust accrual is written through rating (ApplyTaggedTrust), so a
// vote's movement enters the live engine, the store, and the debounced
// whole-vector trust share exactly like a rating's does. alice never
// rates in this fixture — if bob still learns her judgment of carol,
// the only possible route is the vote itself firing the broadcast. The
// reads are kept confound-free on purpose: bob prices alice's flagging
// judgment under "flag" (which both admits alice's share past
// IngestBulk and weights it in the average), but alice under no "" —
// so the foreign-vote gate at bob stays shut and the 0.54 he reports
// cannot be his own scaling of alice's vote; and every vote alice casts
// rides a different post, so the propagated row carries three accruals'
// mass, comfortably past the 0.1 materialisation prune.
func TestModeration_VoteBroadcastsFlagTrust(t *testing.T) {
	defer func(old time.Duration) { rating.TrustShareDebounce = old }(rating.TrustShareDebounce)
	rating.TrustShareDebounce = 10 * time.Millisecond // read at engine construction: set before any boots

	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true) // the voter, never a rater
	bob := newUser(t, net, true, true)   // alice's follower and the receiver
	carol := newUser(t, net, true, true) // the flagger

	// The ADR 0028 consent edge, in both stores as rating's fixtures keep
	// it: alice's copy is her follower list — the broadcast audience.
	seedFollow(t, alice, bob.pubkey(), alice.pubkey())
	seedFollow(t, bob, bob.pubkey(), alice.pubkey())
	bob.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "flag", Person: alice.pubkey(), Score: 0.9}, nil)

	for _, content := range []string{"an obvious ad", "another ad", "one more ad"} {
		var created post.CreateResponse
		bob.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: []string{"golang"}}, &created)
		carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
		alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: carol.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	}

	time.Sleep(5 * rating.TrustShareDebounce)

	var trust rating.TrustResponse
	bob.handle(t, "rating", "trust", rating.TrustRequest{Tag: "flag", Person: carol.pubkey()}, &trust)
	if !trust.Found || trust.Score <= 0 {
		t.Fatalf("bob's flagging trust in carol after alice's votes = %+v, want alice's share propagated", trust)
	}
	// The fused projection, not a shrug: alice's three +0.2 lean accruals
	// live at OverrideMass 4 (⟨0.4, 4/15, 1/3⟩) and bob's 0.9 trust in
	// her (⟨0.6, 1/15, 1/3⟩) discounts that to ⟨0.24, 0.16, 0.6⟩ →
	// P = 0.54 (the old weighted average pinned 0.25·0.6 = 0.15 — the
	// corroboration now carries mass). Bound loosely for broadcast timing.
	if trust.Score < 0.5 || trust.Score > 0.58 {
		t.Fatalf("propagated flagging trust = %v, want the discounted fusion of alice's accrual ≈ 0.54", trust.Score)
	}
}

// TestModeration_FlagTrustAccruesWithoutRatingEngine keeps the fallback
// honest: with no rating module provisioned the seam is nil, and the
// direct store write must still accrue — locally, unshipped until some
// later broadcast, but never silently dropped.
func TestModeration_FlagTrustAccruesWithoutRatingEngine(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, false) // no rating module at all
	bob := newUser(t, net, true, false)
	carol := newUser(t, net, true, false)

	var created post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	var vote moderation.VoteResponse
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: carol.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, &vote)

	v := selfVector(t, alice)
	if got := v["flag"][carol.pubkey()]; math.Abs(got-(0.2*4+1)/6) > 1e-9 {
		t.Fatalf("endorsed flagger trust on the fallback path = %v, want P(lean 0.2) = 1.8/6 (vector %+v)", got, v)
	}
	if got := v["flag"][alice.pubkey()]; math.Abs(got-(0.1*4+1)/6) > 1e-9 {
		t.Fatalf("voter skill on the fallback path = %v, want P(lean 0.1) = (0.1·4+1)/6 (vector %+v)", got, v)
	}
}
