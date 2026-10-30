package swarm

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// TestSaveAttestation_StaleReplayCannotClobberNewer verifies the created_at guard
// on the attestation upsert (carried over verbatim from the legacy
// UpsertP2PReputation's ON CONFLICT ... WHERE clause): a replayed/out-of-order
// older attestation must not overwrite a newer one already recorded for the same
// (subject, attester) pair. This is the bug class fixed alongside
// wiki_article_head's guarded upsert.
//
// The pre-port version read the raw row back with db.SQL() to check the stored
// event_id too; the v3 store exports no raw pool and the repository read API
// only exposes the per-subject fold, so the assertions here are on what
// ListReputation reports — event replacement is covered transitively by the
// counters it writes alongside (both are SET in the same guarded clause).
func TestSaveAttestation_StaleReplayCannotClobberNewer(t *testing.T) {
	db, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()
	ctx := context.Background()

	if err := db.Nodes().Save(ctx, social.Node{Pubkey: "subject1"}); err != nil {
		t.Fatalf("save subject node: %v", err)
	}
	if err := db.Nodes().Save(ctx, social.Node{Pubkey: "attester1"}); err != nil {
		t.Fatalf("save attester node: %v", err)
	}

	if err := db.P2P().SaveAttestation(ctx, repository.P2PAttestation{
		SubjectPub:     "subject1",
		AttesterPub:    "attester1",
		BytesReceived:  1000,
		BlocksReceived: 10,
		EventID:        "newer-event",
		UpdatedAt:      500,
	}); err != nil {
		t.Fatalf("SaveAttestation (newer): %v", err)
	}

	// A stale replay with an older created_at and smaller counts arrives after.
	if err := db.P2P().SaveAttestation(ctx, repository.P2PAttestation{
		SubjectPub:     "subject1",
		AttesterPub:    "attester1",
		BytesReceived:  10,
		BlocksReceived: 1,
		EventID:        "stale-event",
		UpdatedAt:      100,
	}); err != nil {
		t.Fatalf("SaveAttestation (stale): %v", err)
	}

	reps, err := db.P2P().ListReputation(ctx, 100)
	if err != nil {
		t.Fatalf("ListReputation: %v", err)
	}
	if len(reps) != 1 || reps[0].NostrPub != "subject1" {
		t.Fatalf("expected one reputation row for subject1, got %+v", reps)
	}
	if reps[0].BytesServed != 1000 || reps[0].BlocksServed != 10 {
		t.Fatalf("stale replay clobbered the newer row: bytes=%d blocks=%d, want 1000/10",
			reps[0].BytesServed, reps[0].BlocksServed)
	}
}

// TestSaveAttestation_NewerReplacesOlder is the positive counterpart: a genuinely
// newer attestation must still update the row.
func TestSaveAttestation_NewerReplacesOlder(t *testing.T) {
	db, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer db.Close()
	ctx := context.Background()

	if err := db.Nodes().Save(ctx, social.Node{Pubkey: "subject1"}); err != nil {
		t.Fatalf("save subject node: %v", err)
	}
	if err := db.Nodes().Save(ctx, social.Node{Pubkey: "attester1"}); err != nil {
		t.Fatalf("save attester node: %v", err)
	}

	if err := db.P2P().SaveAttestation(ctx, repository.P2PAttestation{
		SubjectPub:  "subject1",
		AttesterPub: "attester1",
		EventID:     "first-event",
		UpdatedAt:   100,
	}); err != nil {
		t.Fatalf("SaveAttestation (first): %v", err)
	}

	if err := db.P2P().SaveAttestation(ctx, repository.P2PAttestation{
		SubjectPub:     "subject1",
		AttesterPub:    "attester1",
		BytesReceived:  2000,
		BlocksReceived: 20,
		EventID:        "second-event",
		UpdatedAt:      500,
	}); err != nil {
		t.Fatalf("SaveAttestation (second): %v", err)
	}

	reps, err := db.P2P().ListReputation(ctx, 100)
	if err != nil {
		t.Fatalf("ListReputation: %v", err)
	}
	if len(reps) != 1 || reps[0].NostrPub != "subject1" {
		t.Fatalf("expected one reputation row for subject1, got %+v", reps)
	}
	if reps[0].BytesServed != 2000 || reps[0].BlocksServed != 20 {
		t.Fatalf("newer attestation did not replace the older row: bytes=%d blocks=%d, want 2000/20",
			reps[0].BytesServed, reps[0].BlocksServed)
	}
	if reps[0].Attesters != 1 {
		t.Fatalf("expected 1 attester, got %d", reps[0].Attesters)
	}
}
