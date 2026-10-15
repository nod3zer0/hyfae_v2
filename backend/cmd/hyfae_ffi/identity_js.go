//go:build js

package main

import (
	"syscall/js"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// identityMnemonicGlobal is the JS global this build publishes a fresh
// mnemonic to: the worker host reads it after hy_init returns and
// persists it in IndexedDB, restoring it into the next init's config
// (engineConfigSpec.Mnemonic). Named, not anonymous, so the worker
// bootstrap and this file cannot drift apart silently.
const identityMnemonicGlobal = "hyfaeNewIdentityMnemonic"

// loadOrGenerateIdentity is the js twin of identity_other.go: no
// writable filesystem exists, so persistence is the worker host's job.
// Three paths:
//
//   - extension mode (ADR 0027): the bridge resolved
//     window.nostr.getPublicKey() before init (the extension API is
//     async; InitEngine is not) and the config carries the pubkey —
//     newExtensionSigner bridges Sign/Encrypt/Decrypt to the main
//     thread. No mnemonic is involved; the local mnemonic stays in
//     IndexedDB, untouched, so switching back restores the same local
//     identity.
//   - restore: the mnemonic the worker pre-loaded from IndexedDB into
//     the config.
//   - generate: a fresh identity whose mnemonic is handed back through
//     the hyfaeNewIdentityMnemonic global — never logged, never sent
//     over the network.
func loadOrGenerateIdentity(_, mnemonic, identityMode, pubkey string) (*identity.Identity, error) {
	if identityMode == "extension" {
		signer, err := newExtensionSigner(pubkey)
		if err != nil {
			return nil, err
		}
		return &identity.Identity{Signer: signer}, nil
	}
	if mnemonic != "" {
		return identity.RestoreMnemonic(mnemonic)
	}
	id, err := identity.Generate()
	if err != nil {
		return nil, err
	}
	js.Global().Set(identityMnemonicGlobal, js.ValueOf(id.Mnemonic))
	return id, nil
}
