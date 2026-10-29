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
	// slots is the account list the host assembled before calling init.
	// During the 02→03 gap the host still sends one preloaded blob and no
	// selector, which synthesizes to one anonymous slot below; ticket 03's
	// bridge sends the real records it keeps per pubkey in IndexedDB.
	slots []Slot
	// preloaded is the chosen slot's sealed blob the host read out of
	// IndexedDB before calling init ("" when there is none).
	preloaded string
	// legacy names the plaintext key the host can see, and nothing more: this
	// build never uses its contents.
	legacy string
}

// newBrowserKeyStore builds the store over whatever the host sent. The
// slot-list fidelity is deliberately thin: a host that knows only "here is a
// blob" (every host before ticket 03) is told back exactly that - one slot,
// named by the selector it also sent, or anonymous if it sent none. The
// policy's chooseSlot opens that one slot unasked, which is what keeps the
// gap-period host unlocking exactly as it always did.
func newBrowserKeyStore(preloaded, targetPubkey, legacy string) keyStore {
	var slots []Slot
	if preloaded != "" {
		slots = []Slot{{
			Pubkey8: slotKey(targetPubkey),
			Pubkey:  targetPubkey,
			Mode:    SlotModeLocal,
		}}
	}
	return &browserKeyStore{slots: slots, preloaded: preloaded, legacy: legacy}
}

// Load cannot fail here: the read already happened, host-side, and a failed
// read arrived as no blob at all. That is a deliberate loss of fidelity — the Go
// side cannot tell "no account" from "storage unreadable" on this tier — and it
// is the same trade the mnemonic path made before it, recorded here so nobody
// mistakes "" for proof that the device has no account. The slot name is not
// consulted: the host already chose which record to preload (ticket 03's
// bridge keys it by pubkey; the gap host keys nothing because it holds one).
func (s *browserKeyStore) Load(string) (string, error) { return s.preloaded, nil }

// Persist publishes the blob for the host to write. Returning nil is honest
// about what happened (the value is handed over) and dishonest about what
// happened next (whether IndexedDB took it), which is why the account answer
// carries the phrase separately: if the write fails, the user still has the
// words to type on another device.
//
// The global stays the plain blob during the 02→03 gap: the current bridge
// reads it as a string and this build must not hand it an object it would
// write as the envelope. Ticket 03 widens the packet and the bridge together.
func (s *browserKeyStore) Persist(_ Slot, blob string) error {
	js.Global().Set(sealedKeyGlobal, js.ValueOf(blob))
	return nil
}

func (s *browserKeyStore) Slots() ([]Slot, error) { return s.slots, nil }

func (s *browserKeyStore) Legacy() string { return s.legacy }

// accountFor is the js twin of identity_other.go's seam. Four paths, in this
// order:
//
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
	}, newBrowserKeyStore(config.SealedKey, config.AccountPubkey, legacy))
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
