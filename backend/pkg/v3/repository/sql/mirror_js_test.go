//go:build js

package sql

import (
	"context"
	"testing"
)

// The mirror plane's contract under the js build constraints (the
// wasmtest tier's store slice; Node is the runner, per the Makefile's
// wasmtest note). The snapshot-name derivation and the in-memory live
// DSN the mapper produces are pure and hold here; the OPFS Backup/
// Restore round trip needs a browser (the VFS blocks on _opfs_init,
// which only a Worker provides) and is exercised by the app's e2e.
func TestMirrorSnapshotName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"file:hyfae_v3-3815db42.db?vfs=opfs", "hyfae_v3-3815db42.db-mirror"},
		{"file:hyfae_v3-3815db42.db", "hyfae_v3-3815db42.db-mirror"},
		{"file:hyfae_v3.db-journal?vfs=opfs", "hyfae_v3.db-mirror"},
		{"file:hyfae_v3.db-wal?vfs=opfs", "hyfae_v3.db-mirror"},
	}
	for _, c := range cases {
		got, err := mirrorSnapshotName(c.in)
		if err != nil {
			t.Fatalf("mirrorSnapshotName(%q): %v", c.in, err)
		}
		if got != c.want {
			t.Errorf("mirrorSnapshotName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if _, err := mirrorSnapshotName(":memory:"); err == nil {
		t.Error("mirrorSnapshotName(:memory:) should error: no OPFS database named")
	}
}

func TestMirrorDSNNeeded(t *testing.T) {
	if !mirrorDSNNeeded("file:hyfae_v3-abc.db?vfs=opfs") {
		t.Error("the OPFS DSN the worker passes must take the mirrored path")
	}
	if mirrorDSNNeeded("file::memory:") {
		t.Error("an in-memory DSN is process-local and must not mirror")
	}
	if mirrorDSNNeeded(":memory:") {
		t.Error("a bare :memory: must not mirror")
	}
}

func TestMirrorDSNCarriesPragmas(t *testing.T) {
	d := mirrorDSN("file:hyfae_v3-abc.db?vfs=opfs")
	for _, want := range []string{"file::memory:", "_pragma=", "foreign_keys", "busy_timeout"} {
		if !contains(d, want) {
			t.Errorf("mirrorDSN output %q lacks %q", d, want)
		}
	}
	if contains(d, "locking_mode") {
		t.Errorf("EXCLUSIVE is the OPFS file's constraint, not memory's: %q", d)
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

// TestMirrorNilPlaneNoOps pins the nil-plane contract the native twin
// mirrors: every store-level mirror entry point is safe on a store
// built without a plane (the plain NewStore path), on every tier.
func TestMirrorNilPlaneNoOps(t *testing.T) {
	s := &SQLStore{}
	if err := s.CheckpointMirror(context.Background()); err != nil {
		t.Errorf("CheckpointMirror on a nil plane must no-op, got %v", err)
	}
	if s.MirrorDue() {
		t.Error("a nil plane is never due")
	}
	s.mirror.markDirty() // must not panic
}

// TestLiveMemoryStoreHasNodesTable pins the search failure's shape
// (the 16:2x live run: "Search failed: sqlite3: SQL logic error: no
// such table: nodes" on a fresh wasm account): the js tier's boot
// sequence — the mirrored arm's restore, then finishStore's schema and
// ensure passes over the in-memory live database — must leave the
// nodes table present, and SearchNodes must run against it. Node lacks
// the opfs VFS (browser-only), so this probes the same finishStore
// sequence through the plain in-memory path; the schema exec is the
// code under test, not the VFS.
func TestLiveMemoryStoreHasNodesTable(t *testing.T) {
	st, err := NewStore(":memory:", WithLocalPubkey("probe"))
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	defer st.Close()
	var name string
	if err := st.pool.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='nodes'").Scan(&name); err != nil {
		t.Fatalf("nodes table missing after boot: %v", err)
	}
	if _, err := st.Nodes().Search(context.Background(), "gaming", 10); err != nil {
		t.Fatalf("SearchNodes against the live db: %v", err)
	}
}
