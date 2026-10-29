package main

// The account policy, tested against a key store made of a struct.
//
// Everything the ticket demands — a wrong passphrase reveals nothing, a legacy
// plaintext key is named and refused rather than adopted, an existing account is
// never replaced silently — is decided in resolveAccount, and deciding it once
// for both tiers is the point of that function living in a build-tag-free file.
// So it is tested here, once, tier-free, rather than twice against two
// storages that would each drift from the other. What is tier-specific — the
// file's mode, the atomic replace, the config plumbing — is tested next door in
// identity_other_test.go.
//
// These tests pay real Argon2 derivations (~137 ms seal, ~108 ms open on this
// machine, measured in pkg/sealedkey). That is deliberate: a suite that stubbed
// the KDF to stay fast would also stop noticing a blob that opens under the
// wrong key.

import (
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/ncryptsec"
	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
	"nod3zer0/hyfae-v2/backend/pkg/v3/identity"
)

// testPassphrase is the passphrase every engine-under-test boots with. Long
// enough for sealedkey's rule, fixed so a failure prints something predictable,
// and secret to nobody: it seals a key that exists for the length of a test.
const testPassphrase = "four score and seven tests ago"

// fixtureMnemonic is a valid BIP-39 phrase (the standard all-abandon vector),
// so restore tests exercise the real derivation. fixturePubkey is what
// pkg/v3/identity derives from it through the NIP-06 path — a public value,
// pinned here so "the phrase we restored is the key we got" is an assertion
// rather than a hope.
const (
	fixtureMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	fixturePubkey   = "e8bcf3823669444d0b49ad45d65088635d9fd8500a75b5f20b59abefa56a144f"
)

// memKeyStore is the storage half of the policy's world: a slot list, one
// blob per slot key, one legacy name, and a record of every write, because
// several of the properties below are "and nothing was overwritten".
type memKeyStore struct {
	blobs     map[string]string // slot key -> sealed envelope
	slots     []Slot
	legacy    string
	loadErr   error
	persisted []string // every blob written, in order
}

func (s *memKeyStore) Slots() ([]Slot, error) { return s.slots, nil }

func (s *memKeyStore) Load(pubkey8 string) (string, error) { return s.blobs[pubkey8], s.loadErr }

func (s *memKeyStore) Persist(slot Slot, blob string) error {
	s.persisted = append(s.persisted, blob)
	if s.blobs == nil {
		s.blobs = map[string]string{}
	}
	s.blobs[slot.Pubkey8] = blob
	for i, existing := range s.slots {
		if existing.Pubkey8 == slot.Pubkey8 {
			s.slots[i] = slot
			return nil
		}
	}
	s.slots = append(s.slots, slot)
	return nil
}

func (s *memKeyStore) Legacy() string { return s.legacy }

func (s *memKeyStore) writes() int { return len(s.persisted) }

// blobFor is the tests' handle on one slot's envelope. onlyBlob is the same
// for the common case where the store is expected to hold exactly one slot —
// and fails the test when that premise breaks, rather than picking one.
func (s *memKeyStore) blobFor(pubkey string) string { return s.blobs[slotKey(pubkey)] }

func (s *memKeyStore) onlyBlob(t *testing.T) string {
	t.Helper()
	if len(s.blobs) != 1 {
		t.Fatalf("the store holds %d slot envelopes; the test expected exactly one", len(s.blobs))
	}
	for _, blob := range s.blobs {
		return blob
	}
	return ""
}

// slotBackedStore hands the corrupt-blob and unreadable-store tests a store
// whose one slot points at the given blob without paying for a seal: the point
// of those tests is how a boot treats what it reads, not what sealing wrote.
func slotBackedStore(pubkey8, blob string) *memKeyStore {
	return &memKeyStore{
		blobs: map[string]string{pubkey8: blob},
		slots: []Slot{{Pubkey8: pubkey8, Mode: SlotModeLocal}},
	}
}

