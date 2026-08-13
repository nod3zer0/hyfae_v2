package swarm

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// TestUpsertP2PReputation_StaleReplayCannotClobberNewer verifies the created_at guard
// on UpsertP2PReputation: a replayed/out-of-order older attestation must not overwrite
// a newer one already recorded for the same (subject, attester) pair. This is the
// bug class fixed alongside wiki_article_head's guarded upsert (see core.sql's comment
// on UpsertP2PReputation).
func TestUpsertP2PReputation_StaleReplayCannotClobberNewer(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	ctx := context.Background()

	if err := db.Q.InsertNode(ctx, "subject1"); err != nil {
		t.Fatalf("InsertNode subject: %v", err)
	}
	if err := db.Q.InsertNode(ctx, "attester1"); err != nil {
		t.Fatalf("InsertNode attester: %v", err)
	}

	if err := db.Q.UpsertP2PReputation(ctx, dbgen.UpsertP2PReputationParams{
		SubjectPub:     "subject1",
		AttesterPub:    "attester1",
		BytesReceived:  1000,
		BlocksReceived: 10,
		EventID:        "newer-event",
		UpdatedAt:      500,
	}); err != nil {
		t.Fatalf("UpsertP2PReputation (newer): %v", err)
	}

	// A stale replay with an older created_at and smaller counts arrives after.
	if err := db.Q.UpsertP2PReputation(ctx, dbgen.UpsertP2PReputationParams{
		SubjectPub:     "subject1",
		AttesterPub:    "attester1",
		BytesReceived:  10,
		BlocksReceived: 1,
		EventID:        "stale-event",
		UpdatedAt:      100,
	}); err != nil {
		t.Fatalf("UpsertP2PReputation (stale): %v", err)
	}

	var bytesReceived, blocksReceived int64
	var eventID string
	row := db.SQL().QueryRow(
		"SELECT bytes_received, blocks_received, event_id FROM p2p_reputation WHERE subject_pub = ? AND attester_pub = ?",
		"subject1", "attester1",
	)
	if err := row.Scan(&bytesReceived, &blocksReceived, &eventID); err != nil {
		t.Fatalf("scan: %v", err)
	}

	if eventID != "newer-event" || bytesReceived != 1000 || blocksReceived != 10 {
		t.Fatalf("stale replay clobbered the newer row: event_id=%q bytes=%d blocks=%d, want newer-event/1000/10",
			eventID, bytesReceived, blocksReceived)
	}
}

// TestUpsertP2PReputation_NewerReplacesOlder is the positive counterpart: a genuinely
// newer attestation must still update the row.
func TestUpsertP2PReputation_NewerReplacesOlder(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer db.Close()
	ctx := context.Background()

	if err := db.Q.InsertNode(ctx, "subject1"); err != nil {
		t.Fatalf("InsertNode subject: %v", err)
	}
	if err := db.Q.InsertNode(ctx, "attester1"); err != nil {
		t.Fatalf("InsertNode attester: %v", err)
	}

	if err := db.Q.UpsertP2PReputation(ctx, dbgen.UpsertP2PReputationParams{
		SubjectPub:  "subject1",
		AttesterPub: "attester1",
		EventID:     "first-event",
		UpdatedAt:   100,
	}); err != nil {
		t.Fatalf("UpsertP2PReputation (first): %v", err)
	}

	if err := db.Q.UpsertP2PReputation(ctx, dbgen.UpsertP2PReputationParams{
		SubjectPub:     "subject1",
		AttesterPub:    "attester1",
		BytesReceived:  2000,
		BlocksReceived: 20,
		EventID:        "second-event",
		UpdatedAt:      500,
	}); err != nil {
		t.Fatalf("UpsertP2PReputation (second): %v", err)
	}

	var eventID string
	row := db.SQL().QueryRow(
		"SELECT event_id FROM p2p_reputation WHERE subject_pub = ? AND attester_pub = ?",
		"subject1", "attester1",
	)
	if err := row.Scan(&eventID); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if eventID != "second-event" {
		t.Fatalf("event_id = %q, want second-event", eventID)
	}
}
