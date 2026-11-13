package sql_test

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// tag_activity_test.go pins the durable atlas's storage contract
// (network-resilience ticket 02): upserts increment and refresh
// last_seen, the boot-seed read is most-observed-first within a tag,
// and the prune is a size bound keyed on age.

func TestTagActivity_UpsertIncrementsAndRefreshes(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	at := time.Now().Add(-time.Hour).Unix()
	fresh := time.Now().Unix()
	for _, e := range []network.TagActivityEntry{
		{Tag: "mycology", Subject: "relay-a", Kind: network.TagActivityKindRelay, Observations: 3, LastSeen: at},
		{Tag: "mycology", Subject: "relay-a", Kind: network.TagActivityKindRelay, Observations: 4, LastSeen: fresh},
	} {
		if err := store.TagActivity().RecordTagActivity(ctx, e); err != nil {
			t.Fatalf("RecordTagActivity: %v", err)
		}
	}
	rows, err := store.TagActivity().ListTagActivity(ctx, network.TagActivityKindRelay)
	if err != nil {
		t.Fatalf("ListTagActivity: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("got %d rows, want 1 (the upsert's whole point)", len(rows))
	}
	if rows[0].Observations != 7 {
		t.Fatalf("observations = %d, want 3+4=7", rows[0].Observations)
	}
	if rows[0].LastSeen != fresh {
		t.Fatalf("last_seen = %d, want the refreshed stamp", rows[0].LastSeen)
	}
}

func TestTagActivity_ListsMostObservedFirstPerTagAndKindsSeparately(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	for _, e := range []network.TagActivityEntry{
		{Tag: "t", Subject: "relay-small", Kind: network.TagActivityKindRelay, Observations: 1, LastSeen: 1},
		{Tag: "t", Subject: "relay-big", Kind: network.TagActivityKindRelay, Observations: 9, LastSeen: 1},
		{Tag: "t", Subject: "peer-big", Kind: network.TagActivityKindPeer, Observations: 5, LastSeen: 1},
	} {
		if err := store.TagActivity().RecordTagActivity(ctx, e); err != nil {
			t.Fatalf("RecordTagActivity: %v", err)
		}
	}
	rows, err := store.TagActivity().ListTagActivity(ctx, network.TagActivityKindRelay)
	if err != nil {
		t.Fatalf("ListTagActivity: %v", err)
	}
	if len(rows) != 2 || rows[0].Subject != "relay-big" {
		t.Fatalf("relay rows = %+v, want relay-big first by observations", rows)
	}
	peerRows, err := store.TagActivity().ListTagActivity(ctx, network.TagActivityKindPeer)
	if err != nil {
		t.Fatalf("ListTagActivity(peer): %v", err)
	}
	if len(peerRows) != 1 || peerRows[0].Subject != "peer-big" {
		t.Fatalf("peer rows = %+v, want only the peer-kind row", peerRows)
	}
}

func TestTagActivity_PruneDropsOnlyAgedRows(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	old := time.Now().Add(-31 * 24 * time.Hour).Unix()
	fresh := time.Now().Unix()
	for _, e := range []network.TagActivityEntry{
		{Tag: "t", Subject: "relay-old", Kind: network.TagActivityKindRelay, Observations: 1, LastSeen: old},
		{Tag: "t", Subject: "relay-fresh", Kind: network.TagActivityKindRelay, Observations: 1, LastSeen: fresh},
	} {
		if err := store.TagActivity().RecordTagActivity(ctx, e); err != nil {
			t.Fatalf("RecordTagActivity: %v", err)
		}
	}
	if err := store.TagActivity().PruneTagActivity(ctx, time.Now().Add(-30*24*time.Hour).Unix()); err != nil {
		t.Fatalf("PruneTagActivity: %v", err)
	}
	rows, err := store.TagActivity().ListTagActivity(ctx, network.TagActivityKindRelay)
	if err != nil {
		t.Fatalf("ListTagActivity: %v", err)
	}
	if len(rows) != 1 || rows[0].Subject != "relay-fresh" {
		t.Fatalf("rows after prune = %+v, want only relay-fresh", rows)
	}
}

// TestTagActivity_SatisfiesNetworkAtlas compiles the structural proof
// the view's seam depends on: repository's interface IS the network
// package's atlas interface, whatever store sits behind it.
func TestTagActivity_SatisfiesNetworkAtlas(t *testing.T) {
	var _ network.TagActivityAtlas = openTestStore(t).TagActivity()
}
