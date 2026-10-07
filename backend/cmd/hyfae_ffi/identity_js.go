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
// Restore path: the mnemonic the worker pre-loaded from IndexedDB into
// the config. Generate path: a fresh identity whose mnemonic is handed
// back through the hyfaeNewIdentityMnemonic global — never logged,
// never sent over the network.
func loadOrGenerateIdentity(_, mnemonic string) (*identity.Identity, error) {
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
