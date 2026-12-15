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
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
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

// demoSeedVersion stamps the showcase content's shape (demoseed's
// SeedVersion — this file and the ship tool both stamp it). Bump it
// when the scenario changes in a way an old slot cannot grow into
// (removed modules, retired content): a slot whose marker is missing
// or old is rewritten on the next tap of the picker row.
const demoSeedVersion = demoseed.SeedVersion

// demoSeedCurrent reads the slot's seed marker: true when the slot was
// written by this seed version.
func demoSeedCurrent(slotDir string) bool {
	raw, err := os.ReadFile(filepath.Join(slotDir, demoseed.SeedMarkerName))
	return err == nil && strings.TrimSpace(string(raw)) == fmt.Sprint(demoSeedVersion)
}

// emptyNativePartialSlot distinguishes an unkeyed directory left by an
// interrupted seed from an actual account. A record or an envelope is always
// enough to refuse: even when corrupt or incomplete, it is evidence of an
// intentional slot and the demo must not delete it. Only a directory with
// neither may be reclaimed; its seed database/scratch files belong to no
// unlockable account.
func emptyNativePartialSlot(store *fileKeyStore, p8 string) (bool, error) {
	if _, err := store.readRecord(p8); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	if _, err := os.Stat(store.envelopePath(p8)); err == nil {
		// Presence, not non-empty contents: an interrupted or corrupt write
		// may leave a zero-byte envelope, and deleting it would still erase
		// the user's only key rather than an anonymous seed scratch file.
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return true, nil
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
func demoSeedJSON(requestJSON string) (result string) {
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

	cleanupPartial := false
	seedFinished := false
	defer func() {
		if !cleanupPartial || seedFinished {
			return
		}
		if err := os.RemoveAll(slotDir); err != nil {
			result = fail("hyfae: cannot clean the partial demo slot: %v (before cleanup: %s)", err, result)
		}
	}()

	slots, err := store.Slots()
	if err != nil {
		return fail("hyfae: cannot read the stored accounts: %v", err)
	}
	existing, err := findSlot(slots, pubkey, p8)
	if err != nil {
		recoverable, recoveryErr := emptyNativePartialSlot(store, p8)
		if recoveryErr != nil {
			return fail("hyfae: cannot inspect the partial demo slot: %v", recoveryErr)
		}
		if !recoverable {
			return fail("hyfae: %v", err)
		}
		// findSlot conservatively calls every unknown directory another
		// account. The native inspection above has now proved this one has
		// neither a slot record nor an envelope, so reclaiming it cannot
		// delete an identity the user could unlock.
		existing = nil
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
		if !req.Force && demoSeedCurrent(slotDir) {
			out, _ := json.Marshal(demoSeedResponse{Ok: true, Pubkey: pubkey, Pubkey8: p8, Reseeded: false})
			return string(out)
		}
		hadDemoSlot = true
		// The only directory force may delete, and only after the
		// checks above proved it is the demo's own slot. A stale seed
		// (a demo written by an older build — its showcase content no
		// longer matches what this build would seed) re-seeds the same
		// way: the slot is wholly the seeder's product, so nothing user-
		// made is lost by rewriting it.
		if err := os.RemoveAll(slotDir); err != nil {
			return fail("hyfae: cannot remove the old demo slot: %v", err)
		}
	}

	// From here on the attempt owns only a new demo slot or a forced
	// re-seed of a proven demo slot. Never arm cleanup before those checks.
	cleanupPartial = true
	if err := os.MkdirAll(slotDir, 0o700); err != nil {
		return fail("hyfae: cannot create the demo slot: %v", err)
	}
	workDir := filepath.Join(slotDir, "seed-work")
	// The seed's own media puts stage through blobfile, whose ""
	// directory resolves to whatever SetTempBase last registered —
	// InitEngine pins it to the booted account's tmp, and a forced
	// re-seed of THIS slot has just removed that directory (the slot
	// path is the same string, but the tmp subdir is not recreated).
	// Pointing the seam at the seed's own work dir makes the staging
	// self-contained; the next InitEngine re-pins it on boot.
	blobfile.SetTempBase(workDir)
	// The shipped artifact first (shipped.Materialize): the scenario
	// replayed once on the build machine and embedded in this binary —
	// a materialize is a gunzip and a handful of file writes, instant
	// next to the minutes-class replay. The artifact's own seed-version
	// stamp IS this build's (the check test refuses a stale pair), so
	// the slot this writes is current by construction. The full seeder
	// stays the fallback: an artifact that fails to materialize or
	// fails its own integrity verification falls through to the
	// genuine replay, the path every build shipped before this one.
	res, err := materializeOrSeed(context.Background(), slotDir, workDir)
	if err != nil {
		return fail("hyfae: seeding the demo account failed: %v", err)
	}
	// The scripted personas' stores are seed-scratch, not account
	// state; the slot keeps only what the booted engine reads. (The
	// materialize path never created one; RemoveAll of an absent dir
	// is a no-op.)
	os.RemoveAll(workDir)

	// The born-purged marker and the seed stamp are already inside the
	// artifact (the ship tool wrote them); materializeOrSeed's seed arm
	// wrote them the old way. Re-stamping both is idempotent and keeps
	// one code path owning the slot's final shape regardless of which
	// arm ran.
	if err := markBornPurged(filepath.Join(slotDir, "hyfae_v3.db")); err != nil {
		return fail("hyfae: cannot mark the seeded store: %v", err)
	}
	// Stamp the seed version so the next build with a reshaped scenario
	// can recognize this slot as stale and rewrite it on tap.
	if err := os.WriteFile(
		filepath.Join(slotDir, demoseed.SeedMarkerName),
		[]byte(fmt.Sprint(demoSeedVersion)), 0o600,
	); err != nil {
		return fail("hyfae: cannot stamp the demo seed: %v", err)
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
	seedFinished = true
	return string(out)
}
