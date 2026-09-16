package repobridge

import (
	"context"
	"testing"
	"time"

	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestSource_SnapshotIsCachedWithinTheTTL(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	defer store.Close()

	src := New(store)
	now := time.Unix(1000, 0)
	src.now = func() time.Time { return now }

	if err := store.Notes().Save(context.Background(), network.Note{
		ID: "n1", Author: social.Contact{Node: social.NewNode("author-1", "")}, Kind: 1,
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := src.Snapshot(); len(got) != 1 {
		t.Fatalf("Snapshot = %+v, want exactly [n1]", got)
	}

	// A second note is saved, but within the TTL window Snapshot must still
	// return the cached (stale) result rather than re-querying.
	if err := store.Notes().Save(context.Background(), network.Note{
		ID: "n2", Author: social.Contact{Node: social.NewNode("author-1", "")}, Kind: 1,
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	now = now.Add(1 * time.Second)
	if got := src.Snapshot(); len(got) != 1 {
		t.Fatalf("Snapshot within TTL = %+v, want the cached [n1] only", got)
	}

	// Once the TTL elapses, Snapshot must re-query and see n2.
	now = now.Add(snapshotCacheTTL)
	if got := src.Snapshot(); len(got) != 2 {
		t.Fatalf("Snapshot after TTL = %+v, want [n1 n2]", got)
	}
}
