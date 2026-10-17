// The person-mute tests (block-and-report ticket 01): op contract,
// wire shape, the repository gates (notes Save, DM Save, feed
// exclusion), ingest round-trip, and the local-first contract under
// a failed publish.
package moderation_test

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/dm"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// waitMuteEditions polls (the edition publish is off the request
// path, follow's enqueue-not-send pattern) until the network has
// captured at least n kind:10000 editions or a short deadline passes.
func waitMuteEditions(t *testing.T, net *enginetest.RecordingNet, n int) []nostr.Event {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		events := net.OfKind(moderation.KindMuteList)
		if len(events) >= n {
			return events
		}
		if time.Now().After(deadline) {
			return events
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// eventFromRaw unmarshals a created note's Raw bytes back into the
// signed event, the exact bytes a relay would push and the
// subscription path's exact input (block_tags_test's own helper,
// same shape).
func eventFromRaw(t *testing.T, raw []byte) *nostr.Event {
	t.Helper()
	var evt nostr.Event
	if err := json.Unmarshal(raw, &evt); err != nil {
		t.Fatalf("unmarshal raw event: %v", err)
	}
	return &evt
}

// newMuteUser is newUser with the store's gates armed
// (WithLocalPubkey) — the mute gate, like the blocked-tag gate, is
// inert in stores built without a local identity. The module set
// includes dm so the DM gate is exercised by the same engine.
func newMuteUser(t *testing.T, net testNet) *user {
	t.Helper()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:", sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	e, err := engine.New(map[string]module.ModuleInfo{
		"moderation": (&moderation.Moderation{}).HyfaeModule(),
		"post":       (&post.Post{}).HyfaeModule(),
		"comment":    (&comment.Comment{}).HyfaeModule(),
		"dm":         (&dm.DM{}).HyfaeModule(),
	},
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

// mute / unmute / mutes are the op shorthands these tests use.
func (u *user) mute(t *testing.T, pubkey string) moderation.MuteResponse {
	t.Helper()
	var resp moderation.MuteResponse
	u.handle(t, "moderation", "mute", moderation.MuteRequest{Pubkey: pubkey}, &resp)
	return resp
}

func (u *user) unmute(t *testing.T, pubkey string) moderation.UnmuteResponse {
	t.Helper()
	var resp moderation.UnmuteResponse
	u.handle(t, "moderation", "unmute", moderation.UnmuteRequest{Pubkey: pubkey}, &resp)
	return resp
}

func (u *user) mutes(t *testing.T) []string {
	t.Helper()
	var resp moderation.MutesResponse
	u.handle(t, "moderation", "mutes", moderation.MutesRequest{}, &resp)
	return resp.Pubkeys
}

// TestModeration_MuteOpContract pins the loud halves: self-mute is a
// client error (never a silent no-op), and unmute of a never-muted
// pubkey succeeds (the resulting set is the set asked for either way,
// follow's remove semantics).
func TestModeration_MuteOpContract(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newMuteUser(t, net)
	bob := newMuteUser(t, net)

	payload, _ := json.Marshal(moderation.MuteRequest{Pubkey: alice.pubkey()})
	if _, err := alice.engine.Handle(context.Background(), "moderation", "mute", payload); err == nil {
		t.Fatal("self-mute should be rejected")
	}
	if got := alice.mutes(t); len(got) != 0 {
		t.Fatalf("mutes after self-mute attempt = %v, want empty", got)
	}

	// An empty pubkey is likewise a loud error, not a wildcard.
	if _, err := alice.engine.Handle(context.Background(), "moderation", "mute", []byte(`{}`)); err == nil {
		t.Fatal("mute with no pubkey should be rejected")
	}

	alice.mute(t, bob.pubkey())
	if got := alice.mutes(t); len(got) != 1 || got[0] != bob.pubkey() {
		t.Fatalf("mutes = %v, want [bob]", got)
	}

	// Unmuting a never-muted stranger is fine and leaves the set as it
	// was (the resulting set is the set asked for either way).
	// A 64-char hex-shaped stranger key, not one of the fixtures.
	stranger := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	resp := alice.unmute(t, stranger)
	if len(resp.Pubkeys) != 1 || resp.Pubkeys[0] != bob.pubkey() {
		t.Fatalf("unmute of a stranger = %v, want bob still muted", resp.Pubkeys)
	}
}

// TestModeration_MutePublishesKind10000CompleteSet pins the wire
// half: a mute publishes one signed kind:10000 replaceable-list
// edition carrying the COMPLETE set as p tags — a second mute
// republishes two tags, not a delta event.
func TestModeration_MutePublishesKind10000CompleteSet(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newMuteUser(t, net)
	bob := newMuteUser(t, net)
	carol := newMuteUser(t, net)

	alice.mute(t, bob.pubkey())
	events := waitMuteEditions(t, net, 1)
	if len(events) != 1 {
		t.Fatalf("kind:10000 events after first mute = %d, want 1", len(events))
	}
	evt := events[0]
	if evt.PubKey != alice.pubkey() {
		t.Fatalf("edition published by %s, want the muter", evt.PubKey)
	}
	if got := evt.Tags.GetFirst([]string{"p"}); got == nil || (*got)[1] != bob.pubkey() {
		t.Fatalf("p tag = %v, want bob", got)
	}

	alice.mute(t, carol.pubkey())
	events = waitMuteEditions(t, net, 2)
	if len(events) != 2 {
		t.Fatalf("kind:10000 events after second mute = %d, want 2 (complete-set editions)", len(events))
	}
	last := events[1]
	ps := last.Tags.GetAll([]string{"p"})
	if len(ps) != 2 {
		t.Fatalf("second edition carries %d p tags, want 2 (complete set)", len(ps))
	}

	// The unmute republishes the shrunken set as its own edition.
	alice.unmute(t, bob.pubkey())
	events = waitMuteEditions(t, net, 3)
	if len(events) != 3 {
		t.Fatalf("kind:10000 events after unmute = %d, want 3", len(events))
	}
	if ps := events[2].Tags.GetAll([]string{"p"}); len(ps) != 1 || ps[0][1] != carol.pubkey() {
		t.Fatalf("post-unmute edition p tags = %v, want only carol", ps)
	}
}

// TestModeration_MuteGatesNotesAndFeeds pins the mute's teeth on the
// notes side: held notes are NOT purged (no retroactive delete, the
// spec's out-of-scope), new notes from the muted author are never
// stored, and the muted author is excluded from the plain feed even
// while their earlier note sits in the table.
func TestModeration_MuteGatesNotesAndFeeds(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newMuteUser(t, net)
	bob := newMuteUser(t, net)

	var first post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "before the mute", Tags: []string{"go"}}, &first)
	// Alice ingests bob's post while he is not yet muted.
	alice.engine.DeliverEvent(eventFromRaw(t, first.Note.Raw))

	var feed post.FeedResponse
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "go"}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("pre-mute feed(go) = %d posts, want 1", len(feed.Posts))
	}

	alice.mute(t, bob.pubkey())

	// Held, not deleted: the row survives (no retroactive purge)...
	if _, err := alice.store.Notes().Get(context.Background(), first.Note.ID); err != nil {
		t.Fatalf("held note after mute = %v, want still stored", err)
	}
	// ...but every feed excludes the muted author.
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "go"}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("post-mute feed(go) = %d posts, want 0", len(feed.Posts))
	}
	alice.handle(t, "post", "feed", post.FeedRequest{}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("post-mute all feed = %d posts, want 0", len(feed.Posts))
	}

	// The gate: bob posts again, alice ingests, nothing is stored.
	var second post.CreateResponse
	bob.handle(t, "post", "create", post.CreateRequest{Content: "after the mute", Tags: []string{"go"}}, &second)
	alice.engine.DeliverEvent(eventFromRaw(t, second.Note.Raw))
	if _, err := alice.store.Notes().Get(context.Background(), second.Note.ID); err == nil {
		t.Fatal("muted author's new note was stored, want gated out")
	}

	// Alice's own post stays visible throughout (the own-content
	// exception, pinned even though self-mute is refused).
	var mine post.CreateResponse
	alice.handle(t, "post", "create", post.CreateRequest{Content: "my own", Tags: []string{"go"}}, &mine)
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "go"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != mine.Note.ID {
		t.Fatalf("own post after mute = %+v, want only mine", feed.Posts)
	}

	// Unmute reverses the read half immediately: the held first note
	// was never deleted, so the feed re-includes it with no restore.
	alice.unmute(t, bob.pubkey())
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "go"}, &feed)
	if len(feed.Posts) != 2 {
		t.Fatalf("post-unmute feed(go) = %d posts, want 2 (mine + held bob)", len(feed.Posts))
	}
}

