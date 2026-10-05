package post_test

import (
	"encoding/json"

	"context"
	"github.com/nbd-wtf/go-nostr"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/comment"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// newBlockUser is newUser with the store's blocked-tag gate armed
// (WithLocalPubkey): without it the gate is inert, and every blocked-tag
// test below would silently test nothing.
func newBlockUser(t *testing.T, net *enginetest.FakeNetwork) *user {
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
		"post":    (&post.Post{}).HyfaeModule(),
		"comment": (&comment.Comment{}).HyfaeModule(),
		"rating":  (&rating.Rating{}).HyfaeModule(),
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

// blockTag / unblockTag are the op-level shorthands these tests use.
func (u *user) blockTag(t *testing.T, tag string) post.BlockTagResponse {
	t.Helper()
	var resp post.BlockTagResponse
	u.handle(t, "blockTag", post.BlockTagRequest{Tag: tag}, &resp)
	return resp
}

func (u *user) unblockTag(t *testing.T, tag string) {
	t.Helper()
	u.handle(t, "unblockTag", post.UnblockTagRequest{Tag: tag}, nil)
}

// eventFromRaw unmarshals a created note's Raw bytes back into the
// signed event, the exact bytes a relay would push and the subscription
// path's exact input.
func eventFromRaw(t *testing.T, raw []byte) *nostr.Event {
	t.Helper()
	var evt nostr.Event
	if err := json.Unmarshal(raw, &evt); err != nil {
		t.Fatalf("unmarshal raw event: %v", err)
	}
	return &evt
}

// TestPost_BlockTagPurgesHeldContentAndGatesFutureIngest pins the
// verdict's two halves in one flow: blockTag deletes what is already
// stored (another author's tagged post disappears from its feed) and
// the gate keeps new notes carrying the tag out (DeliverEvent of a
// tagged post leaves no row behind).
func TestPost_BlockTagPurgesHeldContentAndGatesFutureIngest(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)
	bob := newBlockUser(t, net)

	// Bob creates a #spam-tagged post; alice ingests it (its own signed
	// event re-delivered, the same bytes a relay would push).
	var created post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "buy followers", Tags: []string{"spam"}}, &created)
	alice.engine.DeliverEvent(eventFromRaw(t, created.Note.Raw))

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "spam"}, &feed)
	if len(feed.Posts) != 1 {
		t.Fatalf("pre-block feed(spam) has %d posts, want 1", len(feed.Posts))
	}

	purged := alice.blockTag(t, "spam")
	if purged.Purged != 1 {
		t.Fatalf("blockTag purged %d notes, want 1", purged.Purged)
	}

	alice.handle(t, "feed", post.FeedRequest{Tag: "spam"}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("post-block feed(spam) has %d posts, want 0", len(feed.Posts))
	}

	// The gate: bob posts again, alice ingests, nothing is stored.
	var second post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "more spam", Tags: []string{"spam"}}, &second)
	alice.engine.DeliverEvent(eventFromRaw(t, second.Note.Raw))
	alice.handle(t, "feed", post.FeedRequest{Tag: "spam"}, &feed)
	if len(feed.Posts) != 0 {
		t.Fatalf("gated feed(spam) has %d posts, want 0", len(feed.Posts))
	}
}

// TestPost_BlockTagKeepsOwnContent pins the own-content exception: the
// blocking user's own post carrying the blocked tag survives both the
// purge and the gate.
func TestPost_BlockTagKeepsOwnContent(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)

	var mine post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "my own take", Tags: []string{"spam"}}, &mine)

	purged := alice.blockTag(t, "spam")
	if purged.Purged != 0 {
		t.Fatalf("blockTag purged %d notes, want 0 (own content survives)", purged.Purged)
	}

	var feed post.FeedResponse
	alice.handle(t, "feed", post.FeedRequest{Tag: "spam"}, &feed)
	if len(feed.Posts) != 1 || feed.Posts[0].Note.ID != mine.Note.ID {
		t.Fatalf("own post did not survive the block: %+v", feed.Posts)
	}
}

// TestPost_BlockTagTombstonesDeadReferences pins the tombstone read:
// a gated note's id answers post.tombstone with the blocked tag, and
// the fetch-anyway path (SaveIgnoringBlock through fetchById's local
// short-circuit) stores the note despite the verdict. Without a
// connection manager the fetch itself is a not-found, so this test
// exercises the tombstone half only.
func TestPost_BlockTagTombstonesDeadReferences(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)
	bob := newBlockUser(t, net)

	var created post.CreateResponse
	bob.handle(t, "create", post.CreateRequest{Content: "gated", Tags: []string{"crypto"}}, &created)
	alice.engine.DeliverEvent(eventFromRaw(t, created.Note.Raw))

	alice.blockTag(t, "crypto")

	var ts post.TombstoneResponse
	alice.handle(t, "tombstone", post.TombstoneRequest{ID: created.Note.ID}, &ts)
	if !ts.Found || ts.Tag != "crypto" || !ts.StillBlocked {
		t.Fatalf("tombstone = %+v, want found/tag=crypto/stillBlocked", ts)
	}

	// Unblock clears the tombstones: the same id answers not-found.
	alice.unblockTag(t, "crypto")
	alice.handle(t, "tombstone", post.TombstoneRequest{ID: created.Note.ID}, &ts)
	if ts.Found {
		t.Fatalf("tombstone after unblock = %+v, want not-found", ts)
	}
}

// TestPost_TagCountsCarryBlockedFlag pins the census shadow: the
// blocked tag rides on the response's blocked list (its census count
// is zero — blocked content is never stored) so the browser can
// render the undo row.
func TestPost_TagCountsCarryBlockedFlag(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "ok", Tags: []string{"go"}}, &created)

	alice.blockTag(t, "noise")

	var counts post.TagCountsResponse
	alice.handle(t, "tagCounts", post.TagCountsRequest{}, &counts)
	for _, c := range counts.Tags {
		if c.Tag == "noise" && !c.Blocked {
			t.Fatalf("census row for blocked tag noise not flagged: %+v", c)
		}
	}
	found := false
	for _, b := range counts.Blocked {
		if b == "noise" {
			found = true
		}
	}
	if !found {
		t.Fatalf("blocked list = %v, want noise present", counts.Blocked)
	}
}

// TestPost_TagCountsOwnContentSurvivesTheBlock pins the census's
// own-content exception: this user's own posts carrying a blocked tag
// survive the purge (the block's target is other people's noise), so
// their census count is nonzero while the row stays flagged —
// "usually zero", not always. Without the exception pinned, a future
// purge widening to own content would silently change the census
// contract.
func TestPost_TagCountsOwnContentSurvivesTheBlock(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newBlockUser(t, net)

	var created post.CreateResponse
	alice.handle(t, "create", post.CreateRequest{Content: "my own noise", Tags: []string{"noise"}}, &created)

	purged := alice.blockTag(t, "noise")
	if purged.Purged != 0 {
		t.Fatalf("purged = %d, want 0: the purge never touches own content", purged.Purged)
	}

	var counts post.TagCountsResponse
	alice.handle(t, "tagCounts", post.TagCountsRequest{}, &counts)
	found := false
	for _, c := range counts.Tags {
		if c.Tag == "noise" {
			found = true
			if c.Count != 1 {
				t.Fatalf("census count for blocked own-content tag = %d, want 1", c.Count)
			}
			if !c.Blocked {
				t.Fatalf("own-content row must still carry the blocked flag: %+v", c)
			}
		}
	}
	if !found {
		t.Fatalf("census = %+v, want a noise row (own content survives the block)", counts.Tags)
	}
}
