// Package moderation_test exercises the moderation module against real
// engines over a FakeNetwork, the same shape every module suite here
// uses: one engine+store per user, cross-delivery by the network.
package moderation_test

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/labels"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/wiki"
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

	events := net.OfKind(labels.Kind)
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

	// The legacy friendFlags surface is fed by alice's follow list.
	seedFollow(t, alice, alice.pubkey(), bob.pubkey())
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

// TestModeration_WeightedTallyTiers proves the three-tier tally on
// fused evidence (ticket 05): a wholly unscored stranger outside the
// follow graph is invisible; one friend-of-friend flag is still
// invisible (pseudo-evidence 0.15, P = 1.15/2.15 ≈ 0.535 < labelPromptP);
// three friend-of-friend flags reach the prompt tier (0.45, P = 1.45/2.45
// ≈ 0.592 — the middle tier with the flag count); a trusted flagger's
// lone flag carries the fused P past the apply cut (trust-lean 0.9 at the
// override strength, P = 0.6026) — the cross-camp gate (ticket 03)
// holds that single camp's word at the prompt tier, and the viewer's
// own flag applies at full belief.
func TestModeration_WeightedTallyTiers(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)   // alice's direct follow
	carol := newUser(t, net, true, true) // followed by bob: alice's friend-of-friend
	dan := newUser(t, net, true, true)   // another friend-of-friend
	erin := newUser(t, net, true, true)  // a third friend-of-friend
	hank := newUser(t, net, true, true)  // a fourth friend-of-friend
	frank := newUser(t, net, true, true) // a stranger outside the graph
	gail := newUser(t, net, true, true)  // trusted at 0.9 — the fusion-era lone-apply anchor

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// The follow graph as alice's node knows it: alice -> bob ->
	// {carol, dan, erin}. Nobody has any WoT trust — the
	// benefit-of-the-doubt term is the only weight. Bob's list is
	// seeded into alice's store: the walk reads the viewer's own
	// ingested graph, not bob's local truth.
	seedFollow(t, alice, alice.pubkey(), bob.pubkey())
	seedFollow(t, alice, bob.pubkey(), carol.pubkey(), dan.pubkey(), erin.pubkey())
	// Gail is trusted at 0.9 (overall axis). Verdict note (ticket 05):
	// the lone-flag-apply boundary moved with fusion — the old scalar
	// carried any 0.1-P trust; the fused opinion of one discounted flag
	// reaches the apply cut 0.6 exactly at bT = 0.6, which is the 0.9
	// override. A 0.8 trust's lone flag now lands in the prompt tier
	// (P ≈ 0.589), which is the honest read of a mostly-prior trust.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: gail.pubkey(), Score: 0.9}, nil)

	// A stranger outside the graph flags: invisible.
	frank.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "stranger-value"}, nil)

	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findApplied(summary, "stranger-value") != nil || findPrompted(summary, "stranger-value") != nil {
		t.Fatalf("a stranger's flag surfaced: %+v", summary)
	}

	// One friend-of-friend flag: pseudo-evidence 0.3/2 = 0.15, P = 1.15/2.15
	// ≈ 0.535 — below the prompt floor, still invisible.
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "one-fof"}, nil)
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findPrompted(summary, "one-fof") != nil {
		t.Fatalf("a lone friend-of-friend flag reached the prompt tier: %+v", summary.Prompt)
	}

	// Three friend-of-friend flags: the pseudo-evidence masses fuse to
	// 0.45, P = 1.45/2.45 ≈ 0.592 — past labelPromptP, short of the
	// apply cut. Hank is a fourth friend-of-friend so the three carriers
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

	// A trusted flagger's lone flag carries the fused P past the apply
	// cut — no carrier shortcut: the discounted flag fuses to P = 0.6026,
	// past the 0.6 apply cut, all on its own. The cross-camp gate
	// (ticket 03) holds it at the prompt tier: one camp's word tops out
	// at prompt, however confident.
	gail.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "trusted-value"}, nil)
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	promptedGail := findPrompted(summary, "trusted-value")
	if promptedGail == nil {
		t.Fatalf("a trusted flagger's flag never reached the prompt tier: %+v", summary)
	}
	if want := 0.6025641025641025; math.Abs(promptedGail.Tally-want) > 1e-9 {
		t.Fatalf("trusted flagger's prompt tally = %v, want the lone-flag %.16f at the apply cut", promptedGail.Tally, want)
	}
	if findApplied(summary, "trusted-value") != nil {
		t.Fatalf("a single camp's word acted without cross-camp or the viewer's voice: %+v", summary.Applied)
	}

	// The viewer's own flag applies at full belief — the gate's
	// own-voice leg: alice's eyes are alice's gate.
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "own-value"}, nil)
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findApplied(summary, "own-value") == nil {
		t.Fatalf("the viewer's own flag never applied: %+v", summary)
	}
}