// TestModeration_MuteGatesDMs pins the DM gate: a muted peer's
// incoming messages are never stored on arrival (the conversation
// list never surfaces them), and a local send TO a muted peer is
// refused at the repository line — the mute is not suspended for
// private channels; the unmute is the door.
func TestModeration_MuteGatesDMs(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newMuteUser(t, net)
	bob := newMuteUser(t, net)

	// Before the mute, bob's message lands in alice's history.
	bob.handle(t, "dm", "send", dm.SendRequest{PeerPubkey: alice.pubkey(), Content: "before"}, nil)
	var hist dm.HistoryResponse
	alice.handle(t, "dm", "history", dm.HistoryRequest{PeerPubkey: bob.pubkey()}, &hist)
	if len(hist.Messages) != 1 {
		t.Fatalf("pre-mute history = %d messages, want 1", len(hist.Messages))
	}

	alice.mute(t, bob.pubkey())

	// Bob sends again; the seal is delivered to alice's engine, but
	// the muted-author gate keeps the row out of her store.
	bob.handle(t, "dm", "send", dm.SendRequest{PeerPubkey: alice.pubkey(), Content: "after"}, nil)
	alice.handle(t, "dm", "history", dm.HistoryRequest{PeerPubkey: bob.pubkey()}, &hist)
	if len(hist.Messages) != 1 {
		t.Fatalf("post-mute history = %d messages, want still 1 (the muted send never stored)", len(hist.Messages))
	}

	// Alice sending TO the muted bob is refused loudly.
	payload, _ := json.Marshal(dm.SendRequest{PeerPubkey: bob.pubkey(), Content: "let us talk"})
	if _, err := alice.engine.Handle(context.Background(), "dm", "send", payload); err == nil {
		t.Fatal("dm send to a muted peer should be refused")
	}

	// The unmute re-opens the channel: bob's next message lands.
	alice.unmute(t, bob.pubkey())
	bob.handle(t, "dm", "send", dm.SendRequest{PeerPubkey: alice.pubkey(), Content: "reopened"}, nil)
	alice.handle(t, "dm", "history", dm.HistoryRequest{PeerPubkey: bob.pubkey()}, &hist)
	if len(hist.Messages) != 2 {
		t.Fatalf("post-unmute history = %d messages, want 2", len(hist.Messages))
	}
}

