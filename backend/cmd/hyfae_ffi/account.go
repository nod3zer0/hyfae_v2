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

	"nod3zer0/hyfae-v2/backend/pkg/ncryptsec"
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
	ReasonNoAccount           = account.ReasonNoAccount
	ReasonLocked              = account.ReasonLocked
	ReasonWrongPassphrase     = account.ReasonWrongPassphrase
	ReasonLegacyPlaintext     = account.ReasonLegacyPlaintext
	ReasonAccountExists       = account.ReasonAccountExists
	ReasonChooseAccount       = account.ReasonChooseAccount
	ReasonNoSuchAccount       = account.ReasonNoSuchAccount
	ReasonWeakPassphrase      = account.ReasonWeakPassphrase
	ReasonBadMnemonic         = account.ReasonBadMnemonic
	ReasonWrongExportPassword = account.ReasonWrongExportPassword
	ReasonCorruptKey          = account.ReasonCorruptKey
	ReasonStorage             = account.ReasonStorage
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

// Slot modes, the ways a stored account can be signed (multi-account
// ticket 02). A local slot holds an envelope this device opens; an extension
// marker holds none - the key never leaves window.nostr, so the record is the
// picker's whole knowledge of it and exists on the browser tier only. A demo
// slot is a local slot with a different birth: seeded by hy_demo_seed rather
// than typed by a user, sealed under the public constant passphrase, and the
// only slot that force-delete may touch.
const (
	SlotModeLocal     = "local"
	SlotModeExtension = "extension"
	SlotModeDemo      = "demo"
)

// Slot is one stored account, as the picker lists it: whose key the slot
// holds, how it is signed, and the cached kind-0 halves the gate may show
// before anything is unlocked (design 01 decision 1: the cache is public
// relay data, rewritten on every unlocked profile set/fetch, empty until
// then - and deliberately never anything else, because this record is exactly
// what a shoulder watcher gets to read).
//
// Pubkey8 is the slot's storage key - the directory name on native, the
// record key in IndexedDB - and one of the two forms a boot selector may
// name (the full Pubkey is the other). Eight hex chars disambiguate any
// number of accounts a single device will ever hold; the full Pubkey is what
// the account-exists check compares, so a prefix collision is an oddity at
// listing time, never a second account silently refused.
type Slot struct {
	Pubkey8     string `json:"pubkey8"`
	Pubkey      string `json:"pubkey"`
	Mode        string `json:"mode"`
	DisplayName string `json:"displayName,omitempty"`
	AvatarURL   string `json:"avatarUrl,omitempty"`
}

// slotKey derives a slot's storage key from a full pubkey. Short inputs pass
// through rather than panic: every selector a user can type lands here, and a
// mistyped one deserves the picker's reason, not a crash in a string slice.
func slotKey(pubkey string) string {
	if len(pubkey) < 8 {
		return pubkey
	}
	return pubkey[:8]
}

