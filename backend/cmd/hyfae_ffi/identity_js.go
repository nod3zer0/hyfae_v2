//go:build js

package main

import (
	"encoding/json"
	"syscall/js"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// sealedKeyGlobal is the JS global this build publishes a freshly sealed key to
// — after creating an account, and after a password change. The worker host
// reads it after hy_init returns and writes it to IndexedDB, restoring it into
// the next init's config as engineConfigSpec.SealedKey. Named, not anonymous, so
// the worker bootstrap and this file cannot drift apart silently.
//
// It replaces "hyfaeNewIdentityMnemonic", which is gone on purpose: the thing
// that travels back to the host is now the envelope, never the phrase. The
// phrase reaches the UI through identity.reveal, an op the user asks for, rather
// than through a global any script on the page could read.
const sealedKeyGlobal = "hyfaeNewSealedKey"

// legacyIdentityLocation names the browser tier's pre-ticket-05 key: the
// mnemonic the worker used to load out of IndexedDB and hand to init in the
// clear. The string names the database, object store and key rather than a
// path, because that is what a browser user (or a bug report) can act on, and it
// is the same triple web/hyfae_bridge.js opens.
//
// A stale hyfae_bridge.js against this build still sends config.mnemonic, and
// that is the case worth designing for: the account is refused with this name in
// the message, not replaced by a fresh key. Silent re-generation is the failure
// this whole file exists to avoid, and the web assets and the wasm binary are
// built and shipped separately, so "the JS is older than the Go" is a real state
// this app can be in.
const legacyIdentityLocation = `the browser identity store (IndexedDB "hyfae-identity", key "mnemonic")`

// browserKeyStore is the js twin of fileKeyStore: slots arrive in the init
// config and envelopes leave through a global, because InitEngine is
// synchronous and a worker blocked inside a Go call cannot await its own
// IndexedDB.
type browserKeyStore struct {
	// slots is the account list the host assembled before calling init: the
	// public records it keeps per pubkey in IndexedDB (ticket 03). The
	// envelope half of any record stays host-side; only the chosen slot's
	// blob crosses, in `sealedKey`, as `preloaded` here.
	slots []Slot
	// preloaded is the chosen slot's sealed blob the host read out of
	// IndexedDB before calling init ("" when there is none).
	preloaded string
	// legacy names the plaintext key the host can see, and nothing more: this
	// build never uses its contents.
	legacy string
}

// newBrowserKeyStore builds the store over whatever the host sent. The host's
// records are the truth of the picker: each gets a slot key derived rather
// than trusted, so a record that came in without one is still addressable the
// way the policy addresses everything, by its first eight chars.
//
// One deliberate fallback remains: a host that knows only "here is a blob"
// (the 02-gap bridge, before it learned to list its own records) gets exactly
// that read back — one slot, named by the selector it also sent — which the
// policy's chooseSlot opens unasked. The bridge is always rebuilt with the
// wasm it hosts, so this is a courtesy to a stale pairing, not the contract.
func newBrowserKeyStore(slots []Slot, preloaded, legacy string) keyStore {
	normalized := make([]Slot, 0, len(slots))
	for _, slot := range slots {
		if slot.Pubkey8 == "" {
			slot.Pubkey8 = slotKey(slot.Pubkey)
		}
		normalized = append(normalized, slot)
	}
	if len(normalized) == 0 && preloaded != "" {
		// Anonymous: the gap-era host sent a blob and no pubkey to name it
		// with. An empty slot key is enough — with one slot and no selector,
		// chooseSlot never has to name it to open it.
		normalized = []Slot{{Mode: SlotModeLocal}}
	}
	return &browserKeyStore{slots: normalized, preloaded: preloaded, legacy: legacy}
}

// Load cannot fail here: the read already happened, host-side, and a failed
// read arrived as no blob at all. That is a deliberate loss of fidelity — the Go
// side cannot tell "no account" from "storage unreadable" on this tier — and it
// is the same trade the mnemonic path made before it, recorded here so nobody
// mistakes "" for proof that the device has no account. The slot name is not
// consulted: the host preloaded the envelope of the very slot it sent as the
// selector, so the name and the blob cannot disagree without the host itself
// being broken, and this tier cannot check that from inside.
func (s *browserKeyStore) Load(string) (string, error) { return s.preloaded, nil }

// Persist publishes the write for the host to land. Returning nil is honest
// about what happened (the value is handed over) and dishonest about what
// happened next (whether IndexedDB took it), which is why the account answer
// carries the phrase separately: if the write fails, the user still has the
// words to type on another device.
//
// The packet is the slot record the host should store — identity halves plus
// the new envelope — as one JSON object. Ticket 03 widened it from the plain
// blob string of the gap period, in the same change that taught the bridge to
// read it: the two always ship together (the bridge is the same build's web
// asset as this module).
func (s *browserKeyStore) Persist(slot Slot, blob string) error {
	raw, err := json.Marshal(map[string]string{
		"pubkey8": slot.Pubkey8, "pubkey": slot.Pubkey,
		"mode": slot.Mode, "sealedKey": blob,
	})
	if err != nil {
		return err
	}
	js.Global().Set(sealedKeyGlobal, js.ValueOf(string(raw)))
	return nil
}

func (s *browserKeyStore) Slots() ([]Slot, error) { return s.slots, nil }

func (s *browserKeyStore) Legacy() string { return s.legacy }

// stagedAccount is the answer hy_prepare_account already resolved, consumed by
// the hy_init that follows it in the same worker (multi-account ticket 03).
// The split exists for the store, not the account: the OPFS database file's
// name carries the account's slot key, which only the account open can learn,
// and the work's Argon2 must be paid exactly once — so the worker prepares
// (account resolved here), opens the right handles, and then boots (answer
// reused here). One-shot by construction: the bridge terminates a failed-boot
// worker, and a consumed stage is nil again.
var stagedAccount *accountAnswer

// prepareAccountJSON is the account half of an init, exported so the worker
// can run it before its OPFS pre-open: in, the same config JSON hy_init would
// get; out, the opened account's slot identity (what the database file is
// named after), with the answer itself staged for accountFor to hand back to
// the hy_init that follows. The blob a create seals is already published by
// the keyStore the call built (sealedKeyGlobal), ready for the ready message
// to carry, exactly as if hy_init had sealed it.
func prepareAccountJSON(configStr string) (string, error) {
	var config engineConfigSpec
	_ = json.Unmarshal([]byte(configStr), &config)
	answer, err := accountFor(config)
	if err != nil {
		return "", initFailed("identity", err)
	}
	stagedAccount = &answer
	raw, err := json.Marshal(map[string]string{
		"pubkey8": slotKey(answer.Identity.Signer.Pubkey()),
		"pubkey":  answer.Identity.Signer.Pubkey(),
	})
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

// accountFor is the js twin of identity_other.go's seam. Five paths, in this
// order:
//
//   - staged: the worker already ran hy_prepare_account for this boot (the
//     OPFS file's name needs the account's key before the engine opens), so
//     the answer it produced is the answer here — the Argon2 open, or the
//     create's generation, is a once-per-boot cost, not per-call.
//   - extension mode (ADR 0027): the bridge resolved window.nostr.getPublicKey()
//     before init (the extension API is async; InitEngine is not) and the config
//     carries the pubkey — newExtensionSigner bridges Sign/Encrypt/Decrypt to the
//     main thread. No key of ours is involved, so no passphrase is asked for and
//     the local account stays in IndexedDB, untouched, so switching back restores
//     the same local identity.
//   - create / restore / import: seal what the reader arrived with (a generated
//     phrase, a typed phrase, or the key inside a pasted NIP-49 backup) under the
//     config's passphrase and hand the envelope back through sealedKeyGlobal. An
//     import is accepted here for the reason identity_other.go gives for accepting
//     it there — a backup the user brought is not the device's own state — and it
//     is the same write-back, because a boot that sealed something seals it the
//     same way whatever it sealed.
//   - unlock: open the pre-loaded envelope with the passphrase.
//   - refused: no account, locked, wrong passphrase, or a plaintext key this
//     build will not read — all decided by resolveAccount, the same policy the
//     native tiers run, so the primary tier cannot drift from them.
func accountFor(config engineConfigSpec) (accountAnswer, error) {
	if staged := stagedAccount; staged != nil {
		stagedAccount = nil
		return *staged, nil
	}
	if config.IdentityMode == "extension" {
		signer, err := newExtensionSigner(config.Pubkey)
		if err != nil {
			return accountAnswer{}, err
		}
		// No Mnemonic: this identity has no phrase to reveal, and identity.reveal
		// says so rather than showing somebody else's.
		return accountAnswer{Identity: &identity.Identity{Signer: signer}}, nil
	}

	legacy := ""
	if config.Mnemonic != "" {
		legacy = legacyIdentityLocation
	}
	return resolveAccount(accountRequest{
		Password:          config.Password,
		CreateAccount:     config.CreateAccount,
		Restore:           config.Restore,
		Ncryptsec:         config.Ncryptsec,
		NcryptsecPassword: config.NcryptsecPassword,
		SealedKey:         config.SealedKey,
		TargetPubkey:      config.AccountPubkey,
	}, newBrowserKeyStore(config.Slots, config.SealedKey, legacy))
}

// installSealedKey is the js twin of a passphrase change's last step, and it
// installs nothing: this tier cannot write its own storage from inside a
// synchronous Go call, so the envelope goes back to the caller instead and the
// worker host — the half that can await IndexedDB — writes it.
//
// It deliberately does not also publish sealedKeyGlobal the way a create's
// keyStore.Persist does. That global works for a create because the host reads it
// at exactly one known moment, immediately after hy_init returns; a change happens
// an hour later, on a thread that asked for it, and a second delivery channel for
// the same bytes would mean either the host reading a global at an unpredictable
// time or two places that could disagree about which envelope is current. The
// response is the channel: the caller learns the new envelope from the same call
// that asked for it, and learns whether the write carried it.
//
// The dataDir and pubkey parameters are this file's share of the shared call
// signature: the browser tier has no directory, and its envelope's destination
// is whoever asked.
func installSealedKey(dataDir, pubkey, sealed string) (hostBlob string, err error) {
	return sealed, nil
}

// slotsJSON is the js twin of the picker's answer, and it cannot answer: the
// slots live in IndexedDB, which a synchronous Go call cannot read. The host
// never calls hy_slots_json against a browser build - the bridge owns the slot
// list there (ticket 03) - but the symbol exists so the builds export the same
// surface and the note says where the real answer lives instead of failing
// with a bare error string.
func slotsJSON(dataDir string) string {
	return `{"slots":[],"note":"browser builds keep the slot list host-side; ask the bridge (ticket 03)"}`
}

// cacheSlotProfile is the js twin of the profile cache hook. It publishes the
// pair as a global for the host to persist next to the envelope it just wrote;
// ticket 03's bridge reads it after the op that could have set a profile
// returns. Until then nobody reads the value, which is honest: the gap-period
// bridge has no slot records to cache into.
func cacheSlotProfile(dataDir, pubkey, name, avatarURL string) {
	raw, err := json.Marshal(map[string]string{
		"pubkey": pubkey, "displayName": name, "avatarUrl": avatarURL,
	})
	if err != nil {
		return
	}
	js.Global().Set("hyfaeSlotProfile", js.ValueOf(string(raw)))
}