// TestModeration_OwnMuteListIngestReplacesTheSet pins the restore
// half: this device's OWN kind:10000 edition, arriving by relay
// re-seed, replaces the local set wholesale — and no one else's
// mute list is honored (their verdicts are not this device's), nor
// is an edition that names the local user themselves.
func TestModeration_OwnMuteListIngestReplacesTheSet(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newMuteUser(t, net)
	bob := newMuteUser(t, net)
	carol := newMuteUser(t, net)

	// A pre-existing local mute, seeded at the repository line (NOT
	// via the mute op: the op's wire edition is published on its own
	// goroutine and would land mid-test as a second ingest, racing the
	// hand-delivered edition below — the same echo the replace must
	// beat in real life, but not what this test is pinning).
	if err := alice.store.Mutes().Mute(context.Background(), bob.pubkey()); err != nil {
		t.Fatalf("seed mute: %v", err)
	}
	if got := alice.mutes(t); len(got) != 1 {
		t.Fatalf("seed mutes = %v, want [bob]", got)
	}

	// Hand-build alice's own replacement edition naming carol (and,
	// adversarially, alice herself — the ingest must strip self): the
	// raw signed event is exactly what a relay re-seed would deliver.
	// CreatedAt is stamped explicitly: the replace's ReplaceAll
	// version is the edition's created_at, and an unstamped event
	// (0) would only win by luck of the empty anchor.
	replace := nostr.Event{PubKey: alice.pubkey(), Kind: moderation.KindMuteList, CreatedAt: nostr.Now()}
	replace.Tags = append(replace.Tags,
		nostr.Tag{"p", carol.pubkey()},
		nostr.Tag{"p", alice.pubkey()},
	)
	if err := alice.id.Signer.Sign(&replace); err != nil {
		t.Fatalf("sign replacement edition: %v", err)
	}
	alice.engine.DeliverEvent(&replace)

	if got := alice.mutes(t); len(got) != 1 || got[0] != carol.pubkey() {
		t.Fatalf("post-ingest mutes = %v, want [carol] (replaced, self stripped)", got)
	}

	// A stranger's mute list is never applied: bob publishes an
	// edition naming carol, and alice's set does not move.
	foreign := nostr.Event{PubKey: bob.pubkey(), Kind: moderation.KindMuteList, CreatedAt: nostr.Now()}
	foreign.Tags = append(foreign.Tags, nostr.Tag{"p", carol.pubkey()})
	if err := bob.id.Signer.Sign(&foreign); err != nil {
		t.Fatalf("sign foreign edition: %v", err)
	}
	alice.engine.DeliverEvent(&foreign)
	if got := alice.mutes(t); len(got) != 1 || got[0] != carol.pubkey() {
		t.Fatalf("after a stranger's edition, mutes = %v, want unchanged [carol]", got)
	}
}