func TestResolveAccount_CreatesAnAccountAndSealsIt(t *testing.T) {
	store := &memKeyStore{}

	answer, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if answer.Identity == nil || answer.Identity.Signer == nil {
		t.Fatal("create produced no signer")
	}
	if answer.Mnemonic == "" {
		t.Fatal("a freshly created account must hand back its phrase once, for the recovery screen")
	}
	if store.writes() != 1 {
		t.Fatalf("writes = %d, want exactly one (the sealed blob)", store.writes())
	}

	// The property the ticket exists for, in the smallest possible form: what
	// went to storage is not the account, and it is not openable without the
	// phrase's partner.
	blob := store.onlyBlob(t)
	if strings.Contains(blob, answer.Mnemonic) {
		t.Fatal("the stored blob contains the mnemonic")
	}
	if _, err := sealedkey.Open(blob, "the wrong passphrase entirely"); !errors.Is(err, sealedkey.ErrWrongPassword) {
		t.Fatalf("the stored blob opened under a wrong passphrase: %v", err)
	}
	opened, err := sealedkey.Open(blob, testPassphrase)
	if err != nil {
		t.Fatalf("reopen with the real passphrase: %v", err)
	}
	if opened != answer.Mnemonic {
		t.Fatal("the stored blob holds a different phrase than the account answer")
	}
	// The answer carries the envelope it came from, because that is what a later
	// passphrase change verifies the current passphrase against. A create that
	// left it empty would make changePassword refuse with an error the user cannot
	// act on, on a device that plainly has an account.
	if answer.Blob != blob {
		t.Fatal("the account answer does not carry the envelope it was just written into")
	}
}

func TestResolveAccount_UnlockReturnsTheSameIdentityAcrossBoots(t *testing.T) {
	store := &memKeyStore{}

	first, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// A restart: nothing in the request but the passphrase.
	second, err := resolveAccount(accountRequest{Password: testPassphrase}, store)
	if err != nil {
		t.Fatalf("unlock: %v", err)
	}

	if first.Identity.Signer.Pubkey() != second.Identity.Signer.Pubkey() {
		t.Fatalf("a restart produced a different identity (%s vs %s) — the sealed key is not the account's home",
			first.Identity.Signer.Pubkey(), second.Identity.Signer.Pubkey())
	}
	if store.writes() != 1 {
		t.Fatalf("writes = %d, want 1: an unlock must not rewrite the key", store.writes())
	}
	// The phrase comes back on an unlock as well, and that is deliberate rather
	// than sloppy: identity.reveal shows it on a device that was unlocked hours
	// ago, so the opened account has to be able to produce it. What is *not*
	// allowed is a second copy in storage, or a phrase reaching the host on any
	// path the user did not ask for.
	if second.Mnemonic != first.Mnemonic {
		t.Fatalf("an unlock produced a different phrase than the create did")
	}
	// And the envelope it was read out of, which is the half a passphrase change
	// needs: an unlock that forgot where the key came from would leave the change
	// form unable to check anything.
	if blob := store.onlyBlob(t); second.Blob != blob || first.Blob != blob {
		t.Fatal("an unlock did not carry the stored envelope into the answer")
	}
}

func TestResolveAccount_NoKeyIsNoAccount(t *testing.T) {
	store := &memKeyStore{}

	_, err := resolveAccount(accountRequest{}, store)
	if reason := AccountReason(err); reason != ReasonNoAccount {
		t.Fatalf("reason = %q, want %q (an empty device is not a locked one)", reason, ReasonNoAccount)
	}
	if store.writes() != 0 {
		t.Fatal("a refused boot wrote a key")
	}
}

func TestResolveAccount_AKeyWithoutAPassphraseIsLocked(t *testing.T) {
	store := &memKeyStore{}
	if _, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store); err != nil {
		t.Fatalf("setup: %v", err)
	}
	before := store.onlyBlob(t)

	_, err := resolveAccount(accountRequest{}, store)
	if reason := AccountReason(err); reason != ReasonLocked {
		t.Fatalf("reason = %q, want %q", reason, ReasonLocked)
	}
	if store.onlyBlob(t) != before || store.writes() != 1 {
		t.Fatal("a locked boot modified the stored key")
	}
}

