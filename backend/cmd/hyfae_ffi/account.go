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
// eleven of the twenty modules the standard manifest registers refuse to boot
// without an identity — post, comment, follow, dm, rating, profile, wiki,
// notification, moderation, friendship and community each fail their own
// Validate, and Engine.Init aborts on the first such refusal — so a node with
// no key is not a node. Locking is therefore the engine's lifecycle, not a
// field set to nil: log out by shutting the engine down (ShutdownEngine, and
// HyfaeEngine.shutdown() on every tier), which drops the decrypted key along
// with every module's cached copy of the pubkey, and log back in by booting it
// again with a passphrase. An engine that kept running with the signer set to
// nil would leave those caches behind, which is the opposite of what the
// ticket asks for.

import (
	"errors"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
	"nod3zer0/hyfae-v2/backend/pkg/v3/account"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// Why a boot refused to produce an identity, in the shape the ABI carries in
// InitFailure.Reason. The stage ("identity") says which part of boot failed;
// the reason says what the user can do about it, and the UI branches on it:
// ReasonLocked and ReasonNoAccount are the lock screen's two branches (ask for a
// passphrase, or offer to create/restore), while ReasonWrongPassphrase is the
// same screen re-asking rather than a dead end, and ReasonLegacyPlaintext names
// a file this version will not read.
//
// The values live in pkg/v3/account, not here, because the identity module
// answers identity.changePassword with the same words and must not be able to
// spell them differently. These are aliases so the policy below reads in one
// vocabulary without a second copy of it.
const (
	ReasonNoAccount       = account.ReasonNoAccount
	ReasonLocked          = account.ReasonLocked
	ReasonWrongPassphrase = account.ReasonWrongPassphrase
	ReasonLegacyPlaintext = account.ReasonLegacyPlaintext
	ReasonAccountExists   = account.ReasonAccountExists
	ReasonWeakPassphrase  = account.ReasonWeakPassphrase
	ReasonBadMnemonic     = account.ReasonBadMnemonic
	ReasonCorruptKey      = account.ReasonCorruptKey
	ReasonStorage         = account.ReasonStorage
)

// accountError is the refusal type, named as it reads here; the type itself (and
// therefore InitFailure's split between a bug-report message and a screen-facing
// reason) is pkg/v3/account's.
type accountError = account.Error

func accountFail(reason, format string, args ...any) error {
	return account.Fail(reason, format, args...)
}

// AccountReason extracts the reason from any error, defaulting to ReasonStorage:
// an error that did not come from the policy below is a failure the user cannot
// act on except by reporting it, which is what "storage" means to the screen
// (it names the data directory, not the passphrase).
func AccountReason(err error) string { return account.ReasonOf(err) }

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
	// Blob is the envelope this account was opened from (or, on the boot that
	// created it, the envelope written). It is kept because a passphrase change
	// has to verify the passphrase the user just typed against the bytes the
	// account actually came from — not against a copy the caller produced, and
	// not against nothing. installSealedKey replaces it after a change, so it
	// always names the current envelope.
	Blob string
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
		return accountAnswer{Identity: id, Mnemonic: id.Mnemonic, LegacyPlaintext: legacy, Blob: sealed}, nil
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
	return accountAnswer{Identity: id, Mnemonic: mnemonic, LegacyPlaintext: legacy, Blob: blob}, nil
}

// newOrRestore is the generate-or-adopt choice, kept apart so the policy above
// reads as a policy.
func newOrRestore(mnemonic string) (*identity.Identity, error) {
	if mnemonic != "" {
		return identity.RestoreMnemonic(mnemonic)
	}
	return identity.Generate()
}

// changeAccountPassphrase re-seals an already-open account under a new
// passphrase — identity.changePassword's whole job, and deliberately the same
// shape as resolveAccount: one policy, both tiers, the difference being only
// where the new envelope lands (installSealedKey).
//
// `current` is verified against acc.Blob, the envelope this account was opened
// from, rather than against the phrase in memory: the phrase is what a wrong
// passphrase would have to be checked against eventually, but comparing it
// directly would mean holding a second copy of the secret around for the sake of
// a string equality, and it would let a bug pass the check by passing the phrase.
// Opening the envelope is the check that actually means something — it is the
// same test the boot ran, so "wrong passphrase" here and "wrong passphrase" at
// the lock screen cannot come apart.
//
// A refusal leaves the stored envelope untouched, which is the property that
// makes a mistyped new passphrase survivable.
func changeAccountPassphrase(dataDir string, acc accountAnswer, current, next string) (hostBlob string, err error) {
	if acc.Mnemonic == "" || acc.Blob == "" {
		// Not a refusal the form can act on: an account with no envelope (an
		// extension identity, whose key lives in window.nostr) never had a
		// passphrase, and a screen offering to change one on it is a wiring bug
		// rather than a user error. Reported as an error, so it cannot be
		// mistaken for "type it again".
		return "", fmt.Errorf("hyfae: this account was not opened from a sealed key, so it has no passphrase to change")
	}
	if _, err := sealedkey.Open(acc.Blob, current); err != nil {
		if errors.Is(err, sealedkey.ErrWrongPassword) {
			return "", accountFail(ReasonWrongPassphrase, "hyfae: wrong passphrase")
		}
		return "", accountFail(ReasonCorruptKey, "hyfae: the stored key cannot be read: %v", err)
	}
	// The current passphrase is asked for first, before the new one is judged:
	// the field that gates the operation is the one worth failing on, and a form
	// that reported "too weak" while the confirmation field was wrong would send
	// the user back to the wrong box.
	if err := sealedkey.ValidatePassword(next); err != nil {
		return "", accountFail(ReasonWeakPassphrase, "hyfae: %v", err)
	}
	sealed, err := sealedkey.Seal(acc.Mnemonic, next)
	if err != nil {
		return "", accountFail(ReasonStorage, "hyfae: cannot re-seal the key: %v", err)
	}
	hostBlob, err = installSealedKey(dataDir, sealed)
	if err != nil {
		return "", err
	}
	// The in-memory answer follows the install rather than preceding it: a
	// change that was refused on the way to storage must leave this process
	// holding the envelope it can still be unlocked with, or a retry of the same
	// (correct) current passphrase would report wrong-passphrase against a key
	// the user never changed.
	recordSealedKey(sealed)
	return hostBlob, nil
}
