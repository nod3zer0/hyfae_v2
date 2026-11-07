package sql_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestNotes_ListLabelsForPostsBatchesAndDeduplicatesTargets(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	for _, label := range []repository.PostLabel{
		{PostID: "first", LabelerPubkey: "alice", Namespace: "annotation", Value: "tag/go", CreatedAt: 10},
		{PostID: "second", LabelerPubkey: "bob", Namespace: "annotation", Value: "tag/rust", CreatedAt: 20},
		{PostID: "first", LabelerPubkey: "carol", Namespace: "ugc", Value: "spam", CreatedAt: 30},
		{PostID: "other", LabelerPubkey: "dave", Namespace: "annotation", Value: "tag/other", CreatedAt: 40},
	} {
		if err := store.Notes().SaveLabel(ctx, label); err != nil {
			t.Fatalf("SaveLabel: %v", err)
		}
	}
	rows, err := store.Notes().ListLabelsForPosts(ctx, []string{"first", "second", "missing", "first"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0].Value != "tag/go" || rows[1].Value != "tag/rust" || rows[2].Value != "spam" {
		t.Fatalf("batched labels = %+v, want three distinct targets in insertion order", rows)
	}
	empty, err := store.Notes().ListLabelsForPosts(ctx, nil)
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatalf("empty batch = %#v, %v; want a non-nil empty result", empty, err)
	}
}
