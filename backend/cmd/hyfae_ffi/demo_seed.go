//go:build !js

package main

// hy_demo_seed: the one-tap showcase account (demo-account ticket 03).
// A free-standing function over a data dir, not an engine op, because
// the whole point is to run BEFORE any engine exists — the account
// picker's demo row seeds on first tap and then boots. Follows the
// hy_slots_json contract: never a C failure, always a JSON answer
// with the error inside it.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// demoSeedRequest is hy_demo_seed's request. DataDir is the account
// root (the same one hy_init and hy_slots_json take), and Force asks
// for a re-seed of an existing demo slot.
type demoSeedRequest struct {
	DataDir string `json:"dataDir"`
	Force   bool   `json:"force"`
}

// demoSeedJSON is the implementation behind the //export in main.go:
// seed the demo account into <dataDir>/<pubkey8>/, seal its envelope
// under the public passphrase, and write the slot record with mode
// "demo". Idempotent — a device that already holds the demo slot gets
// reseeded:false and no work, so a repeated tap on the picker row is
// a boot, not a re-run.
//
// Call it with no engine booted for this account: the seed writes the
// slot's database directly, and a live engine holding the same sqlite
// file would be reading a store that is being rewritten under it.
func demoSeedJSON(requestJSON string) string {
	fail := demoSeedFail

	var req demoSeedRequest
	if err := json.Unmarshal([]byte(requestJSON), &req); err != nil {
		return fail("hyfae: cannot parse the demo seed request: %v", err)
	}
	if req.DataDir == "" {
		return fail("hyfae: the demo seed needs a dataDir")
	}

	id, err := identity.RestoreMnemonic(demoseed.DemoMnemonic())
	if err != nil {
		// A pinned mnemonic failing to restore is a bug in the fixture,
		// not a condition the caller can act on.
		return fail("hyfae: the demo identity cannot be restored: %v", err)
	}
	pubkey := id.Signer.Pubkey()
	p8 := slotKey(pubkey)
	store := newFileKeyStore(req.DataDir).(*fileKeyStore)
	slotDir := store.slotDir(p8)

	slots, err := store.Slots()
	if err != nil {
		return fail("hyfae: cannot read the stored accounts: %v", err)
	}
	existing, err := findSlot(slots, pubkey, p8)
	if err != nil {
		return fail("hyfae: %v", err)
	}
	hadDemoSlot := false
	if existing != nil {
		if existing.Mode != SlotModeDemo {
			// The demo identity sealed as somebody's real account, or a
			// prefix collision with a different key: either way this is
			// device state the demo must never touch, and force does
			// not override the refusal — the force-delete guard below is
			// the same rule seen from the other side.
			return fail("hyfae: slot %s already holds a %s account; the demo will not touch it", p8, existing.Mode)
		}
		if !req.Force {
			out, _ := json.Marshal(demoSeedResponse{Ok: true, Pubkey: pubkey, Pubkey8: p8, Reseeded: false})
			return string(out)
		}
		hadDemoSlot = true
		// The only directory force may delete, and only after the
		// checks above proved it is the demo's own slot.
		if err := os.RemoveAll(slotDir); err != nil {
			return fail("hyfae: cannot remove the old demo slot: %v", err)
		}
	}

	if err := os.MkdirAll(slotDir, 0o700); err != nil {
		return fail("hyfae: cannot create the demo slot: %v", err)
	}
	workDir := filepath.Join(slotDir, "seed-work")
	res, err := demoseed.Seed(context.Background(), demoseed.Options{
		SlotDir: slotDir,
		WorkDir: workDir,
	})
	if err != nil {
		return fail("hyfae: seeding the demo account failed: %v", err)
	}
	// The scripted personas' stores are seed-scratch, not account
	// state; the slot keeps only what the booted engine reads.
	os.RemoveAll(workDir)

	// The seeded store must be born already-purged: InitEngine's
	// one-time firehose cleanup deletes kind:1 notes from authors the
	// node neither is nor follows, and the demo follows only art and
	// fay — cay's, dee's, and gus's posts would be eaten on the first
	// boot. The seed ran over a fake wire, so nothing was ever
	// firehose-ingested: writing the marker claims the cleanup's
	// postcondition without running it. A forced re-seed recreates the
	// slot directory, and this marker with it.
	if err := markBornPurged(filepath.Join(slotDir, "hyfae_v3.db")); err != nil {
		return fail("hyfae: cannot mark the seeded store: %v", err)
	}

	sealed, err := sealedkey.Seal(demoseed.DemoMnemonic(), demoPassphrase)
	if err != nil {
		return fail("hyfae: cannot seal the demo key: %v", err)
	}
	if err := store.Persist(Slot{
		Pubkey8:     p8,
		Pubkey:      pubkey,
		Mode:        SlotModeDemo,
		DisplayName: demoDisplayName,
	}, sealed); err != nil {
		return fail("hyfae: cannot store the demo key: %v", err)
	}

	out, _ := json.Marshal(demoSeedResponse{
		Ok:       true,
		Pubkey:   pubkey,
		Pubkey8:  p8,
		Reseeded: hadDemoSlot,
		Counters: res.Counters,
	})
	return string(out)
}
