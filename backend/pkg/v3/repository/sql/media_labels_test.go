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