// TestResolveAccount_WrongPassphraseIsTheSameRefusalTwice is the lock screen's
// contract: a wrong guess is repeatable, changes nothing, and is distinguishable
// from "this device has no account" (which is the create screen, not a re-ask).
func TestResolveAccount_WrongPassphraseIsTheSameRefusalTwice(t *testing.T) {
	store := &memKeyStore{}
	if _, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store); err != nil {
		t.Fatalf("setup: %v", err)
	}
	before := store.onlyBlob(t)

	for attempt := 1; attempt <= 2; attempt++ {
		answer, err := resolveAccount(accountRequest{Password: "not the passphrase, but close-ish"}, store)
		if reason := AccountReason(err); reason != ReasonWrongPassphrase {
			t.Fatalf("attempt %d: reason = %q, want %q", attempt, reason, ReasonWrongPassphrase)
		}
		if answer.Identity != nil || answer.Mnemonic != "" {
			t.Fatalf("attempt %d: a wrong passphrase produced an identity anyway", attempt)
		}
	}
	if store.onlyBlob(t) != before || store.writes() != 1 {
		t.Fatal("failed unlocks changed the stored key")
	}
	// And the key still works for the right passphrase — a wrong guess must not
	// be self-destructing, however tempting that is to promise a user.
	if _, err := resolveAccount(accountRequest{Password: testPassphrase}, store); err != nil {
		t.Fatalf("the key stopped working for its real passphrase: %v", err)
	}
}

// TestResolveAccount_LegacyPlaintextIsNamedAndRefused is the demand in the
// ticket's own words: "refused with a clear message naming the file, never
// silently overwritten or ignored".
func TestResolveAccount_LegacyPlaintextIsNamedAndRefused(t *testing.T) {
	const legacyPath = "/var/lib/hyfae/identity.mnemonic"
	store := &memKeyStore{legacy: legacyPath}

	_, err := resolveAccount(accountRequest{}, store)
	if reason := AccountReason(err); reason != ReasonLegacyPlaintext {
		t.Fatalf("reason = %q, want %q", reason, ReasonLegacyPlaintext)
	}
	if !strings.Contains(err.Error(), legacyPath) {
		t.Errorf("the refusal does not name the file: %v", err)
	}
	// "Never silently overwritten": the refusal is the whole of what the policy
	// does with the plaintext key. It does not read it (there is no code path
	// that can), and it does not delete it either — deleting a user's only copy
	// of a key, on a boot they did not ask to be destructive, is worse than
	// leaving a file they can remove once they have sealed the words.
	if store.writes() != 0 {
		t.Fatal("a legacy refusal wrote to the key store")
	}
}

// TestResolveAccount_LegacyFileSurvivesACreate: choosing "create" while an
// unsealed key is on disk is allowed (the device may hold a new account), but
// the answer keeps naming the old file so the UI can go on telling the user it
// is there and unprotected. Ignored is the failure mode, not inconvenient.
func TestResolveAccount_LegacyFileSurvivesACreate(t *testing.T) {
	const legacyPath = "/var/lib/hyfae/identity.mnemonic"
	store := &memKeyStore{legacy: legacyPath}

	answer, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if answer.LegacyPlaintext != legacyPath {
		t.Fatalf("LegacyPlaintext = %q, want the unsealed file kept visible to the UI", answer.LegacyPlaintext)
	}
}

