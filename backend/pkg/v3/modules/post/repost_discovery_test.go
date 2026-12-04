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
	"time"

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
	// evicts it by construction. The trim orders by ARRIVAL
	// (ingested_at, stamped here through the save path) since the
	// arrival-vs-claim fix — the ring's "oldest" is the first-arrived,
	// not the oldest claim. Fillers come from DISTINCT authors: the
	// per-author budget (the xvd-stat fix) stops one voice from filling
	// the ring, so a full ring needs many voices.
	var seedID string
	now := time.Now()
	for i := range discoveryTestRingSize + 1 {
		author, err := identity.Generate()
		if err != nil {
			t.Fatalf("identity.Generate filler %d: %v", i, err)
		}
		evt := nostr.Event{
			PubKey:    author.Signer.Pubkey(),
			Kind:      post.Kind,
			Content:   fmt.Sprintf("ring filler %d", i),
			CreatedAt: nostr.Timestamp(1000 + i),
		}
		if err := author.Signer.Sign(&evt); err != nil {
			t.Fatalf("sign ring filler %d: %v", i, err)
		}
		note := network.NoteFromEvent(evt)
		// The first filler ARRIVES first (the card the user rendered
		// and then watched vanish under the old wire-timestamp trim);
		// each later filler arrives a second later, so the trim's
		// arrival ordering evicts exactly the first one.
		arrived := now.Add(-time.Duration(discoveryTestRingSize+1-i) * time.Second)
		note.ArrivedAt = &arrived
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

// TestRepost_TrimKeepsOldClaimedFreshArrival pins the fix itself: a
// discovery card whose CLAIMED timestamp is ancient but which the node
// fetched today must SURVIVE the trim that would have evicted it under
// the wire-timestamp ordering — the owner's exact repost-not-found
// report, guarded at the storage layer.
func TestRepost_TrimKeepsOldClaimedFreshArrival(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	ctx := context.Background()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	now := time.Now()
	var ancientID string
	for i := range discoveryTestRingSize {
		author, err := identity.Generate()
		if err != nil {
			t.Fatalf("identity.Generate filler %d: %v", i, err)
		}
		evt := nostr.Event{
			PubKey:    author.Signer.Pubkey(),
			Kind:      post.Kind,
			Content:   fmt.Sprintf("ring filler %d", i),
			CreatedAt: nostr.Timestamp(now.Add(-24 * time.Hour).Unix()),
		}
		if err := author.Signer.Sign(&evt); err != nil {
			t.Fatalf("sign ring filler %d: %v", i, err)
		}
		note := network.NoteFromEvent(evt)
		arrived := now.Add(-time.Duration(discoveryTestRingSize-i) * time.Second)
		note.ArrivedAt = &arrived
		if err := alice.store.Notes().SaveDiscoveryNote(ctx, note); err != nil {
			t.Fatalf("SaveDiscoveryNote %d: %v", i, err)
		}
	}
	// The old-claimed card arrives LAST (just rendered) but CLAIMS two
	// years old — the shape the wire-timestamp trim evicted on the next
	// ingest.
	evt := nostr.Event{
		PubKey:    id.Signer.Pubkey(),
		Kind:      post.Kind,
		Content:   "the ancient-claimed card the user just rendered",
		CreatedAt: nostr.Timestamp(now.Add(-2 * 365 * 24 * time.Hour).Unix()),
	}
	if err := id.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign ancient card: %v", err)
	}
	note := network.NoteFromEvent(evt)
	arrived := now
	note.ArrivedAt = &arrived
	if err := alice.store.Notes().SaveDiscoveryNote(ctx, note); err != nil {
		t.Fatalf("SaveDiscoveryNote ancient: %v", err)
	}
	ancientID = note.ID
	trimmed, err := alice.store.Notes().TrimDiscoveryRing(ctx, discoveryTestRingSize)
	if err != nil {
		t.Fatalf("TrimDiscoveryRing: %v", err)
	}
	if trimmed != 1 {
		t.Fatalf("trim evicted %d rows, want exactly the one oldest-arrived filler", trimmed)
	}
	if _, err := alice.store.Notes().Get(ctx, ancientID); err != nil {
		t.Fatalf("the just-rendered ancient-claimed card was evicted: %v", err)
	}
}