// TestModeration_VoteAgreeAppliesAndAccrues proves the agree vote: the
// label applies for the voter (the vote join reads her own verdict as
// a full row-side unit and the gate's own-voice leg — ticket 03 —
// opens the apply tier for it), the vote is a published kind:8825
// event, and the flagger's
// flagging-trust accrues real evidence — one unit per agree, the
// ticket-05 Dirichlet curve instead of the old 0.2 lean steps: one
// endorsement lifts bob's next flag only to the prompt tier (P = 5/9),
// three carry it to the apply cut (P = 0.6 exactly) — the marginal
// value per vote shrinks as the mass thickens, the anti-gamification
// behavior the old linear step faked.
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
		t.Fatalf("kind:8825 events on the wire = %d, want 1", len(events))
	}
	evt := events[0]
	if evt.PubKey != alice.pubkey() {
		t.Fatalf("vote published by %s, want the voter", evt.PubKey)
	}
	if p := evt.Tags.Find("p"); len(p) < 2 || p[1] != bob.pubkey() {
		t.Fatalf("p tag = %v, want the flagger", evt.Tags.Find("p"))
	}

	// The label now applies for alice: her own agree verdict is her own
	// voice on the row — the gate's own-voice leg (ticket 03).
	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findApplied(summary, "spam") == nil {
		t.Fatalf("the agreed label never applied for the voter: %+v", summary)
	}

	// One unit of accrual on the flag axis ({r: 1}, bT = 1/3): bob's
	// fresh flag discounts to r′ = 1/4, fused P = 5/9 — the prompt
	// tier, NOT outright apply (the old step's behavior).
	flags := func(content string) (summary moderation.PostLabelsResponse) {
		t.Helper()
		var p post.CreateResponse
		alice.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: []string{"golang"}}, &p)
		bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: p.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
		alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: p.Note.ID}, &summary)
		return summary
	}
	{
		s := flags("first follow-up")
		prompted := findPrompted(s, "spam")
		if prompted == nil {
			t.Fatalf("one endorsement never prompted bob's next flag: %+v", s)
		}
		if findApplied(s, "spam") != nil {
			t.Fatalf("a lone endorsement must not apply a flag by itself (the old 0.2-step verdict, retired): %+v", s.Applied)
		}
		if want := 5.0 / 9.0; math.Abs(prompted.Tally-want) > 1e-9 {
			t.Fatalf("one endorsement's prompt tally = %v, want the fused 1.25/2.25 = 5/9 (%v)", prompted.Tally, want)
		}
	}

	// Two more endorsements (one per fresh flag): the flag axis holds
	// {r: 3}, bT = 3/5, and the next flag discounts to r′ = 1/2 —
	// fused P = 0.6, the apply cut exactly.
	for _, content := range []string{"second follow-up", "third follow-up"} {
		var p post.CreateResponse
		alice.handle(t, "post", "create", post.CreateRequest{Content: content, Tags: []string{"golang"}}, &p)
		bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: p.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
		alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: p.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	}
	{
		s := flags("fourth follow-up")
		prompted := findPrompted(s, "spam")
		if prompted == nil {
			t.Fatalf("three endorsements never lifted bob's next flag into the prompt tier: %+v", s)
		}
		if math.Abs(prompted.Tally-0.6) > 1e-9 {
			t.Fatalf("three endorsements' tally = %v, want the fused 1.5/2.5 = 0.6 at the apply cut", prompted.Tally)
		}
		if findApplied(s, "spam") != nil {
			t.Fatalf("bob's accrued standing acted alone — the cross-camp gate (ticket 03) holds one camp's word at prompt: %+v", s.Applied)
		}
	}

	// A fourth endorsement moves the next flag by LESS than an earlier
	// one did — the pinned Dirichlet-curve acceptance: the 1→3-vote
	// span gained 5/9 → 0.6 (+0.0444, 0.0222 per vote), the fourth
	// gains only 0.6 → 11/18 (+0.0111). The old lean steps added a
	// constant 0.2 per vote all the way to the clamp.
	{
		var p post.CreateResponse
		alice.handle(t, "post", "create", post.CreateRequest{Content: "fifth follow-up", Tags: []string{"golang"}}, &p)
		bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: p.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
		alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: p.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
		s := flags("sixth follow-up")
		prompted := findPrompted(s, "spam")
		if prompted == nil {
			t.Fatalf("four endorsements never lifted bob's fresh flag: %+v", s)
		}
		if want := 11.0 / 18.0; math.Abs(prompted.Tally-want) > 1e-9 {
			t.Fatalf("four endorsements' tally = %v, want the fused 11/18 (%v) — the margin halved", prompted.Tally, want)
		}
	}

	// The accrual's purpose under the cross-camp gate (ticket 03): the
	// standing alone still only prompts — the moment the viewer ALSO
	// voices on the row (her own agree verdict), the row acts. Standing
	// sets the evidence; the viewer's voice opens the gate.
	{
		var p post.CreateResponse
		alice.handle(t, "post", "create", post.CreateRequest{Content: "seventh follow-up", Tags: []string{"golang"}}, &p)
		bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: p.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
		alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: p.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
		var s moderation.PostLabelsResponse
		alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: p.Note.ID}, &s)
		if findApplied(s, "spam") == nil {
			t.Fatalf("the viewer's own agree never opened the gate on the accrued flagger's row: %+v", s)
		}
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

	// Alice agrees once (bob's flag axis accrues {r: 1}), then disagrees
	// ({r: 1, w: 1}). Ticket-05 verdict note: the history is honestly
	// contested now — P = (1+1)/(2+2) = 0.5, the base rate under real
	// mass — never the old step's clamped "lean 0 = absence", which
	// fabricated forgetfulness out of opposing testimony.
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	var afterAgree moderation.VoteResponse
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, &afterAgree)
	if math.Abs(afterAgree.FlaggerTrust-0.5) > 1e-9 {
		t.Fatalf("flagger trust after agree+disagree = %v, want 0.5 (contested evidence, not absence)", afterAgree.FlaggerTrust)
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

// TestModeration_AppliedFlagVoteCanReverseAndPersist drives the complete
// consumer lifecycle through the public operations: an agreed label has
// reached the applied tier, then the same voter disagrees and agrees again.
// The latest delivered verdict must be visible on a fresh labels read, and
// dissent must still price the flagger and accrue the voter's practice.
func TestModeration_AppliedFlagVoteCanReverseAndPersist(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "misinformation"}, nil)

	readVote := func() (bool, bool) {
		t.Helper()
		var summary moderation.PostLabelsResponse
		alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
		// (Ticket 09 / M4: agreeing no longer writes the voter's own label
		// row — the vote's own full unit IS the row-side contribution. The
		// original flagger need not gain overall trust, so its originating
		// carrier remains inspectable (and reversible) on the untrusted
		// side.)
		for _, bucket := range [][]moderation.TrustedLabel{summary.Trusted, summary.Untrusted} {
			for _, label := range bucket {
				if label.LabelerPubkey != bob.pubkey() || label.Value != "misinformation" {
					continue
				}
				if !label.VoteEligible {
					t.Fatal("the original flag cannot be voted on after application")
				}
				if label.ViewerVote == nil {
					t.Fatal("labels read omitted the viewer's persisted verdict")
				}
				return *label.ViewerVote, findApplied(summary, "misinformation") != nil
			}
		}
		t.Fatalf("bob's flag missing from labels read: %+v", summary)
		return false, false
	}

	var afterAgree moderation.VoteResponse
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "misinformation", Agree: true}, &afterAgree)
	if math.Abs(afterAgree.FlaggerTrust-2.0/3.0) > 1e-9 {
		t.Fatalf("flagger trust after agree = %v, want 2/3", afterAgree.FlaggerTrust)
	}
	agree, applied := readVote()
	if !agree || !applied {
		t.Fatalf("fresh read after agree = (agree %v, applied %v), want (true, true)", agree, applied)
	}

	var afterDisagree moderation.VoteResponse
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "misinformation", Agree: false}, &afterDisagree)
	if math.Abs(afterDisagree.FlaggerTrust-0.5) > 1e-9 {
		t.Fatalf("flagger trust after applied agree -> disagree = %v, want 0.5", afterDisagree.FlaggerTrust)
	}
	agree, applied = readVote()
	if agree || applied {
		t.Fatalf("fresh read after disagree = (agree %v, applied %v), want (false, false): the viewer's own contribution flips from a full agree unit to a disagree unit, and with the unscored flagger contributing nothing the row drops back under the apply cut", agree, applied)
	}
	// (Ticket 09 / M7: no voter-skill self-vector row to check here —
	// voting no longer accrues evidence about the voter themselves.)

	var afterSecondAgree moderation.VoteResponse
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "misinformation", Agree: true}, &afterSecondAgree)
	if math.Abs(afterSecondAgree.FlaggerTrust-0.6) > 1e-9 {
		t.Fatalf("flagger trust after disagree -> agree = %v, want 0.6", afterSecondAgree.FlaggerTrust)
	}
	agree, applied = readVote()
	if !agree || !applied {
		t.Fatalf("fresh read after second agree = (agree %v, applied %v), want (true, true)", agree, applied)
	}

	events := net.OfKind(moderation.KindVote)
	if len(events) != 3 {
		t.Fatalf("published verdict events = %d, want all three signed votes", len(events))
	}
	for i := 1; i < len(events); i++ {
		if events[i].CreatedAt <= events[i-1].CreatedAt {
			t.Fatalf("vote timestamps not strictly increasing at %d: %d then %d", i, events[i-1].CreatedAt, events[i].CreatedAt)
		}
	}
	if events[2].ID == "" || events[2].Sig == "" {
		t.Fatalf("latest verdict is not a signed event: %+v", events[2])
	}
	var latest struct {
		Agree bool `json:"agree"`
	}
	if err := json.Unmarshal([]byte(events[2].Content), &latest); err != nil {
		t.Fatalf("decode latest signed verdict: %v", err)
	}
	if !latest.Agree {
		t.Fatalf("latest delivered verdict = %+v, want agree", latest)
	}
}

