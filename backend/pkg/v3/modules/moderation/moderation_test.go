// Package moderation_test exercises the moderation module against real
// engines over a FakeNetwork, the same shape every module suite here
// uses: one engine+store per user, cross-delivery by the network.
package moderation_test

import (
	"context"
	"encoding/json"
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

	var created post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "a post", Tags: []string{"golang"}}, &created)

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