// discoveryTestRingSize mirrors cmd/hyfae_ffi.discoveryRingSize (the
// FFI layer's own budget): the module layer cannot import the cmd
// package, so the constant is restated here with a same-value reason.
const discoveryTestRingSize = 150

// discoveryTestAuthorCap mirrors repository/sql's
// discoveryTestAuthorCap (the per-author share of the ring): same
// restatement reason as the size constant above.
const discoveryTestAuthorCap = 37

// TestDiscoveryRing_PerAuthorBudgetCapsFlood pins the xvd-stat fix: one
// account flooding 91 near-identical posts cannot hold more than the
// per-author cap of ring rows — the picker's trending read and the
// Discovery tab keep the other voices on offer. The cap clears as old
// rows trim out (trim is arrival-ordered), so a real author re-enters.
func TestDiscoveryRing_PerAuthorBudgetCapsFlood(t *testing.T) {
	net := &enginetest.FakeNetwork{}
	alice := newUser(t, net)
	ctx := context.Background()
	id, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	now := time.Now()
	flooded := 0
	for i := range discoveryTestRingSize + 10 {
		evt := nostr.Event{
			PubKey:    id.Signer.Pubkey(),
			Kind:      post.Kind,
			Content:   fmt.Sprintf("flood blob %d", i),
			CreatedAt: nostr.Timestamp(now.Add(time.Duration(i) * time.Second).Unix()),
		}
		if err := id.Signer.Sign(&evt); err != nil {
			t.Fatalf("sign flood %d: %v", i, err)
		}
		note := network.NoteFromEvent(evt)
		arrived := now.Add(time.Duration(i) * time.Second)
		note.ArrivedAt = &arrived
		if err := alice.store.Notes().SaveDiscoveryNote(ctx, note); err != nil {
			t.Fatalf("SaveDiscoveryNote %d: %v", i, err)
		}
		flooded++
	}
	held, err := alice.store.Notes().ListDiscoveryNotes(ctx)
	if err != nil {
		t.Fatalf("ListDiscoveryNotes: %v", err)
	}
	byAuthor := 0
	for _, n := range held {
		if n.Author.Node.Pubkey == id.Signer.Pubkey() {
			byAuthor++
		}
	}
	if byAuthor > discoveryTestAuthorCap {
		t.Fatalf("flood holds %d ring rows, want at most the per-author cap %d", byAuthor, discoveryTestAuthorCap)
	}
	if flooded > discoveryTestRingSize+1 && byAuthor == flooded {
		t.Fatalf("the budget never engaged: %d rows all held by the flooder", byAuthor)
	}
	// A different voice still lands beside the flood — the sample keeps
	// other authors on offer.
	other, err := identity.Generate()
	if err != nil {
		t.Fatalf("identity.Generate: %v", err)
	}
	evt := nostr.Event{
		PubKey:    other.Signer.Pubkey(),
		Kind:      post.Kind,
		Content:   "a distinct voice",
		CreatedAt: nostr.Timestamp(now.Add(time.Hour).Unix()),
	}
	if err := other.Signer.Sign(&evt); err != nil {
		t.Fatalf("sign distinct: %v", err)
	}
	note := network.NoteFromEvent(evt)
	arrived := now.Add(time.Hour)
	note.ArrivedAt = &arrived
	if err := alice.store.Notes().SaveDiscoveryNote(ctx, note); err != nil {
		t.Fatalf("SaveDiscoveryNote distinct: %v", err)
	}
	held, err = alice.store.Notes().ListDiscoveryNotes(ctx)
	if err != nil {
		t.Fatalf("ListDiscoveryNotes after distinct: %v", err)
	}
	found := false
	for _, n := range held {
		if n.ID == note.ID {
			found = true
		}
	}
	if !found {
		t.Fatal("the distinct voice's post did not land beside the flood")
	}
}