// TestResolveAccount_ASecondAccountJoinsRatherThanReplacesTheFirst is what the
// oldest rule in this file became under multi-account (ticket 02): a device may
// hold several accounts, so a second create is a second slot alongside the
// first, not a collision. What the rule still guards is the key itself — a key
// that already lives here is never re-seated, however it is offered again.
func TestResolveAccount_ASecondAccountJoinsRatherThanReplacesTheFirst(t *testing.T) {
	store := &memKeyStore{}
	first, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store)
	if err != nil {
		t.Fatalf("setup: %v", err)
	}
	before := store.onlyBlob(t)

	second, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store)
	if err != nil {
		t.Fatalf("a second create on an occupied device: %v", err)
	}
	if second.Identity.Signer.Pubkey() == first.Identity.Signer.Pubkey() {
		t.Fatal("two independent creates produced the same key — the RNG is not the account source")
	}
	if store.blobFor(first.Identity.Signer.Pubkey()) != before || store.writes() != 2 {
		t.Fatal("a second create moved the first account's envelope — replacing an identity is the most destructive thing this code can do")
	}

	// What account-exists guards now: the key, not the device. Offering the SAME
	// account again — its own phrase back at the restore screen — is the
	// collision that must still refuse, and refuse before sealing.
	_, err = resolveAccount(accountRequest{Password: testPassphrase, Restore: first.Mnemonic}, store)
	if reason := AccountReason(err); reason != ReasonAccountExists {
		t.Fatalf("re-restoring the first account's phrase: reason = %q, want %q", reason, ReasonAccountExists)
	}
	if store.writes() != 2 || store.blobFor(first.Identity.Signer.Pubkey()) != before {
		t.Fatal("a refused restore re-sealed the account that was already there")
	}
}

func TestResolveAccount_RestoreAdoptsTheTypedPhrase(t *testing.T) {
	store := &memKeyStore{}

	answer, err := resolveAccount(accountRequest{Password: testPassphrase, Restore: fixtureMnemonic}, store)
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if got := answer.Identity.Signer.Pubkey(); got != fixturePubkey {
		t.Fatalf("restored %s, want the key this phrase derives (%s)", got, fixturePubkey)
	}
	if store.writes() != 1 {
		t.Fatalf("writes = %d, want 1: a restored phrase must be sealed, not kept in the clear", store.writes())
	}
	if strings.Contains(store.onlyBlob(t), fixtureMnemonic) {
		t.Fatal("the restore path stored the phrase unsealed")
	}

	// And the next boot unlocks to the same key, which is the whole promise that
	// typing words into a device was worth it.
	again, err := resolveAccount(accountRequest{Password: testPassphrase}, store)
	if err != nil {
		t.Fatalf("unlock after restore: %v", err)
	}
	if again.Identity.Signer.Pubkey() != fixturePubkey {
		t.Fatalf("unlock after restore gave %s", again.Identity.Signer.Pubkey())
	}
}

// TestResolveAccount_RestoreRejectsGarbageWithoutEchoingIt covers both halves
// of a mistyped phrase: the reason the screen needs, and not leaking the typed
// words into a log line that a bug report will carry. (A half-typed phrase is
// still somebody's key material in progress.)
func TestResolveAccount_RestoreRejectsGarbageWithoutEchoingIt(t *testing.T) {
	store := &memKeyStore{}

	typed := "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon banana"
	_, err := resolveAccount(accountRequest{Password: testPassphrase, Restore: typed}, store)
	if reason := AccountReason(err); reason != ReasonBadMnemonic {
		t.Fatalf("reason = %q, want %q", reason, ReasonBadMnemonic)
	}
	if strings.Contains(err.Error(), "banana") {
		t.Errorf("the refusal echoed the typed phrase: %v", err)
	}
	if store.writes() != 0 {
		t.Fatal("a rejected phrase was stored anyway")
	}
}

func TestResolveAccount_CreateRefusesAWeakPassphrase(t *testing.T) {
	store := &memKeyStore{}

	_, err := resolveAccount(accountRequest{Password: "shorty", CreateAccount: true}, store)
	if reason := AccountReason(err); reason != ReasonWeakPassphrase {
		t.Fatalf("reason = %q, want %q", reason, ReasonWeakPassphrase)
	}
	if store.writes() != 0 {
		t.Fatal("an account was created behind a passphrase the UI should never have accepted")
	}
}