// TestModeration_ForeignVoteGatedOnVoterTrust proves the distributed
// half: another node's vote event adjusts this node's flagging-trust
// for the flagger only through the lens of this node's trust in the
// voter — discounted evidence (ticket 05), not a gated scaled step.
// Under directional overrides a 0.9-trusted voter is {r:3.2}, whose
// opinion ⟨8/13,0,5/13⟩ discounts a unit agree to r = 16/31. A stranger
// lands nothing, and two trusted votes carry twice that stranger-free
// mass — the prompt-tier tally pins all three claims at once.
func TestModeration_ForeignVoteGatedOnVoterTrust(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)   // the flagger
	carol := newUser(t, net, true, true) // a voter alice trusts
	gail := newUser(t, net, true, true)  // a second voter alice trusts
	dan := newUser(t, net, true, true)   // a voter alice does not

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: gail.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	gail.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	dan.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	// Bob's axes at alice hold {r:32/31} — two 16/31 units from the
	// trusted voters, zero from dan. That standing discounts Bob's next
	// unit flag to r = 32/125. Its projection is
	// (32/125 + 1)/(32/125 + 2) = 157/282. Dan's excluded vote would
	// change both masses; this number is therefore proof of the gate,
	// not just another scalar to match.
	var second post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "another post", Tags: []string{"golang"}}, &second)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: second.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: second.Note.ID}, &summary)
	if findApplied(summary, "spam") != nil {
		t.Fatalf("two thin-endorsement units must not apply outright (the old stepped verdict, retired): %+v", summary.Applied)
	}
	prompted := findPrompted(summary, "spam")
	if prompted == nil {
		t.Fatalf("the trusted voters' endorsements never accrued: %+v", summary)
	}
	if want := 157.0 / 282.0; math.Abs(prompted.Tally-want) > 1e-9 {
		t.Fatalf("prompt tally = %v, want the fused directional two-vote 157/282 (%v) — the gate kept dan's vote out", prompted.Tally, want)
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
	// The cross-camp gate (ticket 03): one camp's word tops out at
	// prompt, so alice — the viewer, and not the post's author — adds
	// her own off-topic reading. Her own voice is her own gate; the
	// trusted flag rides the same applied row.
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "off-topic/golang"}, nil)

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
	// The cross-camp gate (ticket 03): alice is the post's author, so
	// her own voice here is her agree verdict on carol's flag — the
	// gate's own-voice leg puts the row in the applied tier for her.
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: created.Note.ID, Labeler: carol.pubkey(), Namespace: "annotation", Value: "off-topic/golang", Agree: true,
	}, nil)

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
	// The cross-camp gate (ticket 03): alice is the post's author, so
	// her agree verdict on carol's flag is the own-voice leg that puts
	// the row in the applied tier for her.
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: created.Note.ID, Labeler: carol.pubkey(), Namespace: "annotation", Value: "off-topic/golang", Agree: true,
	}, nil)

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
	// The cross-camp gate (ticket 03): alice is the post's author and
	// cannot self-label spam, so her agree verdict on bob's flag is the
	// own-voice leg that puts the row in the applied tier for her. Bob
	// reads his own label as his own voice; carol never hears of either.
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
	}, nil)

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
	// The cross-camp gate (ticket 03): alice is the post's author, so
	// her agree verdicts on bob's flags are the own-voice legs that put
	// both rows in the applied tier for her.
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: spider.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "cw-spiders", Agree: true,
	}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: coin.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
	}, nil)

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
	// The cross-camp gate (ticket 03): alice is the post's author, so
	// her agree verdict on bob's flag is the own-voice leg that puts the
	// row in the applied tier for her.
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
	}, nil)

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
// lean), the same store the flagging-trust axes live in. Since ADR 0039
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

// TestModeration_VoteAccruesNoSelfSkill pins ticket 09's M7 ruling:
// casting a vote accrues NOTHING about the voter themselves on any
// flag-family axis — the old positive-only "practice earns" self-write
// had no Jøsung grounding once the retired community and wiki precedents
// were gone, and the owner ruled it out. Voter standing now accrues only
// through scoreVoterAlignment's comparisons. The flagger's accrual is
// untouched: the same vote still prices bob at P({r: 1}) = 2/3.
func TestModeration_VoteAccruesNoSelfSkill(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	v := selfVector(t, alice)
	for _, tag := range []string{"flag", "flag:spam", "flag:tag/golang"} {
		if _, ok := v[tag][alice.pubkey()]; ok {
			t.Fatalf("voting accrued self-attested skill on %q — the act-count self-write must stay deleted (vector %+v)", tag, v[tag])
		}
	}
	if got := v["flag"][bob.pubkey()]; math.Abs(got-2.0/3.0) > 1e-9 {
		t.Fatalf("endorsed flagger trust = %v, want P({r: 1}) = 2/3 (vector %+v)", got, v)
	}

	// Voting on your own flag is rejected outright (the self-agree
	// would double-count the flagger's own full unit in the row). The
	// own flag is a self-label — spam is a community verdict and cannot
	// be self-carried, so the guard is exercised on nsfw.
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "nsfw"}, nil)
	if _, err := alice.engine.Handle(context.Background(), "moderation", "vote", mustMarshal(t, moderation.VoteRequest{PostID: created.Note.ID, Labeler: alice.pubkey(), Namespace: "annotation", Value: "nsfw", Agree: true})); err == nil {
		t.Fatal("voting on your own flag should be rejected")
	}
}

// TestModeration_ForeignVoteAccruesFlaggerNotVoter pins the per-node
// scoping of vote effects: a foreign node weights the flagger by the
// vote (trust gating, trust scaling) but never accrues anything about
// the voter themselves — and neither does the voter's own node
// (ticket 09 / M7: the act-count self-write is deleted; voter standing
// accrues only through alignment comparisons).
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

	// (Ticket 09 / M7: carol's own node records nothing about herself
	// for the vote she cast either — the self-write is gone on every
	// node, so there is no skill row to travel through her vector.)
	cv := selfVector(t, carol)
	if _, ok := cv["flag"][carol.pubkey()]; ok {
		t.Fatalf("carol's own node still accrues self-attested skill for her vote: %+v", cv["flag"])
	}
}

// TestModeration_DomainAxisIsolatesJudgment proves per-domain
// distrust's scoping, ticket 10 edition: a verdict on a single-tag post
// prices the flagger in that domain alone (a second-round endorsement
// in another domain leaves the first exactly where the dissent left
// it), while a MULTI-tag post now prices the flagger in every domain it
// carries — the all-tag domain leg.
func TestModeration_DomainAxisIsolatesJudgment(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var golangPost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "generics", Tags: []string{"golang"}}, &golangPost)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: golangPost.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: golangPost.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)

	v := selfVector(t, alice)
	// The dissent is real evidence on the domain axis now: {w: 1},
	// P = 1/3 — ticket 05's honest distrust record, where the old lean
	// model could only write absence (steps could never go negative).
	if got := v["flag:tag/golang"][bob.pubkey()]; math.Abs(got-1.0/3.0) > 1e-9 {
		t.Fatalf("golang domain axis after the dissent = %v, want P({w: 1}) = 1/3", got)
	}
	if _, ok := v["flag:tag/rust"][bob.pubkey()]; ok {
		t.Fatal("a golang-domain dissent must never touch the rust axis")
	}

	// An endorsement in a rust-primary post accrues in rust alone:
	// {r: 1}, P = 2/3.
	var rustPost post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "lifetimes", Tags: []string{"rust"}}, &rustPost)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: rustPost.Note.ID, Namespace: "annotation", Value: "hype"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: rustPost.Note.ID, Labeler: bob.pubkey(), Namespace: "annotation", Value: "hype", Agree: true}, nil)

	v = selfVector(t, alice)
	if got := v["flag:tag/rust"][bob.pubkey()]; math.Abs(got-2.0/3.0) > 1e-9 {
		t.Fatalf("rust domain axis = %v, want P({r: 1}) = 2/3 (vector %+v)", got, v["flag:tag/rust"])
	}
	if got := v["flag:tag/golang"][bob.pubkey()]; math.Abs(got-1.0/3.0) > 1e-9 {
		t.Fatalf("the rust endorsement leaked into the golang domain (still P = 1/3): %v", got)
	}

	// Ticket 10: a MULTI-tag post prices the flagger in every domain it
	// carries — the dissent lands on both axes at full unit, golang
	// stacking onto its earlier {w: 1}.
	var multi post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "both worlds", Tags: []string{"golang", "rust"}}, &multi)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: multi.Note.ID, Namespace: "ugc", Value: "misinformation"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: multi.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "misinformation", Agree: false}, nil)

	v = selfVector(t, alice)
	if got := v["flag:tag/golang"][bob.pubkey()]; math.Abs(got-1.0/4.0) > 1e-9 {
		t.Fatalf("multi-tag dissent on golang = %v, want P({w: 2}) = 1/4", got)
	}
	if got := v["flag:tag/rust"][bob.pubkey()]; math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("multi-tag dissent on rust = %v, want P({r: 1, w: 1}) = 1/2", got)
	}
}

