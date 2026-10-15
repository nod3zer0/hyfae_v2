//go:build !js

package main

import (
	"os"
	"path/filepath"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// loadOrGenerateIdentity loads a persisted identity's mnemonic from
// <dataDir>/identity.mnemonic, generating and saving a fresh one on
// first run. The mnemonic argument is the js build's worker-passed
// restore path (see engineConfigSpec.Mnemonic) and is ignored here:
// native builds own a writable DataDir, so a mnemonic in the config
// would be a second source of truth for what the file already holds.
// identityMode/pubkey (the js build's extension-identity selection,
// ADR 0027) are equally ignored: window.nostr does not exist off the
// browser, so native builds always use the local identity.
func loadOrGenerateIdentity(dataDir, _, _, _ string) (*identity.Identity, error) {
	path := filepath.Join(dataDir, "identity.mnemonic")
	if raw, err := os.ReadFile(path); err == nil {
		return identity.RestoreMnemonic(strings.TrimSpace(string(raw)))
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	id, err := identity.Generate()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(path, []byte(id.Mnemonic), 0o600); err != nil {
		return nil, err
	}
	return id, nil
}
