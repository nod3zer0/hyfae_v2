package post_test

// Reproduction for the owner report "cannot repost stuff from discovery"
// (error: post: look up repost target <hex>: not found). The discovery
// ring's rows are kind:1 notes in the notes table with discovered=1, and
// post.discoveryFeed serves them from the SAME store post.repost reads.
// This pin walks the exact user path: seed a discovery note the way the
// FFI pump's ingest half does (SaveDiscoveryNote over a signed kind:1
// event), read the feed through post.discoveryFeed, take the rendered
// post id from the wire row, and call post.repost with it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestRepost_TargetFromDiscoveryFeedIsRepostable(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	ctx := context.Background()

	// A stranger's post, seeded exactly the pump's ingest half seeds one:
	// a signed kind:1 event through SaveDiscoveryNote (the wire row is
	// discovered=1 in the same notes table ordinary rows live in).
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	evt := nostr.Event{
		PubKey:    id.Signer.Pubkey(),
		Kind:      post.Kind,
		Content:   "a stranger's discovery-rail post",
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"t", "photography"}},
	}
	if err := id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign discovery post: %v", err)
	}
	if err := alice.store.Notes().SaveDiscoveryNote(ctx, network.NoteFromEvent(evt)); err != nil {
		t.Fatalf("SaveDiscoveryNote: %v", err)
	}

	// The feed read, then the id off the wire row — the exact value the
	// frontend's PostSerializer carries into post.repost.
	var disc post.FeedResponse
	alice.handle(t, "discoveryFeed", post.DiscoveryFeedRequest{}, &disc)
	if len(disc.Posts) != 1 {
		t.Fatalf("discoveryFeed returned %d posts, want 1", len(disc.Posts))
	}
	wireID := disc.Posts[0].Note.ID

	// The repost itself.
	payload, err := json.Marshal(post.RepostRequest{PostID: wireID})
	if err != nil {
		t.Fatalf("marshal repost request: %v", err)
	}
	if _, err := alice.engine.Handle(ctx, "post", "repost", payload); err != nil {
		t.Fatalf("post.repost on a discovery-feed row: %v", err)
	}

	// The stored target is the flagged row, held in the ordinary table —
	// Get and the discovery read must agree on which store a note lives
	// in (the same storage contract every other op on a note id rides).
	held, err := alice.store.Notes().Get(ctx, wireID)
	if err != nil {
		t.Fatalf("Get(repost target): %v", err)
	}
	if held.Kind != post.Kind || len(held.Raw) == 0 {
		t.Fatalf("held discovery row kind=%d raw=%d, want kind:1 with signed bytes", held.Kind, len(held.Raw))
	}
}

// The trim race the owner's report could be: TrimDiscoveryRing rides
// EVERY ingest, and a ring of older-than-newest-N rows sheds them — a
// just-rendered card's id can stop resolving between feed render and
// tap. This pin states the honest contract: after a trim that evicts a
// row, Get on the evicted id fails with ErrNotFound (the report's
// error), and the ring never drops a row still within the newest
// discoveryRingSize — so an eviction means the row is older than the
// whole window, which is trim working, not a lookup bug.
func TestRepost_TrimEvictionIsTheHonestNotFound(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	ctx := context.Background()

	// One row past a full ring: the trim that rides the next ingest
	// evicts it by construction.
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	var seedID string
	for i := range discoveryTestRingSize + 1 {
		evt := nostr.Event{
			PubKey:    id.Signer.Pubkey(),
			Kind:      post.Kind,
			Content:   fmt.Sprintf("ring filler %d", i),
			CreatedAt: nostr.Timestamp(1000 + i),
		}
		if err := id.Signer.Sign(&evt); err != nil {
			t.Fatalf("sign ring filler: %v", err)
		}
		note := network.NoteFromEvent(evt)
		if err := alice.store.Notes().SaveDiscoveryNote(ctx, note); err != nil {
			t.Fatalf("SaveDiscoveryNote %d: %v", i, err)
		}
		if i == 0 {
			seedID = note.ID
		}
	}
	trimmed, err := alice.store.Notes().TrimDiscoveryRing(ctx, discoveryTestRingSize)
	if err != nil {
		t.Fatalf("TrimDiscoveryRing: %v", err)
	}
	if trimmed != 1 {
		t.Fatalf("trim evicted %d rows, want the one oldest", trimmed)
	}
	if _, err := alice.store.Notes().Get(ctx, seedID); err == nil {
		t.Fatal("Get on an evicted ring row succeeded; the not-found path is unreachable")
	} else if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("evicted-row Get error = %v, want ErrNotFound", err)
	}
}

// discoveryTestRingSize mirrors cmd/hyfae_ffi.discoveryRingSize (the
// FFI layer's own budget): the module layer cannot import the cmd
// package, so the constant is restated here with a same-value reason.
const discoveryTestRingSize = 150
