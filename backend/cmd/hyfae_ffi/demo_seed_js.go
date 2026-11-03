//go:build js

package main

// The browser tier's demo seed (demo-account ticket 06): the native
// hy_demo_seed split in two, because the wasm build has no filesystem
// for the seeder to write freely and the OPFS handles for the seeded
// store must be pre-opened between two synchronous Go calls — the same
// shape hy_prepare_account and hy_init already run as one boot.
//
//   - hy_demo_seed_prepare: the account half. A pin falls out of a
//     mnemonic (pure CPU, no store), the slots the bridge read out of
//     IndexedDB get the same collision refusals demo_seed.go applies to
//     the slot directories, and the demo key is sealed under the public
//     passphrase. The envelope packet travels in the answer directly —
//     the worker hands it to the bridge, which is the storage owner.
//   - hy_demo_seed_run: the store half. Runs AFTER the worker opened
//     the OPFS sync access handles for the demo's database and called
//     _opfs_init — never before, because the VFS blocks its Open on the
//     initReady channel and a blocked-Open inside this call would
//     deadlock the single JS thread. Assigns pkg/v3/demoseed's js store
//     seams, seeds through the real engines on the fake wire, and marks
//     the store born-purged, all word-for-word the native call's job.
//
// Both follow the hy_slots_json contract: never a thrown exception the
// caller must catch, always a JSON answer with the error inside it.

