package sql_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// TestContributions_RecordThenListRoundTrips the ledger's whole
// contract: appended rows come back oldest-first with peer, ids, weight,
// and timestamp intact.
func TestContributions_RecordThenListRoundTrips(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	first := repository.ContributionEntry{Peer: "alice", NoteIDs: `["n1","n2"]`, Weight: 1, ServedAt: 100}
	second := repository.ContributionEntry{Peer: "bob", NoteIDs: `["n3"]`, Weight: 1, ServedAt: 200}
	for _, e := range []repository.ContributionEntry{first, second} {
		if err := store.Contributions().RecordContribution(ctx, e); err != nil {
			t.Fatalf("RecordContribution: %v", err)
		}
	}

	rows, err := store.Contributions().ListContributions(ctx)
	if err != nil {
		t.Fatalf("ListContributions: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	// Oldest first, so the decay read folds events in the order they
	// happened.
	if rows[0].Peer != "alice" || rows[0].ServedAt != 100 || rows[0].NoteIDs != `["n1","n2"]` {
		t.Fatalf("oldest row = %+v, want alice's entry", rows[0])
	}
	if rows[1].Peer != "bob" || rows[1].ServedAt != 200 {
		t.Fatalf("newest row = %+v, want bob's entry", rows[1])
	}
}

// TestContributions_PruneDropsOldRows proves the size bound: entries
// older than the horizon disappear, newer ones survive.
func TestContributions_PruneDropsOldRows(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	old := repository.ContributionEntry{Peer: "alice", NoteIDs: `["n1"]`, Weight: 1, ServedAt: 100}
	fresh := repository.ContributionEntry{Peer: "bob", NoteIDs: `["n2"]`, Weight: 1, ServedAt: 900}
	for _, e := range []repository.ContributionEntry{old, fresh} {
		if err := store.Contributions().RecordContribution(ctx, e); err != nil {
			t.Fatalf("RecordContribution: %v", err)
		}
	}

	if err := store.Contributions().PruneContributions(ctx, 500); err != nil {
		t.Fatalf("PruneContributions: %v", err)
	}
	rows, err := store.Contributions().ListContributions(ctx)
	if err != nil {
		t.Fatalf("ListContributions: %v", err)
	}
	if len(rows) != 1 || rows[0].Peer != "bob" {
		t.Fatalf("after prune: %+v, want only bob's fresh row", rows)
	}
}
