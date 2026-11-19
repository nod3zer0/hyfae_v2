package sql

import (
	"context"
	"testing"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func participationStore(t *testing.T) *SQLStore {
	t.Helper()
	s, err := NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestParticipation_BucketsAccumulateAndReadWindows (relays-as-trackers
// ticket 05): the ledger's write path is an upsert-add into the UTC day
// bucket, and the read is a day-bounded window. Two events in the same
// bucket sum; a different day lands in a different row; a window read
// sees only what its edge admits.
func TestParticipation_BucketsAccumulateAndReadWindows(t *testing.T) {
	store := participationStore(t)
	ctx := context.Background()
	ledger := store.Participation()

	today := repository.ParticipationDay(time.Now())
	yesterday := repository.ParticipationDay(time.Now().Add(-24 * time.Hour))
	lastWeek := repository.ParticipationDay(time.Now().Add(-8 * 24 * time.Hour))

	write := func(day string, items int64, bytes int64) {
		if err := ledger.Record(ctx, repository.ParticipationEntry{
			Peer: "alice", Direction: "out", Plane: "event",
			Day: day, Items: items, Bytes: bytes,
		}); err != nil {
			t.Fatalf("record: %v", err)
		}
	}
	write(today, 10, 4096)
	write(today, 5, 0)
	write(yesterday, 7, 0)
	write(lastWeek, 100, 0)

	rows, err := ledger.Rows(ctx, time.Now().Add(-3*24*time.Hour))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("window rows = %d, want 2 (today + yesterday; last week excluded)", len(rows))
	}
	for _, row := range rows {
		if row.Day != today && row.Day != yesterday {
			t.Fatalf("unexpected day %q in window", row.Day)
		}
		if row.Day == today && (row.Items != 15 || row.Bytes != 4096) {
			t.Fatalf("today bucket = %d items/%d bytes, want 15/4096", row.Items, row.Bytes)
		}
	}

	// The 7d window sees yesterday's bucket, not last week's.
	rows, err = ledger.Rows(ctx, time.Now().Add(-7*24*time.Hour))
	if err != nil {
		t.Fatalf("rows week: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("week rows = %d, want 2", len(rows))
	}
}

// TestParticipation_RetentionPrunesPastTheWindow: the retention bound
// drops buckets older than the 30-day span — the write path applies it,
// so a record that lands after old buckets exists is what prunes them.
func TestParticipation_RetentionPrunesPastTheWindow(t *testing.T) {
	store := participationStore(t)
	ctx := context.Background()
	ledger := store.Participation()

	stale := repository.ParticipationDay(time.Now().Add(-45 * 24 * time.Hour))
	fresh := repository.ParticipationDay(time.Now())
	for _, day := range []string{stale, fresh} {
		if err := ledger.Record(ctx, repository.ParticipationEntry{
			Peer: "alice", Direction: "in", Plane: "blob", Day: day, Bytes: 64 << 10,
		}); err != nil {
			t.Fatalf("record: %v", err)
		}
	}

	rows, err := ledger.Rows(ctx, time.Time{})
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	if len(rows) != 1 || rows[0].Day != fresh {
		t.Fatalf("retention kept %d rows, want only the fresh bucket", len(rows))
	}
}

// TestParticipation_PeerCapEvictsLeastRecentlyActive: the Sybil bound.
// More distinct peers than the cap fit only by evicting — a flood of
// fabricated peers grows the table up to the cap, never past it. The
// eviction order is deterministic (recency, peer name breaking
// same-second ties), which is why the test asserts the bound rather than
// one row's survival: with second-granularity stamps every first-contact
// peer in a burst ties, and which of them leaves first is the scan's
// order, not the flood's.
func TestParticipation_PeerCapEvictsLeastRecentlyActive(t *testing.T) {
	store := participationStore(t)
	ctx := context.Background()
	ledger := store.Participation()

	today := repository.ParticipationDay(time.Now())
	for i := 0; i < repository.ParticipationPeerCap+7; i++ {
		peer := "sybil-" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + string(rune('a'+i/(26*26)))
		if err := ledger.Record(ctx, repository.ParticipationEntry{
			Peer: peer, Direction: "out", Plane: "event", Day: today, Items: 1,
		}); err != nil {
			t.Fatalf("record: %v", err)
		}
	}

	rows, err := ledger.Rows(ctx, time.Time{})
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		seen[row.Peer] = true
	}
	if len(seen) > repository.ParticipationPeerCap {
		t.Fatalf("distinct peers = %d, want at most the cap %d", len(seen), repository.ParticipationPeerCap)
	}
	if len(seen) == 0 {
		t.Fatal("the cap evicted everything, not just the excess")
	}
}

// TestParticipation_RestartPreservesAggregates: the ledger is durable
// per-account state — a reopen sees the same buckets the previous session
// wrote, which is what makes the 24h/7d/30d windows survive a restart.
func TestParticipation_RestartPreservesAggregates(t *testing.T) {
	dir := t.TempDir()
	dsn := dir + "/participation.db"

	today := repository.ParticipationDay(time.Now())
	s1, err := NewStore(dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := s1.Participation().Record(context.Background(), repository.ParticipationEntry{
		Peer: "alice", Direction: "out", Plane: "event", Day: today, Items: 12, Bytes: 8192,
	}); err != nil {
		t.Fatalf("record: %v", err)
	}
	if err := s1.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}

	s2, err := NewStore(dsn)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = s2.Close() }()
	rows, err := s2.Participation().Rows(context.Background(), time.Time{})
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	if len(rows) != 1 || rows[0].Items != 12 || rows[0].Bytes != 8192 {
		t.Fatalf("reopened ledger = %+v, want the pre-restart bucket intact", rows)
	}
}