// TestResolveAccount_ABlobThatIsNotABlobIsNotAWrongPassphrase separates "you
// typed the wrong thing" (re-ask) from "the file is not a key" (report it,
// recover from the phrase). Collapsing the two would send a user with a corrupt
// file back to a passphrase field forever.
func TestResolveAccount_ABlobThatIsNotABlobIsNotAWrongPassphrase(t *testing.T) {
	for name, blob := range map[string]string{
		"plaintext":      "not a sealed key at all",
		"wrong kdf":      `{"v":1,"kdf":"scrypt","t":2,"m":65536,"p":1,"keyLen":32,"salt":"AA==","nonce":"AA==","ct":"AA=="}`,
		"hostile cost":   `{"v":1,"kdf":"argon2id","t":2,"m":99999999,"p":1,"keyLen":32,"salt":"AA==","nonce":"AA==","ct":"AA=="}`,
		"empty object":   `{}`,
		"truncated json": `{"v":1,"kd`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := resolveAccount(accountRequest{Password: testPassphrase}, slotBackedStore("deadbeef", blob))
			if reason := AccountReason(err); reason != ReasonCorruptKey {
				t.Fatalf("reason = %q, want %q (err %v)", reason, ReasonCorruptKey, err)
			}
		})
	}
}

func TestResolveAccount_AStoreThatWillNotReadIsNotTheUsersFault(t *testing.T) {
	store := slotBackedStore("deadbeef", `{"v":1}`)
	store.loadErr = errors.New("i/o error")
	_, err := resolveAccount(accountRequest{Password: testPassphrase}, store)
	if reason := AccountReason(err); reason != ReasonStorage {
		t.Fatalf("reason = %q, want %q", reason, ReasonStorage)
	}
}

// TestAccountReasonDefaultsToStrayErrors is the contract the ABI's Reason field
// depends on: every boot failure carries a reason, including the ones that
// predate this ticket, so a screen never branches on an empty string.
func TestAccountReasonDefaultsToStrayErrors(t *testing.T) {
	if got := AccountReason(errors.New("something else entirely")); got != ReasonStorage {
		t.Fatalf("AccountReason(stray) = %q, want %q", got, ReasonStorage)
	}
	if got := AccountReason(nil); got != ReasonStorage {
		t.Fatalf("AccountReason(nil) = %q, want %q", got, ReasonStorage)
	}
	// Wrapped, too: initFailed wraps before the ABI reads it.
	wrapped := errors.Join(errors.New("context"), accountFail(ReasonLocked, "hyfae: sealed"))
	if got := AccountReason(wrapped); got != ReasonLocked {
		t.Fatalf("AccountReason(wrapped accountError) = %q, want %q", got, ReasonLocked)
	}
}

// --- Slot selection (multi-account ticket 02) ---------------------------------

// TestResolveAccount_SeveralSlotsAndNoNameIsThePicker is the gate's choose screen
// arriving at the policy: a device holding several accounts and a boot that named
// none is answered with the picker reason, not a guess (guessing would re-seat
// the session on an account the user did not pick) and not a lock screen (which
// account would it lock?).
func TestResolveAccount_SeveralSlotsAndNoNameIsThePicker(t *testing.T) {
	store := &memKeyStore{}
	for i := 0; i < 2; i++ {
		if _, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store); err != nil {
			t.Fatalf("setup create %d: %v", i, err)
		}
	}

	_, err := resolveAccount(accountRequest{Password: testPassphrase}, store)
	if reason := AccountReason(err); reason != ReasonChooseAccount {
		t.Fatalf("reason = %q, want %q", reason, ReasonChooseAccount)
	}
	// No slot was opened or touched answering that: the picker reads the list,
	// it does not try passphrases against everything in it.
	if store.writes() != 2 {
		t.Fatalf("writes = %d, want the two setup writes and no more", store.writes())
	}
}

