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
	"fmt"
	"os"
	"path/filepath"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// demoPassphrase is the passphrase every demo slot is sealed under.
// It is a PUBLIC CONSTANT, deliberately: the demo identity's mnemonic
// ships in the repository (pkg/v3/demoseed's cast), the account signs
// nothing of value, and all of its content is a scripted fixture — so
// there is no secret to protect, while a per-device random secret
// could not be re-derived after the envelope is lost and would lock
// the demo out of the one account that must never be hard to reopen.
// The ≥8-char rule sealedkey enforces is the only constraint this
// string satisfies on purpose.
const demoPassphrase = "demo-mushroom-grove"

// demoDisplayName is the slot record's cached name — what the locked
// picker shows for the seeded account before anything is unlocked.
const demoDisplayName = "Demo Explorer"

// demoSeedRequest is hy_demo_seed's request. DataDir is the account
// root (the same one hy_init and hy_slots_json take), and Force asks
// for a re-seed of an existing demo slot.
type demoSeedRequest struct {
	DataDir string `json:"dataDir"`
	Force   bool   `json:"force"`
}

// demoSeedResponse is the success shape; errors come back as
// {"error": "..."} with Ok false, the slotsJSON precedent.
type demoSeedResponse struct {
	Ok       bool           `json:"ok"`
	Pubkey   string         `json:"pubkey,omitempty"`
	Pubkey8  string         `json:"pubkey8,omitempty"`
	Reseeded bool           `json:"reseeded"`
	Counters map[string]int `json:"counters,omitempty"`
	Error    string         `json:"error,omitempty"`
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
	fail := func(format string, args ...any) string {
		out, _ := json.Marshal(demoSeedResponse{Error: fmt.Sprintf(format, args...)})
		return string(out)
	}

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
	if err := markBornPurged(slotDir); err != nil {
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

// markBornPurged writes the firehose-purge marker (engine.go's
// firehosePurgeFlag) into the freshly seeded store, so InitEngine's
// one-time cleanup skips it — the cleanup exists for databases the
// old kinds-only pump over-collected into, a condition a seeded store
// has never been in.
func markBornPurged(slotDir string) error {
	db, err := sqlstore.NewStore(filepath.Join(slotDir, "hyfae_v3.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	return db.Settings().Save(context.Background(), firehosePurgeFlag, "done")
}

// findSlot locates the slot the demo identity would occupy, with the
// collision refusals resolveAccount would give: a slot with the demo's
// full pubkey is that account, a slot with only its eight-char key is
// a different key squatting the directory name, and neither may be
// merged.
func findSlot(slots []Slot, pubkey, p8 string) (*Slot, error) {
	for i := range slots {
		switch {
		case slots[i].Pubkey == pubkey:
			return &slots[i], nil
		case slots[i].Pubkey8 == p8:
			return nil, fmt.Errorf("slot %s is taken by a different account; the demo will not touch it", p8)
		}
	}
	return nil, nil
}
