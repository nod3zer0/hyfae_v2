package sql_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// The trust reader's per-call cost (the funnel-crawl suspect): the
// coverage gate calls NoticeTrust per claimant per ingest — the
// reader rehydrates the whole WoT engine from the store each call.
// This bench measures the per-call shape at a realistic store: if one
// Rehydrate is cheap and N sequential reads scale linearly, the fix is
// a cache; if a single call is already heavy, the fix is the read
// itself.
func TestRehydrateCostShape(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// A realistic graph: 200 peer cells across 50 senders + a self vector.
	for i := 0; i < 200; i++ {
		sender := fmt.Sprintf("sender%02d", i/4)
		cell := wot.PeerCell{
			Sender: sender,
			Tag:    "fn:notifications",
			Target: fmt.Sprintf("target%03d", i%50),
			Ev:     wot.FromLean(0.6, 2),
			Stamp:  time.Now().Add(-time.Duration(i) * time.Minute),
		}
		if err := store.WoT().SavePeerCells(ctx, sender, []wot.PeerCell{cell}); err != nil {
			t.Fatalf("SavePeerCells %d: %v", i, err)
		}
	}

	// One rehydrate, timed.
	start := time.Now()
	engine, err := wot.Rehydrate(ctx, store.WoT())
	one := time.Since(start)
	if err != nil {
		t.Fatalf("Rehydrate: %v", err)
	}
	t.Logf("one Rehydrate: %v", one)

	// The gate's shape: 1000 sequential reads (one per ingested note).
	start = time.Now()
	for i := 0; i < 1000; i++ {
		_, err := wot.Rehydrate(ctx, store.WoT())
		if err != nil {
			t.Fatalf("rehydrate %d: %v", i, err)
		}
	}
	thousand := time.Since(start)
	t.Logf("1000 rehydrates: %v (%v each)", thousand, thousand/1000)
	if thousand > 5*time.Second {
		t.Fatalf("1000 sequential rehydrates took %v — per-call rehydrate is the ingest crawl", thousand)
	}
	_ = engine
}
