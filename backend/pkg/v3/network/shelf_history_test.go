package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBackfill_ShelfWantIsScopedCoalescedAndOnlyCountsNewMatches(t *testing.T) {
	view := NewNetworkView()
	mgr := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	published := make(chan Note, 2)
	queue := NewDeliveryQueueFunc(func(note Note) error {
		published <- note
		return nil
	})
	b := NewBackfill(mgr, store, store, contact("self"), queue)
	defer b.Stop()
	ready := make(chan string, 1)
	b.SetShelfReadyNotifier(func(queryID string, requestedAt time.Time) {
		ready <- queryID
	})

	store.Put(Note{
		ID: "held", Kind: KindTextNote, Author: contact("alice"),
		Timestamp: time.Unix(90, 0), Tags: []string{"kept"},
	})
	first := b.RequestShelfHistory("alice", " KEPT ", time.Unix(100, 0))
	require.True(t, first.Issued)
	require.NotEmpty(t, first.QueryID)

	select {
	case note := <-published:
		want, ok := ParseWantList(note)
		require.True(t, ok)
		assert.Equal(t, []string{"alice"}, want.Authors)
		assert.Equal(t, []string{"kept"}, want.Tags)
		assert.Equal(t, []int{KindTextNote}, want.Kinds)
		assert.Equal(t, time.Unix(100, 0), want.Until, "the same-second cohort must remain in scope")
		assert.Equal(t, first.QueryID, want.Handle)
	case <-time.After(time.Second):
		t.Fatal("Shelf history must emit a peer discovery want")
	}

	// The arriving post shares the boundary second. The held post is already in
	// the baseline; a coalesced ask must not replace it with this larger count.
	store.Put(Note{
		ID: "new-same-second", Kind: KindTextNote, Author: contact("alice"),
		Timestamp: time.Unix(100, 0), Tags: []string{"kept"},
	})
	reused := b.RequestShelfHistory("alice", "kept", time.Unix(100, 0))
	assert.False(t, reused.Issued, "coalescing must not report a newly issued want")
	assert.Equal(t, first.QueryID, reused.QueryID)
	assert.True(t, reused.Pending)
	select {
	case note := <-published:
		t.Fatalf("coalesced ask emitted a second want: %s", note.ID)
	default:
	}

	b.sweep()
	select {
	case queryID := <-ready:
		assert.Equal(t, first.QueryID, queryID)
	case <-time.After(time.Second):
		t.Fatal("new matching content should resolve the original query, not a replaced baseline")
	}

	fresh := b.RequestShelfHistory("alice", "kept", time.Unix(100, 0))
	assert.True(t, fresh.Issued, "a tap after pending clears is a fresh attempt")
	assert.NotEqual(t, first.QueryID, fresh.QueryID)
	select {
	case note := <-published:
		want, ok := ParseWantList(note)
		require.True(t, ok)
		assert.Equal(t, fresh.QueryID, want.Handle)
	case <-time.After(time.Second):
		t.Fatal("the fresh post-pending attempt should emit its own want")
	}
}
