//go:build !js

package sql

import (
	"context"
	"fmt"
)

// mirrorPlane is the js tier's snapshot plane (mirror_js.go). Native
// builds never carry one: the store's WAL multi-connection pool is the
// whole durability story, so the field stays nil and every mirror
// touchpoint no-ops. Kept as a named type rather than a build-tagged
// struct field so store.go's single declaration compiles on both tiers.
type mirrorPlane struct{}

// mirrorDSNNeeded reports whether this DSN should take the mirrored
// path. Always false natively: the OPFS DSN shape cannot occur here,
// and the plain path (sharedMemoryDSN + multiConnDsn + finishStore) is
// the whole story.
func mirrorDSNNeeded(dsn string) bool { return false }

// newMirroredStore is unreachable natively (mirrorDSNNeeded gates it);
// it exists so the branch compiles on both tiers without a second
// call-site build tag.
func newMirroredStore(_ string, _ ...StoreOption) (*SQLStore, error) {
	return nil, fmt.Errorf("mirror: not supported on this platform")
}

// checkpointNow is the engine's durability beat; native has no mirror,
// so it is always a no-op.
// CheckpointMirror no-ops natively — WAL is the whole durability story.
func (s *SQLStore) CheckpointMirror(_ context.Context) error { return nil }

// CheckpointMirrorIdle no-ops natively for the same WAL reason.
func (s *SQLStore) CheckpointMirrorIdle(_ context.Context) error { return nil }

// MirrorDue reports whether a checkpoint is owed; always false
// natively (no plane exists). Exported as CheckpointMirror's
// beat-gate twin, across the same package boundary.
func (s *SQLStore) MirrorDue() bool { return false }
