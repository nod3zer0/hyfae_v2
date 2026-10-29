//go:build js

package main

import (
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

// browserKeyStore is the js twin of fileKeyStore: the blob arrives in the init
// config and leaves through a global, because InitEngine is synchronous and a
// worker blocked inside a Go call cannot await its own IndexedDB.
type browserKeyStore struct {
	// preloaded is the sealed blob the host read out of IndexedDB before
	// calling init ("" when there is none).
	preloaded string
	// legacy names the plaintext key the host can see, and nothing more: this
	// build never uses its contents.
	legacy string
}

func newBrowserKeyStore(preloaded, legacy string) keyStore {
	return &browserKeyStore{preloaded: preloaded, legacy: legacy}
}

// Load cannot fail here: the read already happened, host-side, and a failed
// read arrived as no blob at all. That is a deliberate loss of fidelity — the Go
// side cannot tell "no account" from "storage unreadable" on this tier — and it
// is the same trade the mnemonic path made before it, recorded here so nobody
// mistakes "" for proof that the device has no account.
func (s *browserKeyStore) Load() (string, error) { return s.preloaded, nil }

// Persist publishes the blob for the host to write. Returning nil is honest
// about what happened (the value is handed over) and dishonest about what
// happened next (whether IndexedDB took it), which is why the account answer
// carries the phrase separately: if the write fails, the user still has the
// words to type on another device.
func (s *browserKeyStore) Persist(blob string) error {
	js.Global().Set(sealedKeyGlobal, js.ValueOf(blob))
	return nil
}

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
	}, newBrowserKeyStore(config.SealedKey, legacy))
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
// The dataDir parameter is this file's share of the shared call signature: the
// browser tier has no directory, and its envelope's destination is whoever asked.
func installSealedKey(_, sealed string) (hostBlob string, err error) {
	return sealed, nil
}