// TestModeration_DomainStandingRepricesTheSameFlagger is the ADR 0030
// headline in one read: the same flagger, the same value, the same
// viewer — and opposite tallies, because the viewer's domain-specific
// history with that flagger differs. Alice earned bob's flagging trust
// overall (one agree on a third post, so neither tally below carries
// her own label), then made her domain views explicit: sharp about
// rust (0.9), discredited about golang (0.1). The confidence-weighted
// mix (ticket 10) prices bob's identical spam flags — the rust post
// prompts while the golang post stays below the prompt floor — skill
// and not reputation, made arithmetical.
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

	// The own vote gives the general/value position {r:1} (c = 1/3
	// each). Ticket 10's confidence-weighted mixture lets rust's thick
	// {r:3.2} (c = 8/13) dominate its share instead of a fixed 0.5
	// blend: composed ⟨b, 0, u⟩ with b = (2/9 + 64/169)·39/50 and
	// u = (4/9 + 40/169)·39/50, discounting the flag to r and the row
	// to (r+1)/(r+2) — still a prompt, still below the apply cut.
	// Golang's {w:3.2} mixes the disbelief in (d = (8/13)²·39/50) and
	// the row stays under the prompt floor entirely. Corroboration, not
	// belief in the flagger by itself, is what pushes a label to apply.
	var gSummary, rSummary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: golangPost.Note.ID}, &gSummary)
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: rustPost.Note.ID}, &rSummary)
	if findApplied(gSummary, "spam") != nil || findPrompted(gSummary, "spam") != nil {
		t.Fatalf("a domain-discredited flagger's flag surfaced: %+v / %+v", gSummary.Applied, gSummary.Prompt)
	}
	prompted := findPrompted(rSummary, "spam")
	if prompted == nil {
		t.Fatalf("the rust-sharp flagger's same flag never prompted: %+v", rSummary)
	}
	cb := (2.0/9.0 + 64.0/169.0) * 39.0 / 50.0
	cu := (4.0/9.0 + 40.0/169.0) * 39.0 / 50.0
	cr := 2 * (cb / 3) / (cu + cb*2.0/3.0)
	if want := (cr + 1) / (cr + 2); math.Abs(prompted.Tally-want) > 1e-9 {
		t.Fatalf("rust tally = %v, want the confidence-discounted %v", prompted.Tally, want)
	}
}

// TestModeration_VoteBroadcastsFlagTrust pins the live-seam routing:
// flag-trust accrual is written through rating (ApplyTaggedEvidence), so a
// vote's movement enters the live engine, the store, and the debounced
// whole-vector trust share exactly like a rating's does. alice never
// rates in this fixture — if bob still learns her judgment of carol,
// the only possible route is the vote itself firing the broadcast. The
// reads are kept confound-free on purpose: bob prices alice's flagging
// judgment under "flag" (which both admits alice's share past
// MergePeerCells and weights it in the average), but alice under no "" —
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
	// The fused projection, not a shrug: alice's three agrees accrue
	// real counts — her self-report under "flag" is {r: 3}
	// (⟨0.6, 0, 0.4⟩) — and bob's 0.9 trust in her (⟨0.6, 1/15, 1/3⟩)
	// discounts that to b′ = 0.36, u′ = 0.64 ⇒ r′ = 9/8 → P = 17/25
	// = 0.68. Ticket-05 note: with the lean steps the three accruals
	// read ⟨0.4, 4/15, 1/3⟩ → P = 0.54; the real-mass accrual corroborates
	// the way three testimonies should. Bound loosely for broadcast timing.
	if trust.Score < 0.66 || trust.Score > 0.70 {
		t.Fatalf("propagated flagging trust = %v, want the discounted fusion of alice's accrual ≈ 0.68", trust.Score)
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
	if got := v["flag"][carol.pubkey()]; math.Abs(got-2.0/3.0) > 1e-9 {
		t.Fatalf("endorsed flagger trust on the fallback path = %v, want P({r: 1}) = 2/3 (vector %+v)", got, v)
	}
	// (Ticket 09 / M7: no voter-skill self-row on the fallback path
	// either — voting accrues nothing about the voter themselves.)
	if _, ok := v["flag"][alice.pubkey()]; ok {
		t.Fatalf("voting accrued self-attested skill on the fallback path: %+v", v["flag"])
	}
}

// TestModeration_VoterAlignmentScoredAgainstSelfVote is subjective-logic
// ticket 14: a voter's judgment-skill accrual (voteSkillMass, above)
// rewards every cast vote equally regardless of whether it was any good.
// This pins the fix — alignment with THIS NODE'S OWN eventual vote on
// the same flag, never a network majority (ADR 0030 has none) — across
// all three cases the mechanism must handle:
//
//   - carol always votes the same way alice eventually does: her
//     standing rises.
//   - dave always votes the opposite way: his standing falls.
//   - eve votes on a flag alice never votes on at all: no comparison
//     point exists, so she is untouched (no vacuous penalty).
//
// The first flag below is also the retroactive case: carol and dave
// cast their votes BEFORE alice casts hers, pinning that a voter who
// voted first is not exempt once alice's own verdict lands.
func TestModeration_VoterAlignmentScoredAgainstSelfVote(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true) // the flagger, every time
	carol := newUser(t, net, true, true)
	dave := newUser(t, net, true, true)
	eve := newUser(t, net, true, true)

	// A pure stranger's vote is dropped before it ever reaches applyVote
	// (the foreign-vote subscription's own stranger gate, "bT = 0, the
	// discount zeroes it anyway") — unrelated to this test's mechanism.
	// Give alice a real opinion of all three voters so their votes land
	// and this test actually exercises scoreVoterAlignment, not the
	// upstream trust gate.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: dave.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: eve.pubkey(), Score: 0.9}, nil)

	// Flag 1: carol and dave vote FIRST, alice votes last — the
	// retroactive leg. No tags on the posts, so only the overall axes
	// are in play; the domain leg is covered by the pre-existing
	// TestModeration_DomainAxisIsolatesJudgment and isn't this test's
	// concern.
	var post1 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post one", Tags: []string{"general"}}, &post1)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: post1.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: post1.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	dave.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: post1.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: post1.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	v := selfVector(t, alice)
	// One match: {r: 0.5}, P = 1.5/2.5 = 0.6 — voterAlignmentMass's own
	// unit, same shape voteSkillMass already uses for one vote.
	if got := v["flag"][carol.pubkey()]; math.Abs(got-0.6) > 1e-9 {
		t.Fatalf("carol after one retroactive match = %v, want P({r: 0.5}) = 0.6 (vector %+v)", got, v)
	}
	// One mismatch: {w: 0.5}, P = 1/2.5 = 0.4.
	if got := v["flag"][dave.pubkey()]; math.Abs(got-0.4) > 1e-9 {
		t.Fatalf("dave after one retroactive mismatch = %v, want P({w: 0.5}) = 0.4 (vector %+v)", got, v)
	}

	// Flag 2: alice votes FIRST this time, carol and dave vote after —
	// the ordinary, non-retroactive leg.
	var post2 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post two", Tags: []string{"general"}}, &post2)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: post2.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: post2.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: post2.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)
	dave.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: post2.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	v = selfVector(t, alice)
	// Two matches now: {r: 1}, P = 2/3 — carol keeps agreeing with
	// wherever alice eventually lands, on two different flags.
	if got := v["flag"][carol.pubkey()]; math.Abs(got-2.0/3.0) > 1e-9 {
		t.Fatalf("carol after two matches = %v, want P({r: 1}) = 2/3 (vector %+v)", got, v)
	}
	// Two mismatches: {w: 1}, P = 1/3 — dave keeps taking the other side.
	if got := v["flag"][dave.pubkey()]; math.Abs(got-1.0/3.0) > 1e-9 {
		t.Fatalf("dave after two mismatches = %v, want P({w: 1}) = 1/3 (vector %+v)", got, v)
	}

	// Flag 3: eve votes, alice never does — no comparison point, so eve
	// must be completely absent from alice's flag-family axes, not
	// merely unmoved at some neutral value.
	var post3 post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "post three", Tags: []string{"general"}}, &post3)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: post3.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	eve.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: post3.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	v = selfVector(t, alice)
	if _, ok := v["flag"][eve.pubkey()]; ok {
		t.Fatalf("eve scored with no comparison point (alice never voted on her flag): %+v", v["flag"])
	}
	if _, ok := v["flag:spam"][eve.pubkey()]; ok {
		t.Fatalf("eve scored on flag:spam with no comparison point: %+v", v["flag:spam"])
	}

	// carol and dave's standings must be unchanged by eve's unrelated
	// vote — a third voter's vote on a flag alice never touched must
	// not perturb anyone else's score.
	if got := v["flag"][carol.pubkey()]; math.Abs(got-2.0/3.0) > 1e-9 {
		t.Fatalf("carol's score moved after an unrelated vote: %v, want 2/3 still (vector %+v)", got, v)
	}
	if got := v["flag"][dave.pubkey()]; math.Abs(got-1.0/3.0) > 1e-9 {
		t.Fatalf("dave's score moved after an unrelated vote: %v, want 1/3 still (vector %+v)", got, v)
	}
}

