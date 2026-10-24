package main

// The account policy: what a passphrase, a stored sealed key, and a typed
// recovery phrase mean when the composition root is asked to produce a signer.
//
// This file is build-tag-free on purpose. The rules below are the whole of
// user-testing ticket 05, and they must be identical on the native tiers and
// the browser tier: the difference between those tiers is only *where the
// sealed blob lives* (a file under DataDir, one IndexedDB string), which is
// what keyStore abstracts. A second implementation of this state machine on the
// other tier would be a second answer to "what does a wrong passphrase do", and
// the browser tier — the primary one — is the tier where the two would drift.
//
// What a "logged out" app means, and why that is not this file's business:
// eighteen modules refuse to boot without an identity (post, follow, dm, rating,
// profile and the rest all fail their own Validate), so a node with no key is
// not a node. Locking is therefore the engine's lifecycle, not a field set to
// nil: log out by shutting the engine down (ShutdownEngine, and HyfaeEngine.shutdown()
// on every tier), which drops the decrypted key along with every module's cached
// copy of the pubkey, and log back in by booting it again with a passphrase. A
// engine that kept running with the signer set to nil would leave those caches
// behind, which is the opposite of what the ticket asks for.

import (
	"errors"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// Why a boot refused to produce an identity, in the shape the ABI carries in
// InitFailure.Reason. The stage ("identity") says which part of boot failed;
// the reason says what the user can do about it, and the UI branches on it:
// ReasonLocked and ReasonNoAccount are the lock screen's two branches (ask for a
// passphrase, or offer to create/restore), while ReasonWrongPassphrase is the
// same screen re-asking rather than a dead end, and ReasonLegacyPlaintext names
// a file this version will not read.
const (
	ReasonNoAccount       = "no-account"
	ReasonLocked          = "locked"
	ReasonWrongPassphrase = "wrong-passphrase"
	ReasonLegacyPlaintext = "legacy-plaintext"
	ReasonAccountExists   = "account-exists"
	ReasonWeakPassphrase  = "weak-passphrase"
	ReasonBadMnemonic     = "bad-mnemonic"
	ReasonCorruptKey      = "corrupt-key"
	ReasonStorage         = "storage"
)

// accountError is a refusal with a machine-readable reason attached. It exists
// because a boot failure is reported as one string today, and the string is
// written for a bug report (verbatim engine text) while the screen a user sees
// needs the other half — which is why InitFailure already ships the stage
// separately (user-testing ticket 01) and now ships the reason the same way.
type accountError struct {
	Reason string
	Err    error
}

func (e *accountError) Error() string { return e.Err.Error() }
func (e *accountError) Unwrap() error { return e.Err }

func accountFail(reason, format string, args ...any) error {
	return &accountError{Reason: reason, Err: fmt.Errorf(format, args...)}
}

// AccountReason extracts the reason from any error, defaulting to ReasonStorage:
// an error that did not come from the policy above is a failure the user cannot
// act on except by reporting it, which is what "storage" means to the screen
// (it names the data directory, not the passphrase).
func AccountReason(err error) string {
	var ae *accountError
	if errors.As(err, &ae) {
		return ae.Reason
	}
	return ReasonStorage
}

// keyStore is the persistence the policy needs, and nothing else. Load returns
// the stored sealed blob ("" when there is none), Persist writes a new one, and
// Legacy names any unsealed key the host can see, for the refusal that must
// never read it.
type keyStore interface {
	Load() (blob string, err error)
	Persist(blob string) error
	Legacy() string
}

// accountRequest is what the host knows at the moment it asks for an identity.
type accountRequest struct {
	// Password is the sealing passphrase, typed by the user. Empty means
	// nobody typed one, which is a different condition from a wrong one and
	// gets a different reason.
	Password string
	// CreateAccount asks for a brand-new key, sealed under Password. This is
	// the only path that generates, and it refuses outright when an account
	// already exists: silently replacing somebody's identity would be the most
	// destructive thing this process can do.
	CreateAccount bool
	// Restore is a recovery phrase the user typed, adopted as this device's
	// account and sealed under Password.
	Restore string
	// SealedKey is the browser tier's pre-loaded blob: the worker host reads
	// IndexedDB before calling hy_init, because InitEngine is synchronous and
	// a worker blocked inside it cannot answer its own promise. Native builds
	// leave it empty and read their own file.
	SealedKey string
}

// accountAnswer is the opened account plus whatever the host still has to do
// with it.
type accountAnswer struct {
	Identity *identity.Identity
	// Mnemonic is the opened account's recovery phrase, held for as long as the
	// engine that opened it runs. Not because a caller may read it freely -
	// only identity.reveal does, as an explicit act the user asked for and the
	// log records — but because that op can be invoked hours after the unlock
	// that made it available, and an account that could not reproduce its own
	// phrase could not answer it. Nothing writes this field back to storage
	// unsealed, and shutdownLocked drops it.
	Mnemonic string
	// LegacyPlaintext is the unsealed key that is still sitting where it was,
	// named for the UI to keep naming. Opening an account never deletes it.
	LegacyPlaintext string
}

// resolveAccount is the whole policy, shared by both tiers.
//
// The order is the design: an explicit request (create, restore) is handled
// first and never overwrites an existing account; otherwise this is an unlock,
// which needs both a stored key and a passphrase, and a failure says which one
// was missing. Nothing here reads a legacy plaintext key on any path — the
// refusal is the only thing it ever does — which is what makes "we will not
// silently pick up the old unencrypted file" true rather than merely intended.
func resolveAccount(req accountRequest, store keyStore) (accountAnswer, error) {
	legacy := store.Legacy()

	blob, err := store.Load()
	if err != nil {
		return accountAnswer{}, accountFail(ReasonStorage, "hyfae: cannot read the stored key: %v", err)
	}

	if req.CreateAccount || req.Restore != "" {
		if blob != "" {
			return accountAnswer{}, accountFail(ReasonAccountExists,
				"hyfae: an account already exists on this device; log out and choose a different data directory to create another")
		}
		if err := sealedkey.ValidatePassword(req.Password); err != nil {
			return accountAnswer{}, accountFail(ReasonWeakPassphrase, "hyfae: %v", err)
		}
		id, err := newOrRestore(req.Restore)
		if err != nil {
			if req.Restore != "" {
				return accountAnswer{}, accountFail(ReasonBadMnemonic, "hyfae: %v", err)
			}
			return accountAnswer{}, accountFail(ReasonStorage, "hyfae: cannot create an identity: %v", err)
		}
		sealed, err := sealedkey.Seal(id.Mnemonic, req.Password)
		if err != nil {
			return accountAnswer{}, accountFail(ReasonStorage, "hyfae: cannot seal the new key: %v", err)
		}
		if err := store.Persist(sealed); err != nil {
			return accountAnswer{}, accountFail(ReasonStorage, "hyfae: cannot store the sealed key: %v", err)
		}
		return accountAnswer{Identity: id, Mnemonic: id.Mnemonic, LegacyPlaintext: legacy}, nil
	}

	if blob == "" {
		if legacy != "" {
			return accountAnswer{}, accountFail(ReasonLegacyPlaintext,
				"hyfae: %s holds an unencrypted key that this version will not read; choose restore and type the words to move it behind a passphrase, then delete the file", legacy)
		}
		return accountAnswer{}, accountFail(ReasonNoAccount, "hyfae: no account on this device yet")
	}
	if req.Password == "" {
		return accountAnswer{}, accountFail(ReasonLocked, "hyfae: the key is sealed; a passphrase is needed to open it")
	}

	mnemonic, err := sealedkey.Open(blob, req.Password)
	if err != nil {
		if errors.Is(err, sealedkey.ErrWrongPassword) {
			// The one message the lock screen repeats rather than reporting:
			// nothing is broken, the passphrase was wrong, and the key is
			// exactly as closed as it was before the attempt.
			return accountAnswer{}, accountFail(ReasonWrongPassphrase, "hyfae: wrong passphrase")
		}
		return accountAnswer{}, accountFail(ReasonCorruptKey, "hyfae: the stored key cannot be read: %v", err)
	}
	id, err := identity.RestoreMnemonic(mnemonic)
	if err != nil {
		// A blob that opens to something that is not a mnemonic: sealed by a
		// different build, or corrupted in a way GCM's tag did not catch
		// (impossible for the ciphertext; possible if a whole field was
		// replaced with another valid blob's).
		return accountAnswer{}, accountFail(ReasonCorruptKey, "hyfae: %v", err)
	}
	return accountAnswer{Identity: id, Mnemonic: mnemonic, LegacyPlaintext: legacy}, nil
}

// newOrRestore is the generate-or-adopt choice, kept apart so the policy above
// reads as a policy.
func newOrRestore(mnemonic string) (*identity.Identity, error) {
	if mnemonic != "" {
		return identity.RestoreMnemonic(mnemonic)
	}
	return identity.Generate()
}
