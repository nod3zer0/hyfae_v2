//go:build !js

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
)

// sealedKeyFileName is where the native tiers keep the account: the sealed
// envelope from pkg/sealedkey, never the mnemonic itself.
const sealedKeyFileName = "identity.sealed.json"

// legacyMnemonicFileName is the pre-ticket-05 location: the mnemonic, in the
// clear. This build neither reads nor overwrites it; it names it. See
// resolveAccount for the refusal, and the comment on fileKeyStore.Legacy for
// why the file is left in place rather than helpfully deleted.
const legacyMnemonicFileName = "identity.mnemonic"

// fileKeyStore is the native persistence: one file under DataDir, which native
// builds have and the browser tier does not. The config's sealed-key field is
// deliberately not consulted here — see accountFor for why a native build that
// read two places for one key would be a bug waiting to happen.
type fileKeyStore struct {
	dataDir string
}

func newFileKeyStore(dataDir string) keyStore {
	return &fileKeyStore{dataDir: dataDir}
}

func (s *fileKeyStore) path() string { return filepath.Join(s.dataDir, sealedKeyFileName) }

func (s *fileKeyStore) Load() (string, error) {
	raw, err := os.ReadFile(s.path())
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(raw), nil
}

// Persist writes the sealed envelope atomically, and fails loud.
//
// Both halves of that sentence are load-bearing. Write-then-rename for the
// atomicity, because a truncated envelope is an unrecoverable key — the
// mnemonic it held cannot be re-derived, and the user has no other copy unless
// they wrote the recovery phrase down. Fails loud for the same reason, unlike
// suggesthost.go's artifact write, which may shrug at a failed write because a
// model file can be downloaded again.
func (s *fileKeyStore) Persist(blob string) error {
	if err := os.MkdirAll(s.dataDir, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", s.dataDir, err)
	}
	tmp := s.path() + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if _, err := f.WriteString(blob); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	// Synced before the rename: on the filesystems this runs on, a rename can
	// outlive the data it points at, and a zero-length key file after a power
	// loss is a worse outcome than no key file at all.
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("sync %s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("close %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, s.path()); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("install %s: %w", s.path(), err)
	}
	return nil
}

// Legacy names the plaintext file if one is there, without reading its
// contents: the refusal that uses this string must not require the ability to
// read the key it refuses to use, and a path is all the UI needs to say which
// file to delete.
func (s *fileKeyStore) Legacy() string {
	path := filepath.Join(s.dataDir, legacyMnemonicFileName)
	info, err := os.Stat(path)
	if err != nil || info.Size() == 0 {
		return ""
	}
	return path
}

// accountFor is the native identity seam: the sealed key under DataDir, opened
// with the passphrase the host passed through the config.
//
// It ignores identityMode and pubkey (window.nostr does not exist off the
// browser, so native always uses the local key) and it ignores both secret-ish
// config fields, for the reason this file has always given — native owns a
// writable DataDir, so a key handed in through the config would be a second
// source of truth about what this device's account is, and the two disagreeing
// is the bug that file existed to prevent.
//
// What changed in user-testing ticket 05 is what that one source of truth now
// is: the sealed envelope, opened with a passphrase, instead of a plaintext
// mnemonic read off disk at boot with no further ceremony. The config's mnemonic
// field is never consulted, which is also what keeps the legacy file from being
// silently adopted — resolveAccount only ever names it. The one path onto this
// device's account list is the user typing their words into the restore screen,
// after which they are sealed.
func accountFor(config engineConfigSpec) (accountAnswer, error) {
	return resolveAccount(accountRequest{
		Password:      config.Password,
		CreateAccount: config.CreateAccount,
		Restore:       config.Restore,
	}, newFileKeyStore(config.DataDir))
}

// resealAccount re-wraps the account's mnemonic under a new passphrase and
// installs the result as this device's key. Native persists it itself — the
// file is right here, and it is the file the next boot reads — so it hands
// nothing back: the empty string means "the host has nothing to store".
func resealAccount(dataDir, mnemonic, newPassword string) (hostBlob string, err error) {
	if err := sealedkey.ValidatePassword(newPassword); err != nil {
		return "", accountFail(ReasonWeakPassphrase, "hyfae: %v", err)
	}
	sealed, err := sealedkey.Seal(mnemonic, newPassword)
	if err != nil {
		return "", accountFail(ReasonStorage, "hyfae: cannot re-seal the key: %v", err)
	}
	if err := newFileKeyStore(dataDir).Persist(sealed); err != nil {
		return "", accountFail(ReasonStorage, "hyfae: cannot store the sealed key: %v", err)
	}
	return "", nil
}