// TestModeration_DisagreeVotesUnapplyAppliedRow is ticket 09's H1: the
// (post, value) row is a two-sided opinion now. A disagree from a
// trusted viewer adds real W mass to the row, so a verdict can be
// argued back below the cuts instead of surviving until the flaggers'
// standing collapses. One trusted agree carries an unscored flagger's
// row through the vote's mass alone to the top of the prompt band —
// the cross-camp gate (ticket 03) holds the one-camp verdict there —
// and one trusted disagree sinks it back
// under the prompt floor. (The disagreeing voter faces a one-vote
// reference — below the implicit-alignment mass floor — so her own
// standing is untouched and her vote weighs her full trust.) The
// dispute count is pinned on a second post whose row stays visible
// under two light-weight dissents.
func TestModeration_DisagreeVotesUnapplyAppliedRow(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true) // the flagger, unscored: zero evidence
	carol := newUser(t, net, true, true)
	erin := newUser(t, net, true, true)
	frank := newUser(t, net, true, true)
	gina := newUser(t, net, true, true)
	for _, voter := range []*user{carol, erin} {
		alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: voter.pubkey(), Score: 0.9}, nil)
	}
	for _, voter := range []*user{frank, gina} {
		alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: voter.pubkey(), Score: 0.6}, nil)
	}

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	promptedAgree := findPrompted(summary, "spam")
	if promptedAgree == nil {
		t.Fatalf("the trusted agree never carried the unscored flagger's row into the prompt band: %+v", summary)
	}
	if want := 0.6244721049122027; math.Abs(promptedAgree.Tally-want) > 1e-9 {
		t.Fatalf("prompt tally = %v, want the flagger's re-priced flag plus the agree's full-discount unit", promptedAgree.Tally)
	}
	if findApplied(summary, "spam") != nil {
		t.Fatalf("the one-camp verdict acted — the cross-camp gate (ticket 03) must hold it at prompt: %+v", summary.Applied)
	}
	if promptedAgree.DisagreeCount != 0 {
		t.Fatalf("dispute count before any disagree = %d, want 0", promptedAgree.DisagreeCount)
	}

	erin.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)
	summary = moderation.PostLabelsResponse{}
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	if findApplied(summary, "spam") != nil || findPrompted(summary, "spam") != nil {
		t.Fatalf("the trusted disagreement left the row surfaced: applied %+v / prompt %+v", summary.Applied, summary.Prompt)
	}

	// The dispute count, visible: a strongly-trusted flag plus a
	// strongly-trusted agree keeps the row at the top of the prompt
	// band (the gate's ceiling for one camp's word); two medium-trust
	// dissents land enough W mass to drop it into the lower prompt band
	// with the disagreement on display.
	var second post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "another", Tags: []string{"golang"}}, &second)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: second.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: second.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	frank.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: second.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)
	gina.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: second.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)
	summary = moderation.PostLabelsResponse{}
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: second.Note.ID}, &summary)
	prompted := findPrompted(summary, "spam")
	if prompted == nil {
		t.Fatalf("the two medium-trust dissents never brought the row to the prompt band: %+v", summary)
	}
	if prompted.DisagreeCount != 2 {
		t.Fatalf("dispute count after two disagrees = %d, want 2", prompted.DisagreeCount)
	}
}

// TestModeration_VoteEqualsFlagInRowMass pins ticket 09's vote ≡ flag
// rule at the row, feedback-immune: with the same base (one trusted
// flag), the vote path and the flag path for the SAME person's testimony
// produce the same row — endorsing weighs exactly what carrying would.
// The unit-level equality (identical Discount rule, identical composed
// opinion) is pinned in moderation_internal_test.go.
func TestModeration_VoteEqualsFlagInRowMass(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)

	// Post A: bob flags, carol FLAGS — the flag path for carol's
	// testimony.
	var flagged post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "flagged", Tags: []string{"golang"}}, &flagged)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: flagged.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: flagged.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	// Post B: bob flags, carol VOTES — the vote path for the same
	// testimony.
	var voted post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "voted", Tags: []string{"golang"}}, &voted)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: voted.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: voted.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	var flagSummary, voteSummary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: flagged.Note.ID}, &flagSummary)
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: voted.Note.ID}, &voteSummary)
	// Both paths land in the prompt band — bob and carol are one camp's
	// word to alice (no dissent history between them, no own voice),
	// so the cross-camp gate (ticket 03) holds the tier at prompt on
	// both posts. The vote ≡ flag equality the test pins is a property
	// of the row's evidence, not of the tier.
	flagRow := findPrompted(flagSummary, "spam")
	if flagRow == nil {
		t.Fatalf("two trusted flags never surfaced: %+v", flagSummary)
	}
	voteRow := findPrompted(voteSummary, "spam")
	if voteRow == nil {
		t.Fatalf("flag plus agreeing vote never surfaced: %+v", voteSummary)
	}
	if findApplied(flagSummary, "spam") != nil || findApplied(voteSummary, "spam") != nil {
		t.Fatalf("a one-camp row acted — the cross-camp gate (ticket 03) must hold it at prompt: %+v / %+v", flagSummary.Applied, voteSummary.Applied)
	}
	if math.Abs(flagRow.Tally-voteRow.Tally) > 1e-9 {
		t.Fatalf("flag-path tally %v vs vote-path tally %v — carol's vote must weigh exactly what her flag weighs", flagRow.Tally, voteRow.Tally)
	}
	// The endorsement wrote no label row for carol (ticket 09 / M4):
	// the vote lives in the row's evidence, not as a persisted carrier.
	for _, bucket := range [][]moderation.TrustedLabel{voteSummary.Trusted, voteSummary.Untrusted} {
		for _, label := range bucket {
			if label.LabelerPubkey == carol.pubkey() {
				t.Fatalf("carol's agree leaked a persisted label row: %+v", label)
			}
		}
	}
}

// TestModeration_ExcludedVotersVerdictWeighsNothing extends the
// exclusion gate to votes (ticket 09): an excluded person's disagree
// contributes zero row evidence, shows in no dispute count, and accrues
// nothing on the flagger — the switch stops their moderation voice,
// votes included.
func TestModeration_ExcludedVotersVerdictWeighsNothing(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)   // the flagger, trusted
	carol := newUser(t, net, true, true) // the voter, excluded
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	alice.handle(t, "moderation", "setFlaggerExclusion", moderation.SetFlaggerExclusionRequest{Labeler: carol.pubkey(), Tag: "", Excluded: true}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: false}, nil)

	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	// The row lands in the prompt band: bob is one camp's word and the
	// cross-camp gate (ticket 03) holds the tier there. The exclusion
	// assertions are about the excluded voter's voice weighing nothing,
	// which the prompt-band tally still pins exactly.
	prompted := findPrompted(summary, "spam")
	if prompted == nil {
		t.Fatalf("the row without any excluded influence never surfaced: %+v", summary)
	}
	if want := 0.6025641025641025; math.Abs(prompted.Tally-want) > 1e-9 {
		t.Fatalf("prompt tally with the excluded voter's disagree = %v, want the flagger's lone %.4f", prompted.Tally, want)
	}
	if findApplied(summary, "spam") != nil {
		t.Fatalf("the one-camp verdict acted — the cross-camp gate (ticket 03) must hold it at prompt: %+v", summary.Applied)
	}
	if prompted.DisagreeCount != 0 {
		t.Fatalf("the excluded voter's dissent shows in the dispute count: %d", prompted.DisagreeCount)
	}
	v := selfVector(t, alice)
	if _, ok := v["flag"][bob.pubkey()]; ok {
		t.Fatalf("the excluded voter's verdict still moved the flagger's axes: %+v", v["flag"])
	}
}