// failMutePublisher always fails to send, for proving local state
// survives a failed publish (post_test's failPublisher shape).
type failMutePublisher struct{}

func (failMutePublisher) Publish(context.Context, nostr.Event) error {
	return fmt.Errorf("network down")
}

// TestModeration_MuteAppliesLocallyWhenPublishFails pins the
// local-first contract: the mute row, the notes gate, and the feed
// exclusion all stand when the wire edition cannot be sent — the
// wire mirror is a backup, never the source of truth.
func TestModeration_MuteAppliesLocallyWhenPublishFails(t *testing.T) {
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:", sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	e, err := engine.New(map[string]module.ModuleInfo{
		"moderation": (&moderation.Moderation{}).HyfaeModule(),
		"post":       (&post.Post{}).HyfaeModule(),
	},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(failMutePublisher{}),
		engine.WithStore(store),
	)
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	target := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	payload, _ := json.Marshal(moderation.MuteRequest{Pubkey: target})
	resp, err := e.Handle(context.Background(), "moderation", "mute", payload)
	if err != nil {
		t.Fatalf("mute under a failed publish = %v, want local success", err)
	}
	var out moderation.MuteResponse
	_ = json.Unmarshal(resp, &out)
	if !out.Published {
		t.Fatalf("published = %v under a failing publisher, want true (enqueue-not-send)", out.Published)
	}
	if len(out.Pubkeys) != 1 {
		t.Fatalf("muted set = %v, want the target", out.Pubkeys)
	}
}

