package sql_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestNotes_MediaLabelsRoundTripAndStaleReplay(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	const hash = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	for _, label := range []repository.MediaLabel{
		{SHA256: hash, LabelerPubkey: "bob", Namespace: "annotation", Value: "nsfw", Reason: "old", CreatedAt: 100},
		{SHA256: hash, LabelerPubkey: "bob", Namespace: "annotation", Value: "nsfw", Reason: "new", CreatedAt: 200},
		{SHA256: hash, LabelerPubkey: "bob", Namespace: "annotation", Value: "nsfw", Reason: "stale", CreatedAt: 50},
		{SHA256: hash, LabelerPubkey: "bob", Namespace: "ugc", Value: "spam", CreatedAt: 300},
		{SHA256: "other", LabelerPubkey: "bob", Namespace: "ugc", Value: "spam", CreatedAt: 400},
	} {
		if err := store.Notes().SaveMediaLabel(ctx, label); err != nil {
			t.Fatalf("SaveMediaLabel: %v", err)
		}
	}
	rows, err := store.Notes().ListMediaLabels(ctx, hash)
	if err != nil {
		t.Fatalf("ListMediaLabels: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %+v, want only the target hash's two values", rows)
	}
	if rows[0].Reason != "new" || rows[0].CreatedAt != 200 || rows[0].SHA256 != hash {
		t.Fatalf("stale replay replaced the newer media label: %+v", rows[0])
	}
	if rows[1].Value != "spam" {
		t.Fatalf("second independent label = %+v, want spam", rows[1])
	}
}

func TestNotes_ListMediaLabelsForHashesIsOneDeduplicatedBatch(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	const first = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	const second = "abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456789"
	for _, label := range []repository.MediaLabel{
		{SHA256: first, LabelerPubkey: "alice", Namespace: "ugc", Value: "spam", CreatedAt: 100},
		{SHA256: second, LabelerPubkey: "bob", Namespace: "annotation", Value: "suggest/go", CreatedAt: 200},
		{SHA256: second, LabelerPubkey: "carol", Namespace: "annotation", Value: "suggest/rust", CreatedAt: 300},
	} {
		if err := store.Notes().SaveMediaLabel(ctx, label); err != nil {
			t.Fatalf("SaveMediaLabel: %v", err)
		}
	}
	rows, err := store.Notes().ListMediaLabelsForHashes(ctx, []string{first, second, "missing", first})
	if err != nil {
		t.Fatalf("ListMediaLabelsForHashes: %v", err)
	}
	if len(rows) != 3 {
		t.Fatalf("batch rows = %+v, want all three labels without duplicates", rows)
	}
	if rows[0].SHA256 != first || rows[1].Value != "suggest/go" || rows[2].Value != "suggest/rust" {
		t.Fatalf("batch order/isolation = %+v", rows)
	}
	empty, err := store.Notes().ListMediaLabelsForHashes(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty batch = %+v, %v, want an empty successful read", empty, err)
	}
}