// TestModeration_VoterCountedOnceAcrossFlaggers pins the dedupe,
// feedback-immune by pairing: one voter's verdict on one (post, value)
// is one unit, however many flaggers' flags of that value they endorsed.
// Post A gets dave's vote once; post B gets the same vote twice (two
// flaggers). Equal tallies prove the dedupe; both above the
// vote-less baseline prove the vote carried mass at all.
func TestModeration_VoterCountedOnceAcrossFlaggers(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)
	dave := newUser(t, net, true, true)
	for _, voter := range []*user{bob, carol, dave} {
		alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: voter.pubkey(), Score: 0.9}, nil)
	}

	var once, twice, base post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "once", Tags: []string{"golang"}}, &once)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "twice", Tags: []string{"golang"}}, &twice)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "base", Tags: []string{"golang"}}, &base)
	for _, p := range []post.CreateResponse{once, twice, base} {
		bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: p.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
		carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: p.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	}
	dave.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: once.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	dave.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: twice.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)
	dave.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: twice.Note.ID, Labeler: carol.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	read := func(postID string) float64 {
		t.Helper()
		var summary moderation.PostLabelsResponse
		alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: postID}, &summary)
		row := findApplied(summary, "spam")
		if row == nil {
			// The flaggers' axes carry accruals from the votes on the
			// sibling posts, which can drag a row below the apply cut;
			// the pairing only needs the same row on both sides.
			row = findPrompted(summary, "spam")
		}
		if row == nil {
			t.Fatalf("two trusted flags never surfaced on %s: %+v", postID, summary)
		}
		return row.Tally
	}
	baseTally, onceTally, twiceTally := read(base.Note.ID), read(once.Note.ID), read(twice.Note.ID)
	if math.Abs(onceTally-twiceTally) > 1e-9 {
		t.Fatalf("voting on two flags of one value = %v vs one flag = %v — dave's verdict must count once across both", twiceTally, onceTally)
	}
	if twiceTally <= baseTally {
		t.Fatalf("the deduped vote added no mass: twice %v <= base %v", twiceTally, baseTally)
	}
}

// TestModeration_ThinAxisEvidenceStopsDraggingTheWeight pins ticket 10's
// H2 fix: the axis legs weigh by their own confidence now, so thin
// evidence no longer drags a strong flagger's weight the way the
// retired fixed 0.7/0.5 blends did (the same thin legs under the old
// blend read weight .2667 — one vote's worth of evidence cost a
// .6154-strong flagger more than half his figure). The thin legs here
// carry identical counts (one vote accrues the value and the domain
// axis equally), so the mixture is weight-agnostic in shape; the
// vote-less row on a quiet tag reads the general leg whole.
func TestModeration_ThinAxisEvidenceStopsDraggingTheWeight(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: bob.pubkey(), Score: 0.9}, nil)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: carol.pubkey(), Score: 0.9}, nil)

	var voted, quiet post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "voted", Tags: []string{"golang"}}, &voted)
	alice.handle(t, "post", "create", post.CreateRequest{Content: "quiet", Tags: []string{"quiet"}}, &quiet)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: voted.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: quiet.Note.ID, Namespace: "annotation", Value: "hype"}, nil)
	carol.handle(t, "moderation", "vote", moderation.VoteRequest{PostID: voted.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true}, nil)

	weightFor := func(summary moderation.PostLabelsResponse, value string) float64 {
		t.Helper()
		for _, bucket := range [][]moderation.TrustedLabel{summary.Trusted, summary.Untrusted} {
			for _, label := range bucket {
				if label.Value == value {
					return label.Weight
				}
			}
		}
		t.Fatalf("no carrier row for %s in %+v / %+v", value, summary.Trusted, summary.Untrusted)
		return 0
	}

	var quietSummary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: quiet.Note.ID}, &quietSummary)
	// The vote-less row surfaces in the prompt band: bob's lone flag is
	// one camp's word, so the cross-camp gate (ticket 03) holds the
	// tier there. The weight pin is about the axis mixture, not the
	// tier.
	if findPrompted(quietSummary, "hype") == nil {
		t.Fatalf("the vote-less row never surfaced: %+v", quietSummary)
	}
	if findApplied(quietSummary, "hype") != nil {
		t.Fatalf("the one-camp verdict acted — the cross-camp gate (ticket 03) must hold it at prompt: %+v", quietSummary.Applied)
	}
	if want := 0.6153846153846154; math.Abs(weightFor(quietSummary, "hype")-want) > 1e-9 {
		t.Fatalf("clean general weight = %v, want the overall figure %.4f whole", weightFor(quietSummary, "hype"), want)
	}

	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: voted.Note.ID}, &summary)
	spamRow := findApplied(summary, "spam")
	if spamRow == nil {
		spamRow = findPrompted(summary, "spam")
	}
	if spamRow == nil {
		t.Fatalf("the thin-axis row vanished entirely: %+v", summary)
	}
	// The mixture: general c = .6154, two thin legs c = .2051 each —
	// b = (.6154² + 2·.2051²)/1.0256 = .4513. The old fixed blends read
	// .2667 here: one vote's evidence more than halved a strongly
	// trusted flagger. The row's tally also carries the agreeing vote's
	// own row-side unit (ticket 09): the discounted flag plus that unit.
	if want := 0.4512820512820513; math.Abs(weightFor(summary, "spam")-want) > 1e-9 {
		t.Fatalf("thin-axis weight = %v, want the confidence-weighted %.4f (the old fixed blend read .2667)", weightFor(summary, "spam"), want)
	}
	if want := 0.6515987517525214; math.Abs(spamRow.Tally-want) > 1e-9 {
		t.Fatalf("thin-axis tally = %v, want %.4f", spamRow.Tally, want)
	}
}

// TestModeration_DomainLegsReadAllTagsAndOffTopic pins ticket 10's M6
// half: the domain legs price the flagger in EVERY tag the post
// carries, and an off-topic/<tag> value prices the flagged tag itself —
// even on an untagged post. A flagger with no overall opinion whose
// earned standing lives in one domain axis is repriced by that domain
// instead of being silenced by the author's tag ordering.
func TestModeration_DomainLegsReadAllTagsAndOffTopic(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var multi post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "cross", Tags: []string{"golang", "rust"}}, &multi)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "flag:tag/rust", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: multi.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: multi.Note.ID}, &summary)
	// The row surfaces in the prompt band — bob's lone flag is one
	// camp's word and the cross-camp gate (ticket 03) holds the tier
	// there; the pin is about the rust standing pricing the flag.
	prompted := findPrompted(summary, "spam")
	if prompted == nil {
		t.Fatalf("the second tag's earned standing never priced the flag: %+v", summary)
	}
	if want := 0.6025641025641025; math.Abs(prompted.Tally-want) > 1e-9 {
		t.Fatalf("tally = %v, want the rust standing's lone-flag %.4f", prompted.Tally, want)
	}
	if findApplied(summary, "spam") != nil {
		t.Fatalf("the one-camp verdict acted — the cross-camp gate (ticket 03) must hold it at prompt: %+v", summary.Applied)
	}
	// The weight itself is the rust axis's own figure: the general leg
	// is absent and golang carries no opinion of bob.
	for _, bucket := range [][]moderation.TrustedLabel{summary.Trusted, summary.Untrusted} {
		for _, label := range bucket {
			if label.Value == "spam" && math.Abs(label.Weight-0.6153846153846154) > 1e-9 {
				t.Fatalf("the domain-only composition weight = %v, want the rust figure whole", label.Weight)
			}
		}
	}

	// The off-topic half: the value's OWN tag prices the flag even when
	// it is not among the post's tags — an off-topic/rust flag on a
	// golang-tagged post is judged in rust.
	var misfiled post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "misfiled", Tags: []string{"golang"}}, &misfiled)
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "flag:tag/rust", Person: bob.pubkey(), Score: 0.9}, nil)
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: misfiled.Note.ID, Namespace: "annotation", Value: "off-topic/rust"}, nil)
	summary = moderation.PostLabelsResponse{}
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: misfiled.Note.ID}, &summary)
	if findPrompted(summary, "off-topic/rust") == nil {
		t.Fatalf("the off-topic value's own tag never priced the flag: %+v", summary)
	}
	if findApplied(summary, "off-topic/rust") != nil {
		t.Fatalf("the one-camp verdict acted — the cross-camp gate (ticket 03) must hold it at prompt: %+v", summary.Applied)
	}
}

