package sql_test

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// The ring-promotion contract (the "most active tag is now empty" fix):
// a note the discovery ring sampled as a stranger's post (discovered=1,
// invisible to every tag feed) becomes a first-class held row the
// moment an ordinary Save accepts it. The widen's fetch-save is the
// path that matters — a tag pin's cold-start fetch pulls the tag's
// notes and saves them through Save; if the upsert left the ring flag
// standing, the pin's own fetch could never fill the tag's feed.
func TestNoteSavePromotesRingRow(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	note := network.Note{
		ID:        "ringrow1",
		Kind:      1,
		Content:   "a stranger's post the ring sampled",
		Timestamp: time.Now(),
		Tags:      []string{"bench"},
	}
	note.Author.Node.Pubkey = "strangerpk"

	// Ring arrival: the discovery path's write.
	if err := store.Notes().SaveDiscoveryNote(ctx, note); err != nil {
		t.Fatalf("SaveDiscoveryNote: %v", err)
	}
	held, err := store.Notes().ListByTag(ctx, "bench", 1)
	if err != nil {
		t.Fatalf("ListByTag after ring save: %v", err)
	}
	if len(held) != 0 {
		t.Fatalf("a ring row must be invisible to the tag feed, ListByTag = %d rows", len(held))
	}

	// The promotion: the ordinary path accepts the same note (the
	// widen's fetch-save, a tags-sub delivery, a followed author's
	// re-ingest — the acceptance IS the promotion).
	if err := store.Notes().Save(ctx, note); err != nil {
		t.Fatalf("Save: %v", err)
	}
	held, err = store.Notes().ListByTag(ctx, "bench", 1)
	if err != nil {
		t.Fatalf("ListByTag after Save: %v", err)
	}
	if len(held) != 1 {
		t.Fatalf("Save must promote the ring row into the tag feed, ListByTag = %d rows", len(held))
	}
	if held[0].ID != "ringrow1" {
		t.Fatalf("ListByTag row id = %q, want ringrow1", held[0].ID)
	}
}

// The mirror half: the ring path keeps re-affirming the flag on rows
// already ring-flagged (SaveDiscoveryNote's WHERE discovered = 1), and
// a promotion must not be reversible by a later ring replay of the same
// event (the pump's dedup map wipes at 4096; a re-seen ring note
// re-delivers).
func TestNoteRingReplayDoesNotDemote(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	note := network.Note{
		ID:        "promoted1",
		Kind:      1,
		Content:   "promoted by the widen, then re-seen by the ring",
		Timestamp: time.Now(),
		Tags:      []string{"bench"},
	}
	note.Author.Node.Pubkey = "strangerpk"

	if err := store.Notes().Save(ctx, note); err != nil {
		t.Fatalf("Save: %v", err)
	}
	// The discovery replay of the same event: its upsert arm must not
	// touch the promoted row (SaveDiscoveryNote's conflict arm only
	// re-affirms rows ALREADY ring-flagged).
	if err := store.Notes().SaveDiscoveryNote(ctx, note); err != nil {
		t.Fatalf("SaveDiscoveryNote replay: %v", err)
	}
	held, err := store.Notes().ListByTag(ctx, "bench", 1)
	if err != nil {
		t.Fatalf("ListByTag: %v", err)
	}
	if len(held) != 1 {
		t.Fatalf("a ring replay must not demote a promoted row, ListByTag = %d rows", len(held))
	}
}
