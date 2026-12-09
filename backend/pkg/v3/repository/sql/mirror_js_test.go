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