// keyStore is the persistence the policy needs, and nothing else. Before
// multi-account ticket 02 it was a one-blob box; it is now the set of slots
// the device holds, with Load/Persist answering per slot and Legacy unchanged
// (the unsealed key a previous world left behind lives outside any slot,
// which is exactly why it must never become one silently).
type keyStore interface {
	// Slots enumerates the accounts this device holds (empty for none). The
	// picker reads exactly this, fully locked - every field of a Slot is
	// public by design - and an unlock consults it to know what it may open.
	Slots() ([]Slot, error)
	// Load returns the named slot's sealed blob ("" when the slot keeps
	// none).
	Load(pubkey8 string) (blob string, err error)
	// Persist writes a slot's envelope, creating or refreshing its record in
	// the same act: an envelope without a record is an account the picker
	// cannot name, and a record without an envelope is a slot nothing can
	// unlock, so the two never get separate chances to half-happen.
	Persist(slot Slot, blob string) error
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
	// Ncryptsec is a NIP-49 encrypted export of a private key (an
	// identity.exportEncrypted artifact from any client), adopted as this device's
	// account and sealed under Password. It is the backup a password manager was
	// actually suited to hold, which is why ADR 0040 mints it; it carries the key
	// and no mnemonic, and that absence is what this account can never get back
	// (see accountAnswer.Mnemonic).
	Ncryptsec string
	// NcryptsecPassword opens Ncryptsec. A second secret and not the field above:
	// the sealing passphrase is re-seatable (identity.changePassword) while the
	// export password is written into a file the user keeps forever, so the two
	// must never be the same string — pinning them together would make every
	// backup go stale the first time a passphrase is changed, which is the exact
	// failure the sealed envelope already has and ADR 0040 exists to escape.
	NcryptsecPassword string
	// SealedKey is the browser tier's pre-loaded blob: the worker host reads
	// IndexedDB before calling hy_init, because InitEngine is synchronous and
	// a worker blocked inside it cannot answer its own promise. Native builds
	// leave it empty and read their own files.
	SealedKey string
	// TargetPubkey names the account an unlock opens - the picker's answer to
	// "which of these is you" (multi-account ticket 02), as a full pubkey or a
	// slot's eight-char key. Empty with exactly one stored slot means that
	// slot, the shape every boot had before slots existed, so a host that has
	// never heard of the selector keeps unlocking its one account. Empty with
	// several is ReasonChooseAccount's whole existence. It is ignored on an
	// explicit request: a create, restore or import names its account by what
	// it arrives with, not by a selector.
	TargetPubkey string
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
	//
	// Empty for two kinds of account, both honest rather than both fixable: an
	// extension identity (the key lives in window.nostr) and one adopted from a
	// NIP-49 backup, which carries a key and never the seed the words come from.
	// reveal refuses on both; a paper backup cannot be re-derived from either.
	Mnemonic string
	// SealedContent is whatever this account's envelope opens to — the recovery
	// phrase for an account this software created or restored, or the bare
	// private key for one adopted from a NIP-49 backup. identity.changePassword
	// re-seals *this* rather than Mnemonic, so an imported account can still change
	// its passphrase; keeping the two fields apart is what stops the same screen
	// from claiming it can reveal words it was never given.
	SealedContent string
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
// The order is the design: an explicit request (create, restore, import) is
// handled first and never overwrites a slot for the key it arrives with;
// otherwise this is an unlock, which needs a stored slot, one of them chosen,
// and the passphrase that opens it - and a failure says which of the three was
// missing. Within an explicit request, the thing the user supplied to be
// adopted is judged before the passphrase this device now demands of them, for
// the reason changeAccountPassphrase gives: the field that gates the operation
// is the one worth failing on. Nothing here reads a legacy plaintext key on
// any path - the refusal is the only thing it ever does - which is what makes
// "we will not silently pick up the old unencrypted file" true rather than
// merely intended.
//
// A refusal anywhere on an explicit request persists nothing. That is the
// property that makes a mistyped backup password survivable rather than a
// half-installed account, and account_test.go holds it.
func resolveAccount(req accountRequest, store keyStore) (accountAnswer, error) {
	legacy := store.Legacy()

	slots, err := store.Slots()
	if err != nil {
		return accountAnswer{}, accountFail(ReasonStorage, "hyfae: cannot read the stored accounts: %v", err)
	}

	if req.CreateAccount || req.Restore != "" || req.Ncryptsec != "" {
		// Adopt first, refuse second: whose key this is cannot be known before
		// it is generated or decrypted, and the guard below compares pubkeys,
		// not device state - the multi-account rule is "this key is never
		// re-seated silently", not "this device holds one account" (ticket 02).
		sealWith, id, mnemonic, fail := adopt(req)
		if fail != nil {
			return accountAnswer{}, fail
		}
		pubkey := id.Signer.Pubkey()
		slot := Slot{Pubkey8: slotKey(pubkey), Pubkey: pubkey, Mode: SlotModeLocal}
		for _, existing := range slots {
			if existing.Pubkey == pubkey {
				return accountAnswer{}, accountFail(ReasonAccountExists,
					"hyfae: account %s already lives on this device; unlock it, or pick it from the account list", pubkey)
			}
			if existing.Pubkey8 == slot.Pubkey8 {
				// A different key with the same eight-char prefix: the slot's
				// storage key is taken. Never hit in practice (2^32 names for a
				// device's handful of accounts), refused honestly rather than
				// silently merged, because merging is the one unforgivable
				// outcome in a key store.
				return accountAnswer{}, accountFail(ReasonStorage,
					"hyfae: slot %s is taken by a different account; report this, it should be vanishingly rare", slot.Pubkey8)
			}
		}
		if err := sealedkey.ValidatePassword(req.Password); err != nil {
			return accountAnswer{}, accountFail(ReasonWeakPassphrase, "hyfae: %v", err)
		}
		sealed, err := sealedkey.Seal(sealWith, req.Password)
		if err != nil {
			return accountAnswer{}, accountFail(ReasonStorage, "hyfae: cannot seal the new key: %v", err)
		}
		if err := store.Persist(slot, sealed); err != nil {
			return accountAnswer{}, accountFail(ReasonStorage, "hyfae: cannot store the sealed key: %v", err)
		}
		return accountAnswer{Identity: id, Mnemonic: mnemonic, SealedContent: sealWith,
			LegacyPlaintext: legacy, Blob: sealed}, nil
	}

	if len(slots) == 0 {
		if legacy != "" {
			return accountAnswer{}, accountFail(ReasonLegacyPlaintext,
				"hyfae: %s holds an unencrypted key that this version will not read; choose restore and type the words to move it behind a passphrase, then delete the file", legacy)
		}
		return accountAnswer{}, accountFail(ReasonNoAccount, "hyfae: no account on this device yet")
	}

	slot, err := chooseSlot(slots, req.TargetPubkey)
	if err != nil {
		return accountAnswer{}, err
	}

	if req.Password == "" {
		return accountAnswer{}, accountFail(ReasonLocked, "hyfae: the key is sealed; a passphrase is needed to open it")
	}

	blob, err := store.Load(slot.Pubkey8)
	if err != nil {
		return accountAnswer{}, accountFail(ReasonStorage, "hyfae: cannot read the stored key: %v", err)
	}
	if blob == "" {
		// A slot the picker can name with no envelope behind it: on the file
		// tier that is a create interrupted between directory and blob. Nothing
		// a passphrase can fix, so it is not one of the passphrase reasons.
		return accountAnswer{}, accountFail(ReasonStorage,
			"hyfae: account slot %s has no sealed key; report this, the device state is inconsistent", slot.Pubkey8)
	}

	content, err := sealedkey.Open(blob, req.Password)
	if err != nil {
		if errors.Is(err, sealedkey.ErrWrongPassword) {
			// The one message the lock screen repeats rather than reporting:
			// nothing is broken, the passphrase was wrong, and the key is
			// exactly as closed as it was before the attempt.
			return accountAnswer{}, accountFail(ReasonWrongPassphrase, "hyfae: wrong passphrase")
		}
		return accountAnswer{}, accountFail(ReasonCorruptKey, "hyfae: the stored key cannot be read: %v", err)
	}
	id, mnemonic, err := restoreSealed(content)
	if err != nil {
		// A blob that opens to something that is neither a recovery phrase nor a
		// key: sealed by a different build, or corrupted in a way GCM's tag did
		// not catch (impossible for the ciphertext; possible if a whole field was
		// replaced with another valid blob's).
		return accountAnswer{}, accountFail(ReasonCorruptKey, "hyfae: %v", err)
	}
	return accountAnswer{Identity: id, Mnemonic: mnemonic, SealedContent: content,
		LegacyPlaintext: legacy, Blob: blob}, nil
}

// chooseSlot turns the boot's selector into the one slot an unlock opens.
// The three answers map one-to-one onto the gate's three screens: exactly one
// candidate (unasked or named) unlocks; several candidates and no name is the
// picker; a name nothing answers to is the picker again, freshly read, because
// the slot went away between the listing and the tap.
func chooseSlot(slots []Slot, target string) (Slot, error) {
	if target == "" {
		if len(slots) == 1 {
			return slots[0], nil
		}
		return Slot{}, accountFail(ReasonChooseAccount,
			"hyfae: %d accounts live on this device; name one", len(slots))
	}
	for _, slot := range slots {
		if slot.Pubkey == target || slot.Pubkey8 == target {
			return slot, nil
		}
	}
	return Slot{}, accountFail(ReasonNoSuchAccount,
		"hyfae: no account %s on this device", target)
}

// adopt is the generate-or-adopt choice — the three things a user can arrive with
// (nothing, a typed phrase, an encrypted backup) turned into the identity to open
// and the string its new envelope should hold. Kept apart so the policy above
// reads as a policy; its fourth result is the refusal to return verbatim, already
// carrying the reason the screen branches on.
//
// What an envelope holds differs by origin, and only by origin: a create seals its
// mnemonic, a restore seals the phrase that was typed, and an import seals the
// decrypted key — NIP-49 carries a key, so there is nothing else to write. That
// is why the envelope's contents are read back through restoreSealed rather than
// assumed to be a phrase.
func adopt(req accountRequest) (string, *identity.Identity, string, error) {
	switch {
	case req.Ncryptsec != "":
		key, err := ncryptsec.DecryptToHex(req.Ncryptsec, req.NcryptsecPassword)
		if err != nil {
			if errors.Is(err, ncryptsec.ErrWrongPassword) {
				// Its own reason, not ReasonWrongPassphrase: this is the backup's
				// password on an import screen, not this device's passphrase on the
				// lock screen, and a UI that conflates them re-asks the wrong box.
				return "", nil, "", accountFail(ReasonWrongExportPassword,
					"hyfae: that password does not open the backup")
			}
			// Bad bech32, an unknown version, an implausible cost parameter —
			// nothing a second attempt with the same words can change.
			return "", nil, "", accountFail(ReasonCorruptKey, "hyfae: the backup cannot be read: %v", err)
		}
		id, err := identity.RestoreKey(key)
		if err != nil {
			return "", nil, "", accountFail(ReasonCorruptKey, "hyfae: the backup did not hold a key: %v", err)
		}
		// No mnemonic, and not an omission to fix later: the seed the words come
		// from was never inside a NIP-49 export. reveal refuses; ADR 0042's
		// rotation, which derives from that seed, cannot run on this account.
		return key, id, "", nil
	case req.Restore != "":
		id, err := identity.RestoreMnemonic(req.Restore)
		if err != nil {
			return "", nil, "", accountFail(ReasonBadMnemonic, "hyfae: %v", err)
		}
		return req.Restore, id, req.Restore, nil
	default:
		id, err := identity.Generate()
		if err != nil {
			return "", nil, "", accountFail(ReasonStorage, "hyfae: cannot create an identity: %v", err)
		}
		return id.Mnemonic, id, id.Mnemonic, nil
	}
}

// restoreSealed opens an envelope's contents, which are a recovery phrase for
// every account this software created or restored and a bare private key for one
// adopted from a NIP-49 backup. The phrase is tried first because it is the case
// by far and BIP-39 validation is cheap; a hex key fails that check immediately
// rather than after any work, so neither kind of account pays for the other.
//
// It returns the phrase it recognised, empty for a key-only account — which is
// what makes identity.reveal's refusal fall out of the data rather than out of a
// flag someone has to remember to set.
func restoreSealed(content string) (*identity.Identity, string, error) {
	if id, err := identity.RestoreMnemonic(content); err == nil {
		return id, content, nil
	}
	id, err := identity.RestoreKey(content)
	if err != nil {
		return nil, "", err
	}
	return id, "", nil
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
	if acc.SealedContent == "" || acc.Blob == "" {
		// Not a refusal the form can act on: an account with no envelope (an
		// extension identity, whose key lives in window.nostr) never had a
		// passphrase, and a screen offering to change one on it is a wiring bug
		// rather than a user error. Reported as an error, so it cannot be
		// mistaken for "type it again".
		//
		// SealedContent and not Mnemonic is the test: an account adopted from a
		// NIP-49 backup has no phrase and still has a passphrase, and refusing one
		// here would strand it on this device forever.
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
	// SealedContent again, not Mnemonic: an imported account has no phrase, and
	// re-sealing that would strand it behind a passphrase it can never change —
	// sealedkey refuses to seal nothing, so the failure at least arrives as an
	// error rather than as an empty envelope that opens for nobody.
	sealed, err := sealedkey.Seal(acc.SealedContent, next)
	if err != nil {
		return "", accountFail(ReasonStorage, "hyfae: cannot re-seal the key: %v", err)
	}
	// Which slot this re-seal belongs to is read off the open account rather
	// than re-asked of storage (multi-account ticket 02): opening the envelope
	// above already proved this identity is the one its slot holds.
	hostBlob, err = installSealedKey(dataDir, acc.Identity.Signer.Pubkey(), sealed)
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
