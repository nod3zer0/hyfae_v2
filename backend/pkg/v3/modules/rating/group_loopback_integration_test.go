//go:build !js

package rating_test

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/localrelay"
	rating "nod3zer0/hyfae-v2/backend/pkg/v3/modules/rating"
)

func TestAcceptedGroupStorageAcrossRealLoopbackRelay(t *testing.T) {
	hub, err := localrelay.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = hub.Stop() })
	net := &realAliasRelayNetwork{url: hub.URL}
	t.Cleanup(net.close)
	alice, _ := newGroupStorageUser(t, net)
	declaration := declareTestAlias(t, alice, "loop-storage-a", "loop-storage-b")

	// Bob connects after publication and has only real relay backfill, not an
	// in-memory event copy, as the origin of this signed declaration.
	bob, _ := newGroupStorageUser(t, net)
	groupNote(t, bob, "loop-a-object", []string{"loop-storage-a"})
	groupNote(t, bob, "loop-b-object", []string{"loop-storage-b"})
	deadline := time.Now().Add(4 * time.Second)
	for {
		_, lookupErr := bob.store.Ratings().AliasDeclaration(context.Background(), declaration.Alias.EventID)
		if lookupErr == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("real relay did not backfill signed declaration")
		}
		time.Sleep(20 * time.Millisecond)
	}
	literalBaseline := exactRow(t, bob, "loop-storage-a").UniqueObjectCount
	if literalBaseline != 2 {
		t.Fatalf("foreign note and pending declaration missing before acceptance: %+v", groupTags(t, bob))
	}
	setAliasingTrust(t, bob, "fn:aliasing", alice.pubkey(), 0.8)
	acceptSuggestion(t, bob, []string{declaration.Alias.EventID})
	row := groupRow(t, bob, "loop-storage-a", "loop-storage-b")
	if row.UniqueObjectCount-row.ProtectedObjectCount != 2 || len(row.ExactTags) != 2 {
		t.Fatalf("real relay accepted group did not change storage accounting: %+v", row)
	}
	// Removal is local-only and immediately returns literal rows without erasing
	// raw signed evidence or changing the origin node's accepted choice.
	bob.handle(t, "rating", "removeAliases", rating.AliasPairActionRequest{EventIDs: []string{declaration.Alias.EventID}}, nil)
	if exactRow(t, bob, "loop-storage-b").UniqueObjectCount != literalBaseline {
		t.Fatal("literal member count regressed after local removal")
	}
	if got := aliasGroupFor(t, alice, "loop-storage-a"); len(got) != 2 {
		t.Fatal("local storage removal mutated origin network state")
	}
	if _, err := bob.store.Ratings().AliasDeclaration(context.Background(), declaration.Alias.EventID); err != nil {
		t.Fatal("real relay evidence was deleted on local regrouping")
	}
}