// TestModeration_BoDAlonePromptsButNeverApplies pins ticket 11's
// believer gate: a ring of unscored in-graph flaggers accumulates
// benefit-of-the-doubt mass freely — seven direct follows reach
// P = 3.1/4.1, far past the apply cut — but the row stays in the prompt
// tier: no scored believer, no apply. Rating one ring member makes them
// the scored believer, and the half-cap then clamps the ring's BoD to
// that believer's mass instead of letting the ring ride.
func TestModeration_BoDAlonePromptsButNeverApplies(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	ring := make([]*user, 0, 7)
	followed := make([]string, 0, 7)
	for i := 0; i < 7; i++ {
		member := newUser(t, net, true, true)
		ring = append(ring, member)
		followed = append(followed, member.pubkey())
	}
	seedFollow(t, alice, alice.pubkey(), followed...)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	for _, member := range ring {
		member.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	}

	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	prompted := findPrompted(summary, "spam")
	if prompted == nil {
		t.Fatalf("the pure-BoD ring never even prompted: %+v", summary)
	}
	if findApplied(summary, "spam") != nil {
		t.Fatalf("a pure benefit-of-the-doubt row applied — the believer gate failed: %+v", summary.Applied)
	}
	if want := 3.1 / 4.1; math.Abs(prompted.Tally-want) > 1e-9 {
		t.Fatalf("pure-BoD tally = %v, want the uncapped 7×0.3 mass at %.4f", prompted.Tally, want)
	}

	// One ring member becomes a scored believer: the half-cap clamps
	// the other six's BoD to the believer's mass, so the row reads
	// {r: 2×0.5161} at .67 — not the uncapped {r: 2.6161}
	// (P = .8184) the raw ring would have ridden. The believer gate
	// (ticket 11) admits the row to the apply cut's evidence; the
	// cross-camp gate (ticket 03) holds the tier at prompt — one rated
	// member is still one camp's word, and the cap arithmetic the test
	// pins lives in the row's evidence, not its tier.
	alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: ring[0].pubkey(), Score: 0.9}, nil)
	summary = moderation.PostLabelsResponse{}
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: created.Note.ID}, &summary)
	cappedPrompt := findPrompted(summary, "spam")
	if cappedPrompt == nil {
		t.Fatalf("the scored believer's row lost its prompt surface: %+v", summary)
	}
	if findApplied(summary, "spam") != nil {
		t.Fatalf("a single believer's camp acted — the cross-camp gate (ticket 03) must hold it at prompt: %+v", summary.Applied)
	}
	// {r: 2×0.5161}: the believer's unit plus the ring's BoD clamped to
	// the same mass — P = (r+1)/(r+2) = 2.0322/3.0322.
	if want := 2.032258064516129 / 3.032258064516129; math.Abs(cappedPrompt.Tally-want) > 1e-9 {
		t.Fatalf("capped tally = %v, want believer mass + equally clamped BoD at %.4f", cappedPrompt.Tally, want)
	}
}

// TestModeration_UnflagRetractsOwnLabel pins ticket 13's retraction
// halves: (a) the viewer's own unflag publishes a kind:5 naming the
// original event and the row leaves the tally; (b) a FOREIGN node's
// re-delivered deletion of someone else's flag retracts that flag too —
// the own-author rule runs on the deletion's e-tags; (c) a re-delivered
// ORIGINAL cannot resurrect a retracted label, while a NEW label event
// re-asserts freely; (d) retracting a flag this node never held is the
// no-op unmute's rule makes it.
func TestModeration_UnflagRetractsOwnLabel(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

	// (a) Alice self-labels (the author's own-content warning — spam
	// is a community verdict and cannot be self-carried), then unflags:
	// the row leaves the tally and a kind:5 naming the label event goes
	// on the wire.
	alice.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "nsfw"}, nil)
	var unflag moderation.UnflagResponse
	alice.handle(t, "moderation", "unflag", moderation.UnflagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "nsfw"}, &unflag)
	if !unflag.Published || !unflag.Removed {
		t.Fatalf("unflag = %+v, want published and removed", unflag)
	}
	deletions := net.OfKind(5)
	if len(deletions) != 1 {
		t.Fatalf("kind:5 events on the wire = %d, want the signed retraction", len(deletions))
	}
	labels, err := alice.store.Notes().ListLabels(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(labels) != 0 {
		t.Fatalf("the retracted label still tallies: %+v", labels)
	}

	// (b) Bob flags on his own node; alice ingests the label. Bob then
	// retracts it there; alice's subscription honors the deletion —
	// the flag leaves her tally too.
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "nsfw"}, nil)
	rows, err := alice.store.Notes().ListLabels(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].LabelerPubkey != bob.pubkey() {
		t.Fatalf("bob's ingested label = %+v, want one row", rows)
	}
	bobLabel := rows[0]
	bob.handle(t, "moderation", "unflag", moderation.UnflagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "nsfw"}, &unflag)
	if !unflag.Removed {
		t.Fatalf("bob's own unflag = %+v, want removed", unflag)
	}
	// The retraction delivered to alice through the shared network:
	// redeliver every kind:5 bob published.
	for _, event := range net.OfKind(5) {
		if event.PubKey == bob.pubkey() {
			alice.engine.DeliverEvent(&event)
		}
	}
	rows, err = alice.store.Notes().ListLabels(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("bob's retraction left the label on alice: %+v", rows)
	}
	// (c) The re-delivered ORIGINAL cannot resurrect; a new label event
	// re-asserts freely. Bob's re-assert must be strictly newer than
	// his original: same-second events share an id, and a byte-identical
	// replay of a retracted event is correctly dropped by the resurrect
	// guard.
	fixedCut := time.Now()
	time.Sleep(1100 * time.Millisecond) // guarantees a fresh event id
	// The re-assert rides the ordinary op; RecordingNet broadcasts
	// synchronously — assert the re-flag reached the wire, then deliver
	// it explicitly (the (b)-leg's redelivery idiom) so the resurrect
	// guard is what's under test, not the harness's delivery timing.
	bob.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: created.Note.ID, Namespace: "annotation", Value: "nsfw"}, nil)
	var reasserted *nostr.Event
	for i := range net.OfKind(1985) {
		e := net.OfKind(1985)[i]
		if e.PubKey == bob.pubkey() && e.Kind == 1985 && e.CreatedAt > nostr.Timestamp(fixedCut.Unix()) {
			reasserted = &net.OfKind(1985)[i]
		}
	}
	if reasserted == nil {
		t.Fatal("bob's re-asserted label never reached the wire")
	}
	alice.engine.DeliverEvent(reasserted)

	bobRows, err := bob.store.Notes().ListLabels(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(bobRows) != 1 {
		t.Fatalf("bob's own re-asserted flag never saved: %+v", bobRows)
	}
	rows, err = alice.store.Notes().ListLabels(context.Background(), created.Note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("the re-asserted flag never landed on alice: %+v", rows)
	}
	if rows[0].EventID == bobLabel.EventID {
		t.Fatal("the re-asserted flag reused the retracted event id")
	}

	// (d) Retracting a flag this node never held is the no-op rule.
	alice.handle(t, "moderation", "unflag", moderation.UnflagRequest{PostID: created.Note.ID, Namespace: "ugc", Value: "cw-food"}, &unflag)
	if unflag.Published || unflag.Removed {
		t.Fatalf("unflag of nothing = %+v, want the no-op", unflag)
	}
}

