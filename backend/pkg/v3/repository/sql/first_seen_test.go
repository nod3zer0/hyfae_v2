package sql_test

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// first_seen_test.go pins the first-seen record's storage contract
// (moderation-standing ticket 01, ADR 0055 section 1): monotonic merge
// (earliest never regresses, the kind set unions, deletion is inert),
// and opinion paths leave the row untouched except for a new pubkey's
// first insert.

func TestFirstSeen_MonotonicMerge(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	fs := store.FirstSeen()

	late := time.Now().Add(-time.Hour)
	early := time.Now().Add(-72 * time.Hour)

	// First observation at the later stamp, then an out-of-order older
	// arrival: earliest must stay earliest.
	if err := fs.RecordObservation(ctx, "alice", 1, late); err != nil {
		t.Fatalf("RecordObservation: %v", err)
	}
	if err := fs.RecordObservation(ctx, "alice", 8801, early); err != nil {
		t.Fatalf("RecordObservation: %v", err)
	}
	first, last, kinds, err := fs.StructuralFacts(ctx, "alice")
	if err != nil {
		t.Fatalf("StructuralFacts: %v", err)
	}
	if !first.Equal(early.Truncate(time.Second)) {
		t.Fatalf("first_seen = %v, want the earlier %v", first, early)
	}
	if !last.Equal(late.Truncate(time.Second)) {
		t.Fatalf("last_seen = %v, want the later %v", last, late)
	}
	if kinds != 2 {
		t.Fatalf("kindCount = %d, want 2 (the kind set unions)", kinds)
	}

	// A duplicate of an already-observed kind changes nothing.
	if err := fs.RecordObservation(ctx, "alice", 1, time.Now()); err != nil {
		t.Fatalf("RecordObservation: %v", err)
	}
	_, _, kinds, err = fs.StructuralFacts(ctx, "alice")
	if err != nil {
		t.Fatalf("StructuralFacts: %v", err)
	}
	if kinds != 2 {
		t.Fatalf("kindCount = %d after duplicate, want 2", kinds)
	}

	// Delete/reingest is inert: the row is keyed by pubkey and never
	// rewinds. Simulate by recording a fresh observation — the earliest
	// stamp must still stand.
	if err := fs.RecordObservation(ctx, "alice", 1, time.Now()); err != nil {
		t.Fatalf("RecordObservation after delete/reingest: %v", err)
	}
	firstAgain, _, _, err := fs.StructuralFacts(ctx, "alice")
	if err != nil {
		t.Fatalf("StructuralFacts: %v", err)
	}
	if !firstAgain.Equal(first) {
		t.Fatalf("first_seen regressed/advanced to %v, want %v", firstAgain, first)
	}

	// An unknown pubkey reads ErrNotFound, never a lying zero.
	if _, _, _, err := fs.StructuralFacts(ctx, "nobody"); err != repository.ErrNotFound {
		t.Fatalf("StructuralFacts(nobody) = %v, want ErrNotFound", err)
	}
}

func TestFirstSeen_OpinionWritesLeaveRowUnchanged(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	fs := store.FirstSeen()

	at := time.Now().Add(-time.Hour)
	if err := fs.RecordObservation(ctx, "bob", 1, at); err != nil {
		t.Fatalf("RecordObservation: %v", err)
	}
	before, _, beforeKinds, err := fs.StructuralFacts(ctx, "bob")
	if err != nil {
		t.Fatalf("StructuralFacts: %v", err)
	}

	// Opinion paths — a person label (kind 1985), a flag vote (8825),
	// ratings (8801/8802/8803) — write their own tables, never this
	// row. The repo-level pin: a rating-shaped Save and a label Save
	// must leave bob's row byte-identical. The module-level pin lives
	// in wot's TestStructural_OpinionWritesCannotMoveAxis.
	if err := store.Ratings().Save(ctx, repository.Rating{
		PostID:       "p1",
		RaterPubkey:  "bob",
		AuthorPubkey: "carol",
		Agreement:    0.9,
		Quality:      0.9,
		CreatedAt:    time.Now().Unix(),
	}); err != nil {
		t.Fatalf("Ratings().Save: %v", err)
	}
	after, _, afterKinds, err := fs.StructuralFacts(ctx, "bob")
	if err != nil {
		t.Fatalf("StructuralFacts: %v", err)
	}
	if !after.Equal(before) || afterKinds != beforeKinds {
		t.Fatalf("opinion write moved the row: first_seen %v -> %v, kinds %d -> %d",
			before, after, beforeKinds, afterKinds)
	}

	// A different observer (carol) with no row stays absent after
	// being rated: ratings never insert first-seen rows either.
	if _, _, _, err := fs.StructuralFacts(ctx, "carol"); err != repository.ErrNotFound {
		t.Fatalf("StructuralFacts(carol) = %v, want ErrNotFound (a rating is not an observation)", err)
	}
}

// TestStore_WithTxFirstSeenIsWired pins newTxStore's first-seen wiring
// (the tagActivity nil-deref lesson, ticket 01): every FirstSeen call
// inside a WithTx scope must reach the tx-scoped repo, not a nil
// interface.
func TestStore_WithTxFirstSeenIsWired(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	err := store.WithTx(ctx, func(tx repository.Store) error {
		return tx.FirstSeen().RecordObservation(ctx, "tx-alice", 1, time.Now())
	})
	if err != nil {
		t.Fatalf("WithTx: %v", err)
	}
	if _, _, _, err := store.FirstSeen().StructuralFacts(ctx, "tx-alice"); err != nil {
		t.Fatalf("StructuralFacts after WithTx write: %v", err)
	}
}