// TestResolveAccount_ANamedSlotIsTheOneThatUnlocks is the picker's tap coming
// back: the boot names an account, and that account - not the newest, not the
// first - is the one the passphrase opens. Both spellings have to work, because
// both halves of the UI carry one: the picker's rows know the full pubkey, the
// native bootstrap's config knows the slot's short name.
func TestResolveAccount_ANamedSlotIsTheOneThatUnlocks(t *testing.T) {
	store := &memKeyStore{}
	if _, err := resolveAccount(accountRequest{Password: testPassphrase, Restore: fixtureMnemonic}, store); err != nil {
		t.Fatalf("setup restore: %v", err)
	}
	first, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store)
	if err != nil {
		t.Fatalf("setup create: %v", err)
	}
	if len(store.slots) != 2 {
		t.Fatalf("setup: slots = %d, want 2", len(store.slots))
	}

	byPubkey, err := resolveAccount(accountRequest{Password: testPassphrase, TargetPubkey: fixturePubkey}, store)
	if err != nil {
		t.Fatalf("unlock by full pubkey: %v", err)
	}
	if byPubkey.Identity.Signer.Pubkey() != fixturePubkey {
		t.Fatalf("unlock by full pubkey gave %s", byPubkey.Identity.Signer.Pubkey())
	}
	byShort, err := resolveAccount(accountRequest{Password: testPassphrase, TargetPubkey: slotKey(fixturePubkey)}, store)
	if err != nil {
		t.Fatalf("unlock by slot key: %v", err)
	}
	if byShort.Identity.Signer.Pubkey() != fixturePubkey {
		t.Fatalf("unlock by slot key gave %s", byShort.Identity.Signer.Pubkey())
	}
	// The one-slot convenience did not become a rule: the other account is
	// still there, unopened, and asking for nothing still asks the picker.
	if store.blobFor(first.Identity.Signer.Pubkey()) == "" {
		t.Fatal("the unnamed account's envelope went away")
	}
}

// TestResolveAccount_ANameNothingAnswersToResendsThePicker is the stale tap:
// the slot went away between the listing and the choice, which the refuse-and-
// re-read shape of the picker handles if the reason is its own.
func TestResolveAccount_ANameNothingAnswersToResendsThePicker(t *testing.T) {
	store := &memKeyStore{}
	if _, err := resolveAccount(accountRequest{Password: testPassphrase, CreateAccount: true}, store); err != nil {
		t.Fatalf("setup: %v", err)
	}

	_, err := resolveAccount(accountRequest{Password: testPassphrase, TargetPubkey: "00000000"}, store)
	if reason := AccountReason(err); reason != ReasonNoSuchAccount {
		t.Fatalf("reason = %q, want %q", reason, ReasonNoSuchAccount)
	}
}

// TestResolveAccount_ASlotWithNoEnvelopeIsStorageTrouble is the interrupted
// create surfacing honestly: the directory exists (the picker offers the
// account) but the envelope behind it does not, and no passphrase fixes that,
// so it is none of the passphrase reasons.
func TestResolveAccount_ASlotWithNoEnvelopeIsStorageTrouble(t *testing.T) {
	_, err := resolveAccount(accountRequest{Password: testPassphrase}, slotBackedStore("deadbeef", ""))
	if reason := AccountReason(err); reason != ReasonStorage {
		t.Fatalf("reason = %q, want %q", reason, ReasonStorage)
	}
}

// The reason strings themselves are pinned in pkg/v3/account, where they are
// written: the constants above are aliases, so pinning them here would only prove
// that an alias equals itself.

// --- NIP-49 import (key-custody ticket 01, ADR 0040) -------------------------

// exportPassword is the backup's own password: a different string from
// testPassphrase on purpose, because the two being different is the design, and a
// test that reused them could not tell a wiring mistake from a policy.
const exportPassword = "the backup's own password"

// backupOf makes a NIP-49 export of a mnemonic's derived key at the cheapest cost
// the format allows. These tests are about which door a boot came through and what
// a refusal leaves behind; pkg/ncryptsec's own suite is where the real NIP-49
// vector is paid for.
func backupOf(t *testing.T, mnemonic, password string) (string, string) {
	t.Helper()
	hexKey, err := identity.PrivateKeyFromMnemonic(mnemonic)
	if err != nil {
		t.Fatalf("derive the fixture key: %v", err)
	}
	priv, err := hex.DecodeString(hexKey)
	if err != nil {
		t.Fatalf("decode the fixture key: %v", err)
	}
	backup, err := ncryptsec.EncryptAtLogN(priv, password, 6)
	if err != nil {
		t.Fatalf("encrypt the fixture backup: %v", err)
	}
	return backup, hexKey
}