import (
	"context"
	"encoding/json"
	"path/filepath"
	"syscall/js"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// demoSeedPrepareRequest is hy_demo_seed_prepare's request: the account
// list the bridge read from IndexedDB (public halves only — the demo
// policy never needs an envelope), and the force flag the reset path
// sends. No dataDir: this tier's picker lives outside the engine, and
// the only "directory" the seeded store has is the OPFS file the
// pubkey8 names.
type demoSeedPrepareRequest struct {
	Force bool   `json:"force"`
	Slots []Slot `json:"slots"`
}

// demoSeedPrepareResponse extends the shared response shape with the
// sealed packet the bridge must persist — on web the engine cannot
// write IndexedDB itself (identity_js.go's rule).
type demoSeedPrepareResponse struct {
	demoSeedResponse
	// Packet is the slot record JSON ({"pubkey8","pubkey","mode",
	// "sealedKey"}) the bridge writes when this call says ok and work
	// followed. Null when the idempotent answer seeded nothing — the
	// record for that account is already the device's own.
	Packet string `json:"packet,omitempty"`
}

// demoSeedPrepareJSON is the engine side of stage one: name the account,
// judge the collision policy, and seal the envelope. It touches no
// database, so it is safe to call before any OPFS handle exists.
func demoSeedPrepareJSON(requestJSON string) string {
	var req demoSeedPrepareRequest
	if err := json.Unmarshal([]byte(requestJSON), &req); err != nil {
		return demoSeedFail("hyfae: cannot parse the demo seed request: %v", err)
	}

	id, err := identity.RestoreMnemonic(demoseed.DemoMnemonic())
	if err != nil {
		// A pinned mnemonic failing to restore is a bug in the fixture,
		// not a condition the caller can act on.
		return demoSeedFail("hyfae: the demo identity cannot be restored: %v", err)
	}
	pubkey := id.Signer.Pubkey()
	p8 := slotKey(pubkey)

	existing, err := findSlot(req.Slots, pubkey, p8)
	if err != nil {
		return demoSeedFail("hyfae: %v", err)
	}
	reseeded := false
	if existing != nil {
		if existing.Mode != SlotModeDemo {
			// The demo identity sealed as somebody's real account, or a
			// prefix collision with a different key: either way this is
			// device state the demo must never touch, and force does not
			// override the refusal.
			return demoSeedFail("hyfae: slot %s already holds a %s account; the demo will not touch it", p8, existing.Mode)
		}
		if !req.Force {
			// Idempotent: a repeated tap on the picker row is a boot,
			// not a re-run. No packet — no record changed.
			out, _ := json.Marshal(demoSeedPrepareResponse{
				demoSeedResponse: demoSeedResponse{Ok: true, Pubkey: pubkey, Pubkey8: p8},
			})
			return string(out)
		}
		reseeded = true
	}

	sealed, err := sealedkey.Seal(demoseed.DemoMnemonic(), demoPassphrase)
	if err != nil {
		return demoSeedFail("hyfae: cannot seal the demo key: %v", err)
	}
	// The packet carries the cached display name too: the bridge spreads
	// it into the IndexedDB record verbatim, and the name's single owner
	// staying Go-side keeps the two pickers' records identical on every
	// tier.
	packet, err := json.Marshal(map[string]string{
		"pubkey8": p8, "pubkey": pubkey,
		"mode": SlotModeDemo, "sealedKey": sealed,
		"displayName": demoDisplayName,
	})
	if err != nil {
		return demoSeedFail("hyfae: cannot build the demo slot record: %v", err)
	}
	out, _ := json.Marshal(demoSeedPrepareResponse{
		demoSeedResponse: demoSeedResponse{Ok: true, Pubkey: pubkey, Pubkey8: p8, Reseeded: reseeded},
		Packet:           string(packet),
	})
	return string(out)
}

// demoDSN is the OPFS address of the seeded store — the bare filename
// the worker's dbNameFor computes, behind the vfs param the bridge's
// own boot path uses.
func demoDSN(pubkey8 string) string {
	return "file:hyfae_v3-" + pubkey8 + ".db?vfs=opfs"
}

// demoSeedRunJSON is the engine side of stage two: the seed itself.
// The request carries only the pubkey8 stage one already resolved; the
// OPFS handles for its file were opened and registered by the worker
// between the two calls.
func demoSeedRunJSON(requestJSON string) string {
	var req struct {
		Pubkey8 string `json:"pubkey8"`
	}
	if err := json.Unmarshal([]byte(requestJSON), &req); err != nil {
		return demoSeedFail("hyfae: cannot parse the demo seed run request: %v", err)
	}
	if req.Pubkey8 == "" {
		return demoSeedFail("hyfae: the demo seed run needs a pubkey8")
	}

	demoDir := filepath.Join("/opfs", req.Pubkey8)
	workDir := filepath.Join("/opfs", req.Pubkey8+"-seed-work")
	// The js store seams (world.go): the demo persona's DSN is the OPFS
	// file the boot will open, the scripted personas get private
	// in-memory stores — each pool holds one connection, so each gets
	// its own database from the identical URI — and the mkdir is a
	// no-op, because browser wasm has no filesystem to make one in.
	demoseed.StoreSeams(func(dir string) string {
		if dir == demoDir {
			return demoDSN(req.Pubkey8)
		}
		return "file::memory:"
	}, func(string) error { return nil })
	defer demoseed.RestoreStoreSeams()

	res, err := demoseed.Seed(context.Background(), demoseed.Options{
		SlotDir: demoDir,
		WorkDir: workDir,
	})
	if err != nil {
		return demoSeedFail("hyfae: seeding the demo account failed: %v", err)
	}

	// The seeded store must be born already-purged: InitEngine's
	// one-time firehose cleanup would eat the scripted strangers' posts
	// on the first boot. Same marker the native tier writes, at the DSN
	// this tier answers by.
	if err := markBornPurged(demoDSN(req.Pubkey8)); err != nil {
		return demoSeedFail("hyfae: cannot mark the seeded store: %v", err)
	}

	out, _ := json.Marshal(demoSeedResponse{
		Ok: true, Pubkey: res.Pubkey, Pubkey8: req.Pubkey8, Reseeded: true,
		Counters: res.Counters,
	})
	return string(out)
}

func init() {
	// Registered beside main_js.go's exports: same module, same realm,
	// and the worker calls both names. Absent on a stale hyfae.wasm,
	// which is exactly what the worker's typeof check answers for.
	global := js.Global()
	global.Set("hy_demo_seed_prepare", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			return demoSeedFail("hyfae: the demo seed prepare call takes a request")
		}
		return demoSeedPrepareJSON(args[0].String())
	}))
	global.Set("hy_demo_seed_run", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 {
			return demoSeedFail("hyfae: the demo seed run call takes a request")
		}
		return demoSeedRunJSON(args[0].String())
	}))
}