// TestModeration_CoFlagRingDiscountsButLoneFlaggerDoesNot pins ticket
// 15's independence discount: a pair that always flags together counts
// as less than the sum of its voices (five shared same-value flags put
// the pair's weight at 2/7), while a thin history (under the floor)
// counts in full and a LONE trusted flagger's evidence reaches the
// apply cut exactly as fast as before — the owner's fast-response
// ruling, pinned as a regression. The cross-camp gate (ticket 03)
// holds every one-camp row here at the prompt tier; the pins are
// about the evidence arithmetic, which the tier change does not touch.
func TestModeration_CoFlagRingDiscountsButLoneFlaggerDoesNot(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)
	dave := newUser(t, net, true, true)
	erin := newUser(t, net, true, true)
	frank := newUser(t, net, true, true)
	for _, voter := range []*user{carol, dave, erin, frank} {
		alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: voter.pubkey(), Score: 0.9}, nil)
	}

	// The ring history: five posts carol and dave both flagged with the
	// same value — an echo pair, weight 2/7.
	// Distinct content: same-second posts with identical content share
	// an event id and would collapse into one post.
	for i := 0; i < 5; i++ {
		var history post.CreateResponse
		alice.handle(t, "post", "create", post.CreateRequest{
			Content: "history " + time.Now().Format("150405.000000000") + "-" + strconv.Itoa(i),
			Tags:    []string{"golang"},
		}, &history)
		carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: history.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
		dave.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: history.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	}

	// Post A: the echoed pair plus an independent third voice.
	var ringed post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "ringed", Tags: []string{"golang"}}, &ringed)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: ringed.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	dave.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: ringed.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	erin.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: ringed.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	// Post B: three mutually independent trusted voices.
	var independent post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "independent", Tags: []string{"golang"}}, &independent)
	dave.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: independent.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	erin.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: independent.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	frank.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: independent.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	// Post C: the lone trusted flagger — the fast-response regression.
	var lone post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "lone", Tags: []string{"golang"}}, &lone)
	carol.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: lone.Note.ID, Namespace: "ugc", Value: "spam"}, nil)

	read := func(postID string) *moderation.AppliedLabel {
		t.Helper()
		var summary moderation.PostLabelsResponse
		alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: postID}, &summary)
		row := findPrompted(summary, "spam")
		if row == nil {
			t.Fatalf("trusted flags never surfaced on %s: %+v", postID, summary)
		}
		if findApplied(summary, "spam") != nil {
			t.Fatalf("the one-camp verdict on %s acted — the cross-camp gate (ticket 03) holds agreeing voices at prompt: %+v", postID, summary.Applied)
		}
		return row
	}
	ringedRow, independentRow, loneRow := read(ringed.Note.ID), read(independent.Note.ID), read(lone.Note.ID)

	// The echoed pair's second voice weighs 1/4 at read time: the pair
	// shares SIX posts (the five history posts plus this one), all with
	// the same value — the smoothed conflict rate (0+1)/(6+2) = 1/8 puts
	// the always-agreeing pair at weight 1 − |2/8 − 1| = 1/4, the
	// anti-echo intent. The row reads below the independent three.
	c := 0.5161290322580645
	echoWeight := 1 - math.Abs(2*(1.0/8.0)-1)
	if want := (2*c + c*echoWeight + 1) / (2*c + c*echoWeight + 2); math.Abs(ringedRow.Tally-want) > 1e-9 {
		t.Fatalf("ringed tally = %v, want the discounted %.6f", ringedRow.Tally, want)
	}
	if want := (3*c + 1) / (3*c + 2); math.Abs(independentRow.Tally-want) > 1e-9 {
		t.Fatalf("independent tally = %v, want the full three-voice %.6f", independentRow.Tally, want)
	}
	if ringedRow.Tally >= independentRow.Tally {
		t.Fatalf("the echoed ring read as independent: %v >= %v", ringedRow.Tally, independentRow.Tally)
	}

	// The lone trusted flagger's tally is unchanged — the fast-response
	// ruling the owner pinned. The tier reads the prompt band now: the
	// cross-camp gate (ticket 03) holds a lone camp's word at prompt,
	// but the fused evidence the ruling prices is untouched.
	if want := 0.6025641025641025; math.Abs(loneRow.Tally-want) > 1e-9 {
		t.Fatalf("lone flagger tally = %v, want the unchanged %.4f", loneRow.Tally, want)
	}
}

// TestModeration_CoFlagTriangleAttenuatesBySmallestPair pins ticket 15's
// fusion rule on a three-way ring: the third carrier of a mutual echo
// triangle attenuates by the SMALLEST independence weight against the
// carriers already counted (min = the pairwise 1/4), not the product of
// them all (1/4 × 1/4 = 1/16 — the old code's cumulative multiplication,
// which its own comment never described).
func TestModeration_CoFlagTriangleAttenuatesBySmallestPair(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	carol := newUser(t, net, true, true)
	dave := newUser(t, net, true, true)
	erin := newUser(t, net, true, true)
	for _, voter := range []*user{carol, dave, erin} {
		alice.handle(t, "rating", "setTrust", rating.SetTrustRequest{Tag: "", Person: voter.pubkey(), Score: 0.9}, nil)
	}

	// A complete three-way echo ring: every pair shares five history
	// posts (plus the target = six), all flagged with the same value —
	// every pairwise independence weight is the echo pair's 1/4.
	history := func(a, b *user, i int) {
		t.Helper()
		var h post.CreateResponse
		alice.handle(t, "post", "create", post.CreateRequest{
			Content: "history " + time.Now().Format("150405.000000000") + "-" + strconv.Itoa(i),
			Tags:    []string{"golang"},
		}, &h)
		a.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: h.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
		b.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: h.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	}
	for i := range 5 {
		history(carol, dave, i)      // ring leg 1
		history(carol, erin, 100+i)  // ring leg 2
		history(dave, erin, 200+i)   // ring leg 3
	}

	// The target post: all three ring members flag it.
	var triangle post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "triangle", Tags: []string{"golang"}}, &triangle)
	for _, u := range []*user{carol, dave, erin} {
		u.handle(t, "moderation", "flag", moderation.FlagRequest{PostID: triangle.Note.ID, Namespace: "ugc", Value: "spam"}, nil)
	}

	var summary moderation.PostLabelsResponse
	alice.handle(t, "moderation", "postLabels", moderation.PostLabelsRequest{PostID: triangle.Note.ID}, &summary)
	row := findPrompted(summary, "spam")
	if row == nil {
		t.Fatalf("trusted flags never surfaced: %+v", summary)
	}

	// Per-voice display weight (same manual trust as the ring test), the
	// pairwise echo weight (six shared same-value posts → (0+1)/(6+2) =
	// 1/8 conflict rate → 1 − |2/8 − 1| = 1/4), and the min rule: first
	// carrier c, second c·w, third min(1/4, 1/4)·c = c·w. Under the old
	// product rule the third voice would be c·w² and this exact tally
	// would fail — that is the point.
	c := 0.5161290322580645
	w := 1 - math.Abs(2*(1.0/8.0)-1)
	r := c + c*w + c*w
	if want := (r + 1) / (r + 2); math.Abs(row.Tally-want) > 1e-9 {
		t.Fatalf("triangle tally = %v, want the smallest-pair fused %.9f (product rule would give %.9f)",
			row.Tally, want, (c+c*w+c*w*w+1)/(c+c*w+c*w*w+2))
	}
}

// TestModeration_VotePublishFailureStillCountsLocally pins the
// successful-but-unpublished rule under the apply-before-publish order:
// a wire failure leaves the vote counted locally and returns
// Published:false instead of surfacing an error for a decision the
// viewer already made.
func TestModeration_VotePublishFailureStillCountsLocally(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net, true, true)
	bob := newUser(t, net, true, true)

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)
	trustFully(t, alice, bob.pubkey())
	flagPost(t, bob, created.Note.ID, "spam")

	net.PublishHook = func(nostr.Event) error { return fmt.Errorf("relay down") }
	var resp moderation.VoteResponse
	alice.handle(t, "moderation", "vote", moderation.VoteRequest{
		PostID: created.Note.ID, Labeler: bob.pubkey(), Namespace: "ugc", Value: "spam", Agree: true,
	}, &resp)
	if resp.Published {
		t.Fatalf("vote = %+v, want Published:false on wire failure", resp)
	}
	v := selfVector(t, alice)
	if got := v["flag"][bob.pubkey()]; got <= 0 {
		t.Fatalf("publish-failed vote never counted locally: %+v", v["flag"])
	}
}
