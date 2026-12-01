package sql_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"

	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func openTestStore(t *testing.T) *sqlstore.SQLStore {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

// TestStore_WithTxTagActivityIsWired pins newTxStore's repo wiring:
// every TagActivity call inside a WithTx scope must reach the
// tx-scoped repo, not a nil interface. newTxStore wired every sibling
// repo except this one, so any WithTx use of the atlas nil-derefed.
func TestStore_WithTxTagActivityIsWired(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	err := store.WithTx(ctx, func(tx repository.Store) error {
		return tx.TagActivity().RecordTagActivity(ctx, network.TagActivityEntry{
			Tag: "golang", Subject: "relay-1", Kind: "relay", Observations: 1, LastSeen: 100,
		})
	})
	if err != nil {
		t.Fatalf("WithTx: %v", err)
	}

	rows, err := store.TagActivity().ListTagActivity(ctx, "relay")
	if err != nil {
		t.Fatalf("ListTagActivity after commit: %v", err)
	}
	if len(rows) != 1 || rows[0].Tag != "golang" || rows[0].Subject != "relay-1" {
		t.Fatalf("rows = %+v, want the committed relay-1/golang entry", rows)
	}
}
