package sql_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// TestWoTPeerStamps_MigratesLegacyRowsWithoutStamps seeds a database with
// the pre-slices wot_peers shape (no stamp/last_seen columns) and a row
// the old full-snapshot protocol wrote, then opens the store: the
// migration must add both clocks and stamp the legacy row received-at —
// the one honest date a stamp-less row has — so it ages and expires like
// everything else instead of resurrecting at full freshness (spec §7).
func TestWoTPeerStamps_MigratesLegacyRowsWithoutStamps(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "legacy.db")
	raw, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		t.Fatalf("open legacy db: %v", err)
	}
	if _, err := raw.Exec(`CREATE TABLE wot_peers (
 tag TEXT NOT NULL,
 sender_id TEXT NOT NULL,
 target_id TEXT NOT NULL,
 r REAL NOT NULL,
 w REAL NOT NULL,
 PRIMARY KEY (tag, sender_id, target_id)
)`); err != nil {
		t.Fatalf("create legacy table: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO wot_peers (tag, sender_id, target_id, r, w)
 VALUES ('go', 'alice', 'bob', 1.5, 0)`); err != nil {
		t.Fatalf("seed legacy row: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	store, err := sqlstore.NewStore(dbPath)
	if err != nil {
		t.Fatalf("NewStore on legacy db: %v", err)
	}
	defer store.Close()

	cells, err := store.WoT().LoadPeerCells(context.Background())
	if err != nil {
		t.Fatalf("LoadPeerCells: %v", err)
	}
	if len(cells) != 1 {
		t.Fatalf("legacy row count = %d, want 1: %+v", len(cells), cells)
	}
	cell := cells[0]
	if cell.Sender != "alice" || cell.Tag != "go" || cell.Target != "bob" {
		t.Fatalf("legacy row identity = %+v", cell)
	}
	if cell.Ev != (wot.Evidence{R: 1.5, W: 0}) {
		t.Fatalf("legacy row evidence = %+v", cell.Ev)
	}
	if cell.Stamp.IsZero() || cell.LastSeen.IsZero() {
		t.Fatalf("legacy row must carry received-at clocks, got stamp=%v last_seen=%v", cell.Stamp, cell.LastSeen)
	}
	if age := time.Since(cell.Stamp); age < 0 || age > time.Hour {
		t.Fatalf("legacy stamp should be the migration instant, got age %v", age)
	}
}

// TestWoTPeerStamps_UpsertArbitration pins the SQL half of the merge rule
// (the mirror of wot.MergePeerCells): last_seen is adopted unconditionally
// — the sender re-asserted the cell — while r/w/stamp move only on a
// strictly newer stamp, never on an equal-stamp-smaller-mass replay.
func TestWoTPeerStamps_UpsertArbitration(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	// Second-granularity storage: keep the test times whole seconds so
	// equality survives the round-trip.
	now := time.Now().UTC().Truncate(time.Second)

	cell := func(ev wot.Evidence, stamp time.Time) wot.PeerCell {
		return wot.PeerCell{Sender: "alice", Tag: "go", Target: "bob",
			Ev: ev, Stamp: stamp, LastSeen: now}
	}

	// Fresh testimony, then a stale-stamped hostile replay that must not
	// regress the value but must move last-heard.
	if err := store.WoT().SavePeerCells(ctx, "alice",
		[]wot.PeerCell{cell(wot.Evidence{R: 6, W: 0}, now)}); err != nil {
		t.Fatalf("save fresh: %v", err)
	}
	later := now.Add(time.Minute)
	if err := store.WoT().SavePeerCells(ctx, "alice",
		[]wot.PeerCell{cell(wot.Evidence{R: 0, W: 8}, now.Add(-24*time.Hour)),
			{Sender: "alice", Tag: "go", Target: "bob", Ev: wot.Evidence{R: 0, W: 0},
				Stamp: now, LastSeen: later}}); err != nil {
		t.Fatalf("save replay: %v", err)
	}
	cells, err := store.WoT().LoadPeerCells(ctx)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(cells) != 1 {
		t.Fatalf("cells = %+v", cells)
	}
	if cells[0].Ev != (wot.Evidence{R: 6, W: 0}) {
		t.Fatalf("stale replay regressed the value: %+v", cells[0].Ev)
	}
	if !cells[0].LastSeen.Equal(later) {
		t.Fatalf("stale replay must still move last-heard to %v, got %v", later, cells[0].LastSeen)
	}

	// A strictly newer stamp wins outright.
	newest := now.Add(2 * time.Minute)
	if err := store.WoT().SavePeerCells(ctx, "alice",
		[]wot.PeerCell{cell(wot.Evidence{R: 1, W: 3}, newest)}); err != nil {
		t.Fatalf("save newer: %v", err)
	}
	cells, err = store.WoT().LoadPeerCells(ctx)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if cells[0].Ev != (wot.Evidence{R: 1, W: 3}) || !cells[0].Stamp.Equal(newest) {
		t.Fatalf("newer stamp must win: %+v", cells[0])
	}
}
