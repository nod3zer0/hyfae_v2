//go:build js

package main

// The js tier's demo content source: the scenario replay, directly.
//
// The embedded artifact is the WORKER's staging job on this tier —
// hyfae_worker.js fetches hyfae_demo_seed.db.gz and writes it into
// OPFS before any Go code runs, which is the only way browser bytes
// reach the filesystem the sqlite VFS reads (the wasm runtime's
// syscall layer answers every fs op with ENOSYS, so shipped.go's
// os.Create/db write cannot exist here). The worker's staging has its
// own version gate and its own fallback; this function is what the
// fallback itself calls, and it seeds the genuine scenario the way
// every pre-artifact build did.
import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed"
)

func materializeOrSeed(ctx context.Context, slotDir, workDir string) (demoseed.Result, error) {
	return demoseed.Seed(ctx, demoseed.Options{SlotDir: slotDir, WorkDir: workDir})
}
