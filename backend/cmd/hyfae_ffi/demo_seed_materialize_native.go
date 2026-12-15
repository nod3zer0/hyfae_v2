//go:build !js

package main

// The native tier's demo content source: the embedded artifact first
// (shipped.Materialize — a gunzip and a handful of file writes, instant
// next to the replay), the genuine scenario replay as the fallback.
//
// Materialize must never boot a WRONG slot: it verifies the copied db's
// integrity, its born-purged marker, and that every media row's path
// actually materialized before it returns nil — any failure unwinds to
// the replay arm, the path every build shipped before the artifact
// existed, and the one a developer mid-scenario-edit rides whenever the
// embedded pair is stale (shipped.Stale) or the materialize failed.
//
// The returned Result is the counters contract (the response's shape);
// the materialize arm answers zero counters — nothing ran here, and
// the response is honest about that.
import (
	"context"
	"log"
	"path/filepath"

	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed"
	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed/shipped"
)

func materializeOrSeed(ctx context.Context, slotDir, workDir string) (demoseed.Result, error) {
	stale, err := shipped.Stale()
	if err == nil && !stale {
		// The media dir is the slot's own: the media plane resolves
		// blob paths as filepath.Join(dataDir, "media") where dataDir
		// is the booted account's slot — the same directory the db
		// lives in. Materialize writes both halves into the one slot.
		if key, err := shipped.Materialize(ctx, slotDir, filepath.Join(slotDir, "media")); err == nil {
			counters, cerr := shipped.Counters()
			if cerr != nil {
				log.Printf("hyfae: demo artifact counters unreadable (%v); the slot is seeded, the response reports none\n", cerr)
				counters = map[string]int{}
			}
			_ = key
			return demoseed.Result{Counters: counters}, nil
		} else {
			log.Printf("hyfae: demo artifact materialize failed (%v); seeding the scenario in-process\n", err)
		}
	} else if err != nil {
		log.Printf("hyfae: demo artifact unreadable (%v); seeding the scenario in-process\n", err)
	} else {
		log.Printf("hyfae: demo artifact is stale for this build; seeding the scenario in-process\n")
	}
	return demoseed.Seed(ctx, demoseed.Options{SlotDir: slotDir, WorkDir: workDir})
}