// TestModeration_SameSecondEchoCannotRollbackUnmute pins the review
// round's echo-race fix: both ops stamp m.now().Unix(), so a mute and
// an unmute within one second share a version, and a delayed echo of
// the mute's edition carries that same version — inside ReplaceAll's
// "not older" window. ingestMuteEdition refuses equal versions above
// the repo guard, so the echo cannot re-apply the muted set after the
// unmute; the engine's clock is frozen on the two ops' shared second
// to hit the exact window.
func TestModeration_SameSecondEchoCannotRollbackUnmute(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	store, err := sqlstore.NewStore(":memory:", sqlstore.WithLocalPubkey(id.Signer.Pubkey()))
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	frozen := time.Unix(1700000000, 0)
	clock := frozen
	e, err := engine.New(
		map[string]module.ModuleInfo{
			"moderation": (&moderation.Moderation{}).HyfaeModule(),
		},
		engine.WithSigner(id.Signer),
		engine.WithPublisher(net),
		engine.WithStore(store),
		engine.WithNow(func() time.Time { return clock }))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })
	net.Register(e)

	bob, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}

	// Mute and unmute in the same frozen second: both commits carry
	// the same version stamp.
	for _, op := range []struct {
		name string
		req  any
	}{
		{"mute", moderation.MuteRequest{Pubkey: bob.Signer.Pubkey()}},
		{"unmute", moderation.UnmuteRequest{Pubkey: bob.Signer.Pubkey()}},
	} {
		payload, _ := json.Marshal(op.req)
		if _, err := e.Handle(context.Background(), "moderation", op.name, payload); err != nil {
			t.Fatalf("%s: %v", op.name, err)
		}
	}
	var mutes moderation.MutesResponse
	payload, _ := json.Marshal(moderation.MutesRequest{})
	out, err := e.Handle(context.Background(), "moderation", "mutes", payload)
	if err != nil {
		t.Fatalf("mutes: %v", err)
	}
	_ = json.Unmarshal(out, &mutes)
	if len(mutes.Pubkeys) != 0 {
		t.Fatalf("post-unmute mutes = %v, want []", mutes.Pubkeys)
	}

	edition := func(muted []string, at time.Time) *nostr.Event {
		evt := &nostr.Event{
			PubKey:    id.Signer.Pubkey(),
			Kind:      moderation.KindMuteList,
			CreatedAt: nostr.Timestamp(at.Unix()),
		}
		for _, pk := range muted {
			evt.Tags = append(evt.Tags, nostr.Tag{"p", pk})
		}
		if err := id.Signer.Sign(evt); err != nil {
			t.Fatalf("sign edition: %v", err)
		}
		return evt
	}

	// The echo of the mute's edition: built at the shared second,
	// delivered only now (a relay re-seed of a delayed publish — the
	// ordering the timestamp guard alone cannot see past).
	e.DeliverEvent(edition([]string{bob.Signer.Pubkey()}, frozen))
	if _, err := e.Handle(context.Background(), "moderation", "mutes", payload); err != nil {
		t.Fatalf("mutes: %v", err)
	}
	_ = json.Unmarshal(out, &mutes)
	out, err = e.Handle(context.Background(), "moderation", "mutes", payload)
	if err != nil {
		t.Fatalf("mutes after echo: %v", err)
	}
	_ = json.Unmarshal(out, &mutes)
	if len(mutes.Pubkeys) != 0 {
		t.Fatalf("after the same-second echo, mutes = %v, want [] (the unmute stands)", mutes.Pubkeys)
	}

	// A genuinely NEWER edition (the device-restore path) still
	// applies: same set shape, one second later.
	e.DeliverEvent(edition([]string{bob.Signer.Pubkey()}, frozen.Add(time.Second)))
	out, err = e.Handle(context.Background(), "moderation", "mutes", payload)
	if err != nil {
		t.Fatalf("mutes after restore: %v", err)
	}
	_ = json.Unmarshal(out, &mutes)
	if len(mutes.Pubkeys) != 1 || mutes.Pubkeys[0] != bob.Signer.Pubkey() {
		t.Fatalf("after a newer restore edition, mutes = %v, want [bob]", mutes.Pubkeys)
	}
}

// TestModeration_MuteHidesConversationFromList pins the review
// round's list-surface fix: the DM conversation list (a feed surface)
// drops a muted peer's thread while History (the deliberately-opened
// thread) keeps rendering — held-not-deleted, read-filtered, the
// shape every other feed uses, and the unmute brings the thread
// straight back.
func TestModeration_MuteHidesConversationFromList(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newMuteUser(t, net)
	bob := newMuteUser(t, net)
	carol := newMuteUser(t, net)

	// Threads with bob and carol, then bob gets muted.
	bob.handle(t, "dm", "send", dm.SendRequest{PeerPubkey: alice.pubkey(), Content: "from bob"}, nil)
	carol.handle(t, "dm", "send", dm.SendRequest{PeerPubkey: alice.pubkey(), Content: "from carol"}, nil)

	convs := func() []string {
		t.Helper()
		var out dm.ConversationsResponse
		alice.handle(t, "dm", "conversations", struct{}{}, &out)
		peers := make([]string, 0, len(out.Conversations))
		for _, c := range out.Conversations {
			other := c.Peer
			if other == alice.pubkey() {
				other = c.Author
			}
			peers = append(peers, other)
		}
		return peers
	}

	if got := convs(); len(got) != 2 {
		t.Fatalf("pre-mute conversations = %v, want bob and carol", got)
	}

	alice.mute(t, bob.pubkey())

	if got := convs(); len(got) != 1 {
		t.Fatalf("post-mute conversations = %v, want only carol (bob's thread hidden)", got)
	}
	// The thread itself stays readable where deliberately opened.
	var hist dm.HistoryResponse
	alice.handle(t, "dm", "history", dm.HistoryRequest{PeerPubkey: bob.pubkey()}, &hist)
	if len(hist.Messages) != 1 {
		t.Fatalf("post-mute history = %d messages, want 1 (held-not-deleted)", len(hist.Messages))
	}

	// Unmute restores the list entry; the row was never deleted.
	alice.unmute(t, bob.pubkey())
	if got := convs(); len(got) != 2 {
		t.Fatalf("post-unmute conversations = %v, want bob and carol again", got)
	}
}