func TestResolveAccount_ImportsAnEncryptedBackupAsThisAccountsKey(t *testing.T) {
	store := &memKeyStore{}
	backup, hexKey := backupOf(t, fixtureMnemonic, exportPassword)

	answer, err := resolveAccount(accountRequest{
		Password: testPassphrase, Ncryptsec: backup, NcryptsecPassword: exportPassword,
	}, store)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if got := answer.Identity.Signer.Pubkey(); got != fixturePubkey {
		t.Fatalf("imported %s, want the key the fixture phrase derives (%s)", got, fixturePubkey)
	}
	// The absence is the finding, not an omission: a NIP-49 export carries a key
	// and never the seed the words come from, so reveal must refuse on this
	// account for the rest of its life rather than show a phrase it was not given.
	if answer.Mnemonic != "" {
		t.Fatalf("an imported account reported a phrase %q; it has none", answer.Mnemonic)
	}
	// And the envelope has to be re-sealable from what it actually holds, or the
	// passphrase-change form would refuse an account that plainly has one.
	if answer.SealedContent != hexKey {
		t.Fatal("the envelope content of an imported account is not the imported key")
	}
	if store.writes() != 1 {
		t.Fatalf("writes = %d, want exactly one (the re-sealed envelope)", store.writes())
	}
	for _, secret := range []string{hexKey, backup, exportPassword} {
		if strings.Contains(store.onlyBlob(t), secret) {
			t.Fatalf("the stored envelope leaks %q", secret)
		}
	}
}

// TestResolveAccount_AWrongBackupPasswordOpensNothingAndStoresNothing is the
// half of the import that a user hits first: they paste the backup, type the
// password from the same password manager, and get it wrong. The reason is its
// own so the screen re-asks the backup's box and not the device's, and nothing is
// written — a refused import must leave the device exactly as locked as it was.
func TestResolveAccount_AWrongBackupPasswordOpensNothingAndStoresNothing(t *testing.T) {
	store := &memKeyStore{}
	backup, _ := backupOf(t, fixtureMnemonic, exportPassword)

	_, err := resolveAccount(accountRequest{
		Password: testPassphrase, Ncryptsec: backup, NcryptsecPassword: "not the backup's password",
	}, store)
	if reason := AccountReason(err); reason != ReasonWrongExportPassword {
		t.Fatalf("reason = %q, want %q", reason, ReasonWrongExportPassword)
	}
	if store.writes() != 0 {
		t.Fatalf("writes = %d after a refused import, want 0", store.writes())
	}

	// The refusal order, pinned from the other side: with *both* fields wrong, the
	// backup's password wins, because the field that gates the import is the one
	// worth failing on (changeAccountPassphrase's rule, inherited). Send the right
	// backup password with the same weak device passphrase and the answer flips to
	// weak-passphrase below — the pair is what pins the order, either one alone
	// would pass with the checks in either sequence.
	_, err = resolveAccount(accountRequest{
		Password: "x", Ncryptsec: backup, NcryptsecPassword: "not the backup's password",
	}, store)
	if reason := AccountReason(err); reason != ReasonWrongExportPassword {
		t.Fatalf("reason = %q, want the gate to fail before the passphrase is judged", reason)
	}

	// And with the gate satisfied, the passphrase is judged: a backup that opens
	// must not smuggle an account onto a device behind a one-character passphrase.
	_, err = resolveAccount(accountRequest{
		Password: "x", Ncryptsec: backup, NcryptsecPassword: exportPassword,
	}, store)
	if reason := AccountReason(err); reason != ReasonWeakPassphrase {
		t.Fatalf("reason = %q, want %q once the backup itself opens", reason, ReasonWeakPassphrase)
	}
	if store.writes() != 0 {
		t.Fatalf("writes = %d after two refused imports, want 0", store.writes())
	}
}

