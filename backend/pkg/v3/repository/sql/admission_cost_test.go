package sql_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/retention"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// The admission-path cost bench (the ~3.3s/note replay crawl behind the
// "subscriptions cleared after 20s" report): how long does ONE stranger
// AdmitNote take on a store already holding N notes — the shape every
// ingested stranger note takes when the retention controller is wired.
// Native-only: the mirror runner's filter takes TestMirror*/TestCheck-
// pointWait* only, and this bench wants the mattn driver anyway.
func TestAdmissionCostAtScale(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// The retention module wired the way the engine provisions it, so
	// the admission gate runs the real snapshot path.
	r := &retention.Retention{}
	mctx := module.NewContext(module.ContextParams{
		Parent: ctx,
		Store:  store,
	})
	if err := r.Provision(mctx); err != nil {
		t.Fatalf("provision: %v", err)
	}

	// Inflate the store with self-authored rows (admission-irrelevant
	// filler: the snapshot scans everything, which is the point).
	self := social.Contact{Node: social.NewNode("selfpk", "")}
	seedStart := time.Now()
	for i := 0; i < 1000; i++ {
		n := network.Note{
			ID:        fmt.Sprintf("seed%04d", i),
			Kind:      1,
			Content:   fmt.Sprintf("note %d content for the admission bench", i),
			Tags:      []string{"bench"},
			Author:    self,
			Timestamp: time.Now().Add(-time.Duration(1000-i) * time.Minute),
		}
		if err := store.Notes().Save(ctx, n); err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}

	t.Logf("seeding 1000 rows took %v (%v/row)", time.Since(seedStart), time.Since(seedStart)/1000)
	stranger := social.Contact{Node: social.NewNode("strangerpk", "")}
	n := network.Note{
		ID: "stranger-note-1", Kind: 1,
		Content: "a stranger's note", Tags: []string{"bench"},
		Author: stranger, Timestamp: time.Now(),
	}
	start := time.Now()
	decision, err := r.AdmitNote(ctx, n, repository.AdmissionBackground)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("AdmitNote: %v", err)
	}
	t.Logf("AdmitNote at N=1000: %v (allowed=%v)", elapsed, decision.Allowed)
	if elapsed > 500*time.Millisecond {
		t.Fatalf("AdmitNote took %v at N=1000 — the per-note snapshot is the replay crawl", elapsed)
	}
}
