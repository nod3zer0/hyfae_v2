package main

// The halves of the demo-seed seam both build tiers share
// (demo-account ticket 06): the public passphrase, the slot record's
// cached name, the response shape, the slot-collision policy, and the
// born-purged marker write. The per-tier files (demo_seed.go native,
// demo_seed_js.go browser) differ in where the accounts are listed
// from and which DSN the seeded store lives at — everything here is
// word-for-word what one tier computes for the other as well.

import (
	"context"
	"encoding/json"
	"fmt"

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

// demoSeedFail marshals the error-half answer; errors travel inside the
// JSON, never as a C failure or a thrown wasm exception.
func demoSeedFail(format string, args ...any) string {
	out, _ := json.Marshal(demoSeedResponse{Error: fmt.Sprintf(format, args...)})
	return string(out)
}

// markBornPurged writes the firehose-purge marker (engine.go's
// firehosePurgeFlag) into the freshly seeded store, so InitEngine's
// one-time cleanup skips it — the cleanup exists for databases the
// old kinds-only pump over-collected into, a condition a seeded store
// has never been in. The dsn is caller-computed because both sides of
// "where the store is" exist: a slot-dir join on native, the OPFS+
// vfs DSN on the js twin.
func markBornPurged(dsn string) error {
	db, err := sqlstore.NewStore(dsn)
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