// TestResolveAccount_AMalformedBackupIsCorruptRatherThanWrongPassword keeps the
// two refusals apart: "type it again" against a blob that no password will ever
// open is the failure that makes people give up on a backup they can still re-
// export.
func TestResolveAccount_AMalformedBackupIsCorruptRatherThanWrongPassword(t *testing.T) {
	store := &memKeyStore{}
	backup, _ := backupOf(t, fixtureMnemonic, exportPassword)

	for name, offered := range map[string]string{
		"not bech32 at all": "hello world",
		"wrong prefix":      strings.Replace(backup, "ncryptsec1", "bc1q", 1),
		"truncated":         backup[:len(backup)-12],
		"empty-ish":         "ncryptsec1",
	} {
		_, err := resolveAccount(accountRequest{
			Password: testPassphrase, Ncryptsec: offered, NcryptsecPassword: exportPassword,
		}, store)
		if reason := AccountReason(err); reason != ReasonCorruptKey {
			t.Errorf("%s: reason = %q, want %q", name, reason, ReasonCorruptKey)
		}
	}
	if store.writes() != 0 {
		t.Fatalf("writes = %d after four refused imports, want 0", store.writes())
	}
}

// TestResolveAccount_AnImportNeverReplacesAnExistingAccount: an import is a
// third way to offer a key this device already holds, and the answer is the
// same as a restore's — the key lives here already; re-seat nothing. With
// slots (ticket 02) the collision is keyed by the account, not the device, so
// the setup imports the backup first and the test offers that same backup
// again.
func TestResolveAccount_AnImportNeverReplacesAnExistingAccount(t *testing.T) {
	store := &memKeyStore{}
	backup, _ := backupOf(t, fixtureMnemonic, exportPassword)
	if _, err := resolveAccount(accountRequest{
		Password: testPassphrase, Ncryptsec: backup, NcryptsecPassword: exportPassword,
	}, store); err != nil {
		t.Fatalf("setup import: %v", err)
	}
	before := store.onlyBlob(t)

	_, err := resolveAccount(accountRequest{
		Password: testPassphrase, Ncryptsec: backup, NcryptsecPassword: exportPassword,
	}, store)
	if reason := AccountReason(err); reason != ReasonAccountExists {
		t.Fatalf("reason = %q, want %q", reason, ReasonAccountExists)
	}
	if store.writes() != 1 || store.onlyBlob(t) != before {
		t.Fatal("a refused import re-sealed the account that was already there")
	}
}

// TestResolveAccount_AnImportedAccountUnlocksLikeAnyOther is the unlock side of the
// envelope holding a key instead of a phrase — the one place that had to learn the
// difference, and the one that would strand an imported account on its own device
// if it were wrong.
func TestResolveAccount_AnImportedAccountUnlocksLikeAnyOther(t *testing.T) {
	store := &memKeyStore{}
	backup, _ := backupOf(t, fixtureMnemonic, exportPassword)
	imported, err := resolveAccount(accountRequest{
		Password: testPassphrase, Ncryptsec: backup, NcryptsecPassword: exportPassword,
	}, store)
	if err != nil {
		t.Fatalf("import: %v", err)
	}

	unlocked, err := resolveAccount(accountRequest{Password: testPassphrase}, store)
	if err != nil {
		t.Fatalf("unlock an imported account: %v", err)
	}
	if unlocked.Identity.Signer.Pubkey() != imported.Identity.Signer.Pubkey() {
		t.Fatalf("unlock gave %s, want the imported key %s",
			unlocked.Identity.Signer.Pubkey(), imported.Identity.Signer.Pubkey())
	}
	if unlocked.Mnemonic != "" {
		t.Fatalf("an unlock of an imported account produced a phrase %q", unlocked.Mnemonic)
	}
	if unlocked.Blob != store.onlyBlob(t) {
		t.Fatal("the unlocked answer does not name the envelope it came from, so changePassword would refuse it")
	}
}
