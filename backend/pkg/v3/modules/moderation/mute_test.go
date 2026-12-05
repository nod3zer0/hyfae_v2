// The person-mute tests (block-and-report ticket 01, revised by
// moderation-ux ticket 08): op contract, the repository gates (notes
// Save, DM Save, feed exclusion), and the local-only rule — nothing is
// ever published about a mute, so a restored device starts unmuted and
// the wire never names a muted person.
package moderation_test

import (
	"context"
	"encoding/json"
	"testing"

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

// TestModeration_MutePublishesNothing pins ticket 08's reversal: the
// mute verdict lives in the local table and NOWHERE else — no
// kind:10000 edition, nothing for a relay or a third party to read.
// (The original design published a complete-set backup edition; the
// owner took it local, the same locality the flagger exclusions took.)
func TestModeration_MutePublishesNothing(t *testing.T) {
	net := enginetest.NewRecordingNet()
	alice := newMuteUser(t, net)
	bob := newMuteUser(t, net)
	carol := newMuteUser(t, net)

	alice.mute(t, bob.pubkey())
	alice.mute(t, carol.pubkey())
	alice.unmute(t, bob.pubkey())

	if events := net.OfKind(nostr.KindMuteList); len(events) != 0 {
		t.Fatalf("kind:10000 events on the wire = %d, want 0 (mutes are local-only)", len(events))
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
	alice.handle(t, "post", "feed", post.FeedRequest{Tag: "golang"}, &feed)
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
