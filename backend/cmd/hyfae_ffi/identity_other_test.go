//go:build !js

package main

// The native half of user-testing ticket 05: what a sealed key looks like on a
// filesystem, and what the composition root does when the filesystem also holds
// an older, unsealed one.
//
// Tagged, because the browser twin has no filesystem to inspect — its half is
// the config in and the global out, exercised by the policy tests in
// account_test.go and, at the tier boundary, by the wasm widget tests.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
)

// TestAccountFor_PersistsTheSameIdentityAcrossBoots is what
// TestLoadOrGenerateIdentity_PersistsAcrossCalls asserted before keys were
// sealed; the property did not change, the path to it did — the second boot
// brings a passphrase and no create flag, which is what an app launch looks
// like.
func TestAccountFor_PersistsTheSameIdentityAcrossBoots(t *testing.T) {
	dir := t.TempDir()

	first, err := accountFor(engineConfigSpec{DataDir: dir, CreateAccount: true, Password: testPassphrase})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	second, err := accountFor(engineConfigSpec{DataDir: dir, Password: testPassphrase})
	if err != nil {
		t.Fatalf("unlock: %v", err)
	}

	if first.Identity.Signer.Pubkey() != second.Identity.Signer.Pubkey() {
		t.Fatalf("pubkeys differ across boots (%s vs %s), want the sealed key reloaded rather than a fresh identity generated each launch",
			first.Identity.Signer.Pubkey(), second.Identity.Signer.Pubkey())
	}

	// And a second device — read as a second data directory, which is the only
	// isolation this tier has — gets its own key.
	other, err := accountFor(engineConfigSpec{DataDir: t.TempDir(), CreateAccount: true, Password: testPassphrase})
	if err != nil {
		t.Fatalf("create (other dir): %v", err)
	}
	if other.Identity.Signer.Pubkey() == first.Identity.Signer.Pubkey() {
		t.Fatal("two separate, empty data directories produced the same identity — mnemonics are not random, or a fixture leaked")
	}
}

// TestSealedKeyFileIsOwnerReadableAndCarriesNoPhrase checks the two things a
// file can actually get wrong here: who can read it, and what is in it.
func TestSealedKeyFileIsOwnerReadableAndCarriesNoPhrase(t *testing.T) {
	dir := t.TempDir()

	answer, err := accountFor(engineConfigSpec{DataDir: dir, CreateAccount: true, Password: testPassphrase})
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	path := filepath.Join(dir, sealedKeyFileName)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("the account was not written where this build says it writes it (%s): %v", path, err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("mode = %o, want 0600 — this file is the account, once sealed by a passphrase that can be guessed", mode)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Errorf("mode %o grants group or other access", info.Mode().Perm())
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	if strings.Contains(string(raw), answer.Mnemonic) {
		t.Fatal("the file on disk contains the recovery phrase")
	}
	if _, err := sealedkey.Open(string(raw), testPassphrase); err != nil {
		t.Fatalf("what was written does not open with the passphrase it was sealed under: %v", err)
	}
}

// TestPersistCreatesTheDirectoryOwnerOnly covers the half the test above cannot:
// t.TempDir() exists before the store runs, so only a store that has to build
// its own directory can be caught choosing 0755 for it.
func TestPersistCreatesTheDirectoryOwnerOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "hyfae-data")

	if err := newFileKeyStore(dir).Persist(`{"v":1}`); err != nil {
		t.Fatalf("Persist into a missing directory: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o700 {
		t.Errorf("created data directory with mode %o, want 0700", mode)
	}
}

// TestFileKeyStore_WriteLeavesNoTempFile is the cheap half of atomicity — the
// half a test can see. The other half (a crash between write and rename never
// installs a truncated key) is the reason for the temp+rename at all and is
// argued in Persist's comment rather than simulated here: nothing in a unit test
// can kill the process mid-call.
func TestFileKeyStore_WriteLeavesNoTempFile(t *testing.T) {
	dir := t.TempDir()
	store := newFileKeyStore(dir)

	for i := 0; i < 3; i++ {
		if err := store.Persist(`{"v":1,"note":"revision"}`); err != nil {
			t.Fatalf("Persist %d: %v", i, err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("data directory holds %v, want exactly the sealed key: a leftover .tmp is a key write that did not finish", names)
	}
	if got, _ := store.Load(); got != `{"v":1,"note":"revision"}` {
		t.Fatalf("Load = %q after three writes, want the last one", got)
	}
}

// TestFileKeyStore_LegacyNamesTheFileWithoutReadingIt pins the refusal's
// precondition: the path is reported because a file is there and non-empty, and
// the bytes are never consulted — so a refusal cannot depend on being able to
// parse (or survive) the very key it declines to use.
func TestFileKeyStore_LegacyNamesTheFileWithoutReadingIt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, legacyMnemonicFileName)
	const contents = "this is not a mnemonic, and this build must never find out"
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("seed legacy file: %v", err)
	}

	store := newFileKeyStore(dir)
	if got := store.Legacy(); got != path {
		t.Fatalf("Legacy() = %q, want %q", got, path)
	}

	// An empty leftover is not a key. Without this, a file created by an
	// interrupted first boot would lock a fresh device out of its own setup
	// screen with a message about a key that holds nothing.
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatalf("truncate legacy file: %v", err)
	}
	if got := newFileKeyStore(dir).Legacy(); got != "" {
		t.Fatalf("Legacy() = %q for an empty file, want \"\" — a zero-length leftover is not an account", got)
	}
}

// TestAccountFor_RefusesALegacyKeyAndLeavesItAlone is the ticket's demand
// exercised against the real file rather than the fake store: booting a device
// that still holds the pre-ticket-05 plaintext key must stop, name the path, and
// change nothing.
func TestAccountFor_RefusesALegacyKeyAndLeavesItAlone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, legacyMnemonicFileName)
	if err := os.WriteFile(path, []byte(fixtureMnemonic), 0o600); err != nil {
		t.Fatalf("seed legacy file: %v", err)
	}

	_, err := accountFor(engineConfigSpec{DataDir: dir})
	if reason := AccountReason(err); reason != ReasonLegacyPlaintext {
		t.Fatalf("reason = %q, want %q", reason, ReasonLegacyPlaintext)
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("the refusal does not name the file a user has to act on: %v", err)
	}

	raw, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatalf("the legacy file disappeared: %v", readErr)
	}
	if string(raw) != fixtureMnemonic {
		t.Error("the legacy file was modified")
	}
	if _, statErr := os.Stat(filepath.Join(dir, sealedKeyFileName)); statErr == nil {
		t.Error("a refused boot created a sealed key next to the one it refused to adopt")
	}
}

// TestAccountFor_IgnoresKeyMaterialInTheConfigOnNative is the reason
// identity_other.go has always given for ignoring the config, kept honest now
// that the config carries three kinds of key material instead of one: the file
// under DataDir is the only source of this device's account, so a caller cannot
// smuggle in a different one — and, more usefully, a bug in the browser-tier
// plumbing cannot make a native build adopt a key it was never given authority
// over.
func TestAccountFor_IgnoresKeyMaterialInTheConfigOnNative(t *testing.T) {
	dir := t.TempDir()

	// A perfectly usable sealed blob, offered through the config to an empty
	// device. Native must say "no account here", not "welcome back".
	sealed, err := sealedkey.Seal(fixtureMnemonic, testPassphrase)
	if err != nil {
		t.Fatalf("seal fixture: %v", err)
	}
	_, err = accountFor(engineConfigSpec{DataDir: dir, Password: testPassphrase, SealedKey: sealed})
	if reason := AccountReason(err); reason != ReasonNoAccount {
		t.Fatalf("reason = %q, want %q (the config is not this tier's storage)", reason, ReasonNoAccount)
	}

	// Same for a phrase in the mnemonic field, including on the create path:
	// create means "generate", never "adopt whatever the host was holding".
	answer, err := accountFor(engineConfigSpec{DataDir: dir, CreateAccount: true, Password: testPassphrase, Mnemonic: fixtureMnemonic})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if answer.Identity.Signer.Pubkey() == fixturePubkey {
		t.Fatal("a native create adopted the config's mnemonic — the second source of truth this file exists to prevent")
	}
}

// TestAccountFor_AKeyFileThatWillNotReadIsAStorageFailure keeps a filesystem
// problem out of the passphrase vocabulary: a key that cannot be read must not
// send the user to a field they will type correctly forever.
func TestAccountFor_AKeyFileThatWillNotReadIsAStorageFailure(t *testing.T) {
	dir := t.TempDir()
	// A directory where a file belongs: ReadFile fails with EISDIR, which is
	// not "not found" and so must not be reported as an empty device.
	if err := os.Mkdir(filepath.Join(dir, sealedKeyFileName), 0o700); err != nil {
		t.Fatalf("seed: %v", err)
	}

	_, err := accountFor(engineConfigSpec{DataDir: dir, Password: testPassphrase})
	if reason := AccountReason(err); reason != ReasonStorage {
		t.Fatalf("reason = %q, want %q", reason, ReasonStorage)
	}
}

// openAccountForTest puts the process into the state a passphrase change happens
// in: an account opened by the boot and installed as this cycle's account, which
// is what the custody handle reads. Returns the answer the boot produced.
func openAccountForTest(t *testing.T, dir string, create bool, passphrase string) accountAnswer {
	t.Helper()

	answer, err := accountFor(engineConfigSpec{DataDir: dir, CreateAccount: create, Password: passphrase})
	if err != nil {
		t.Fatalf("accountFor: %v", err)
	}
	lifecycleMu.Lock()
	currentAccount = answer
	lifecycleMu.Unlock()
	// forgetAccount is the production logout path, so the cleanup leaves the
	// package as the next test expects to find it rather than holding a phrase
	// across test boundaries.
	t.Cleanup(forgetAccount)
	return answer
}

// TestCustody_ChangePassphraseChangesThePassphraseAndNothingElse is the password
// change reached the way identity.changePassword reaches it: the account must
// survive it, the old passphrase must stop working, and the native tier must hand
// nothing back (there is no host that needs the blob — the file is the storage,
// and it was just rewritten).
func TestCustody_ChangePassphraseChangesThePassphraseAndNothingElse(t *testing.T) {
	dir := t.TempDir()
	const newPassphrase = "an entirely different set of words"

	first := openAccountForTest(t, dir, true, testPassphrase)

	handBack, err := accountCustody{dataDir: dir}.ChangePassphrase(testPassphrase, newPassphrase)
	if err != nil {
		t.Fatalf("change: %v", err)
	}
	if handBack != "" {
		t.Errorf("native change handed back %q, want \"\": this tier stores its own key", handBack)
	}

	after, err := accountFor(engineConfigSpec{DataDir: dir, Password: newPassphrase})
	if err != nil {
		t.Fatalf("unlock with the new passphrase: %v", err)
	}
	if after.Identity.Signer.Pubkey() != first.Identity.Signer.Pubkey() {
		t.Fatalf("a password change changed the identity (%s -> %s) — it re-seals a key, it does not replace it",
			first.Identity.Signer.Pubkey(), after.Identity.Signer.Pubkey())
	}

	if _, err := accountFor(engineConfigSpec{DataDir: dir, Password: testPassphrase}); AccountReason(err) != ReasonWrongPassphrase {
		t.Fatalf("the old passphrase still opens the account: %v", err)
	}

	// The old blob is gone, not appended to: two live envelopes for one account
	// is how a "changed" password keeps working under the old phrase.
	raw, err := os.ReadFile(filepath.Join(dir, sealedKeyFileName))
	if err != nil {
		t.Fatalf("read key file: %v", err)
	}
	if _, _, _, err := sealedkey.Params(string(raw)); err != nil {
		t.Fatalf("the installed blob is not a sealed key: %v", err)
	}
}

// TestCustody_ChangePassphraseVerifiesTheCurrentPassphrase is the reason the form
// asks for the current passphrase at all: an unlocked app on an unlocked phone must
// not be able to re-key the account on one tap. Nothing may change on the refusal,
// and the account must still open with the phrase the user did not type.
func TestCustody_ChangePassphraseVerifiesTheCurrentPassphrase(t *testing.T) {
	dir := t.TempDir()
	const newPassphrase = "a passphrase typed over a wrong one"

	openAccountForTest(t, dir, true, testPassphrase)
	before, err := os.ReadFile(filepath.Join(dir, sealedKeyFileName))
	if err != nil {
		t.Fatalf("read key file: %v", err)
	}

	custody := accountCustody{dataDir: dir}
	if _, err := custody.ChangePassphrase("not the passphrase", newPassphrase); AccountReason(err) != ReasonWrongPassphrase {
		t.Fatalf("reason = %q, want %q", AccountReason(err), ReasonWrongPassphrase)
	}

	after, err := os.ReadFile(filepath.Join(dir, sealedKeyFileName))
	if err != nil {
		t.Fatalf("read key file after the refusal: %v", err)
	}
	if string(after) != string(before) {
		t.Fatal("a refused change rewrote the key")
	}
	if _, err := accountFor(engineConfigSpec{DataDir: dir, Password: testPassphrase}); err != nil {
		t.Fatalf("the account stopped opening with its real passphrase: %v", err)
	}
	// The new passphrase must not have been installed by the failed attempt
	// either — a half-applied change is worse than either outcome.
	if _, err := accountFor(engineConfigSpec{DataDir: dir, Password: newPassphrase}); AccountReason(err) != ReasonWrongPassphrase {
		t.Fatalf("the unapplied new passphrase opens the account: %v", err)
	}
}

// TestCustody_ChangePassphraseVerifiesAgainstTheInstalledEnvelope pins what
// recordSealedKey is for. A second change checks its current passphrase against the
// envelope that is now on disk, not the one this process booted from; if the
// in-memory blob were left behind, the user typing the right words would be told
// they were wrong, by a program that had just written the file it was comparing
// against.
func TestCustody_ChangePassphraseVerifiesAgainstTheInstalledEnvelope(t *testing.T) {
	dir := t.TempDir()
	const second, third = "the first replacement passphrase", "and then a third set of words"

	openAccountForTest(t, dir, true, testPassphrase)
	custody := accountCustody{dataDir: dir}

	if _, err := custody.ChangePassphrase(testPassphrase, second); err != nil {
		t.Fatalf("first change: %v", err)
	}
	if _, err := custody.ChangePassphrase(testPassphrase, third); AccountReason(err) != ReasonWrongPassphrase {
		t.Fatalf("the superseded passphrase was accepted: %v", err)
	}
	if _, err := custody.ChangePassphrase(second, third); err != nil {
		t.Fatalf("second change: %v", err)
	}
	if _, err := accountFor(engineConfigSpec{DataDir: dir, Password: third}); err != nil {
		t.Fatalf("the account does not open with the last passphrase: %v", err)
	}
}

func TestCustody_ChangePassphraseRefusesAWeakPassphraseWithoutTouchingTheFile(t *testing.T) {
	dir := t.TempDir()
	answer := openAccountForTest(t, dir, true, testPassphrase)
	before, err := os.ReadFile(filepath.Join(dir, sealedKeyFileName))
	if err != nil {
		t.Fatalf("read key file: %v", err)
	}

	if _, err := (accountCustody{dataDir: dir}).ChangePassphrase(testPassphrase, "short"); AccountReason(err) != ReasonWeakPassphrase {
		t.Fatalf("reason = %q, want %q", AccountReason(err), ReasonWeakPassphrase)
	}
	after, err := os.ReadFile(filepath.Join(dir, sealedKeyFileName))
	if err != nil {
		t.Fatalf("read key file after the refusal: %v", err)
	}
	if string(after) != string(before) {
		t.Fatal("a refused password change rewrote the key")
	}
	if _, err := accountFor(engineConfigSpec{DataDir: dir, Password: testPassphrase}); err != nil {
		t.Fatalf("the account stopped opening with its real passphrase: %v", err)
	}
	// And the account this process holds is still the one it opened: a refusal
	// that re-sealed in memory would break the next reveal.
	if got := accountSnapshot().Mnemonic; got != answer.Mnemonic {
		t.Fatal("a refused change altered the opened account")
	}
}

// TestCustody_PhraseAnswersForTheOpenAccountOnly is the reveal gate at the level
// below the module: logged out (forgetAccount, which is what ShutdownEngine does)
// there is no phrase to reveal, and an extension-style answer with an identity but
// no mnemonic is reported as "none" rather than as the empty phrase it holds.
func TestCustody_PhraseAnswersForTheOpenAccountOnly(t *testing.T) {
	dir := t.TempDir()
	answer := openAccountForTest(t, dir, true, testPassphrase)

	custody := accountCustody{dataDir: dir}
	if phrase, ok := custody.Phrase(); !ok || phrase != answer.Mnemonic {
		t.Fatalf("Phrase() = (%q, %v) for an open account, want the phrase it opened with", phrase, ok)
	}
	if got := custody.LegacyPlaintext(); got != "" {
		t.Fatalf("LegacyPlaintext() = %q for a device with no legacy key", got)
	}

	forgetAccount()
	if phrase, ok := custody.Phrase(); ok || phrase != "" {
		t.Fatalf("Phrase() = (%q, %v) after logout, want (\"\", false) — a logged-out process must not be able to show the phrase", phrase, ok)
	}
	if _, err := custody.ChangePassphrase(testPassphrase, "a passphrase with no account to change"); err == nil {
		t.Fatal("a passphrase change was accepted with no account open")
	}
}

// TestSealedKeyFileNameIsNotTheLegacyOne guards the one collision that would be
// silent in every test above: if the two names ever became the same string, the
// refusal to read a plaintext key would be a refusal to read the account.
func TestSealedKeyFileNameIsNotTheLegacyOne(t *testing.T) {
	if sealedKeyFileName == legacyMnemonicFileName {
		t.Fatal("the sealed key and the legacy plaintext key share a file name")
	}
	if !strings.HasSuffix(sealedKeyFileName, ".json") {
		t.Errorf("sealed key file %q does not look like the JSON envelope it holds", sealedKeyFileName)
	}
}

// TestLegacyMnemonicFileNameIsWhatAlreadyShips pins the old name to the string
// existing installs wrote. A rename here would make the refusal stop finding the
// file it exists to refuse, and the loss would be invisible: the app would just
// offer a fresh account on a device that has one.
func TestLegacyMnemonicFileNameIsWhatAlreadyShips(t *testing.T) {
	if legacyMnemonicFileName != "identity.mnemonic" {
		t.Fatalf("legacy file name = %q, want \"identity.mnemonic\" — this is what pre-ticket-05 builds wrote", legacyMnemonicFileName)
	}
}

// TestInitEngineBootsAnAccountAndDropsItOnShutdown covers the lifecycle claim
// the ticket makes: an engine comes up behind a passphrase, and logging out
// (ShutdownEngine) takes the opened phrase with it, so the same data directory
// needs the passphrase again.
func TestInitEngineBootsAnAccountAndDropsItOnShutdown(t *testing.T) {
	dir := t.TempDir()
	config, err := json.Marshal(map[string]any{
		"dataDir":       dir,
		"createAccount": true,
		"password":      testPassphrase,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := InitEngine(string(config)); err != nil {
		t.Fatalf("InitEngine: %v", err)
	}
	opened := currentAccount.Mnemonic
	if opened == "" {
		t.Fatal("a booted engine holds no opened account")
	}
	t.Cleanup(ShutdownEngine)

	ShutdownEngine()
	if currentAccount.Mnemonic != "" || currentAccount.Identity != nil {
		t.Fatal("the opened account survived ShutdownEngine — logout would leave a signer reachable in this process")
	}

	// And the device is locked again rather than empty: the reason a second boot
	// without a passphrase gives is "locked", which is what the lock screen
	// branches on.
	retry, err := json.Marshal(map[string]any{"dataDir": dir})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := InitEngine(string(retry)); err == nil {
		t.Fatal("InitEngine booted a sealed key with no passphrase")
	} else if reason := AccountReason(err); reason != ReasonLocked {
		t.Fatalf("reason = %q, want %q", reason, ReasonLocked)
	}

	// With the passphrase it comes back, as the same identity. Note the config
	// has to drop createAccount: the device now has an account, and the policy
	// refuses to create over it (which is the same refusal this test's earlier
	// boot relied on, seen from the other side).
	unlocked, err := json.Marshal(map[string]any{"dataDir": dir, "password": testPassphrase})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := InitEngine(string(unlocked)); err != nil {
		t.Fatalf("re-init with the passphrase: %v", err)
	}
	if currentAccount.Mnemonic != opened {
		t.Fatal("the reopened account is a different identity than the one that booted first")
	}
}

// TestCustody_AnImportedAccountHasNoPhraseButChangesItsPassphrase is the
// consequence pair of a NIP-49 import, on the tier that owns its own key file: the
// account cannot reveal words it was never given, and it can still do everything
// else an account does — including the passphrase change that a guard on Mnemonic
// would have wrongly refused it, stranding the account on this device.
func TestCustody_AnImportedAccountHasNoPhraseButChangesItsPassphrase(t *testing.T) {
	dir := t.TempDir()
	const newPassphrase = "an entirely different set of words"
	backup, _ := backupOf(t, fixtureMnemonic, exportPassword)

	imported, err := accountFor(engineConfigSpec{
		DataDir: dir, Password: testPassphrase,
		Ncryptsec: backup, NcryptsecPassword: exportPassword,
	})
	if err != nil {
		t.Fatalf("import at boot: %v", err)
	}
	if imported.Identity.Signer.Pubkey() != fixturePubkey {
		t.Fatalf("imported %s, want the fixture key %s", imported.Identity.Signer.Pubkey(), fixturePubkey)
	}
	lifecycleMu.Lock()
	currentAccount = imported
	lifecycleMu.Unlock()
	t.Cleanup(forgetAccount)

	// reveal's gate, read the way the settings row reads it: not an empty box, a
	// refusal — there is no phrase, and printing one is not a thing this account
	// can ever do.
	if _, ok := (accountCustody{dataDir: dir}).Phrase(); ok {
		t.Fatal("an account imported from a NIP-49 backup reported a recovery phrase")
	}

	handBack, err := accountCustody{dataDir: dir}.ChangePassphrase(testPassphrase, newPassphrase)
	if err != nil {
		t.Fatalf("an imported account could not change its passphrase: %v", err)
	}
	if handBack != "" {
		t.Errorf("native change handed back %q, want \"\": this tier stores its own key", handBack)
	}

	after, err := accountFor(engineConfigSpec{DataDir: dir, Password: newPassphrase})
	if err != nil {
		t.Fatalf("unlock with the new passphrase: %v", err)
	}
	if after.Identity.Signer.Pubkey() != fixturePubkey {
		t.Fatalf("the change altered the identity (%s) — it re-seals a key, it does not replace it",
			after.Identity.Signer.Pubkey())
	}
	if after.Mnemonic != "" {
		t.Fatalf("a re-seal invented a phrase %q for a key-only account", after.Mnemonic)
	}
	if _, err := accountFor(engineConfigSpec{DataDir: dir, Password: testPassphrase}); AccountReason(err) != ReasonWrongPassphrase {
		t.Fatalf("the old passphrase still opens the account: %v", err)
	}
}

// TestInitEngineAdoptsABackupUnderTheNamesTheHostSends pins the wire rather than
// the policy. Every other import test builds an accountRequest or an
// engineConfigSpec in Go, so none of them crosses the one boundary the app
// actually uses: json.Unmarshal of the config string, where a renamed json tag
// does not fail. It drops the field. A boot whose Ncryptsec silently vanished is
// an ordinary unlock, so on the far side of that boundary a person pastes a
// backup, types its password, and is told the device is locked, with nothing
// anywhere saying the two spellings stopped matching.
//
// The names below are therefore spelled as
// frontend/lib/src/core/ffi/hyfae_engine.dart's BootRequest.toJson spells them,
// and the second half of the test sends one near-miss spelling to record that a
// mismatch is quiet: that is the failure mode this test exists to notice.
func TestInitEngineAdoptsABackupUnderTheNamesTheHostSends(t *testing.T) {
	dir := t.TempDir()
	backup, hexKey := backupOf(t, fixtureMnemonic, exportPassword)

	config, err := json.Marshal(map[string]any{
		"dataDir":           dir,
		"password":          testPassphrase,
		"ncryptsec":         backup,
		"ncryptsecPassword": exportPassword,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := InitEngine(string(config)); err != nil {
		t.Fatalf("InitEngine with the host's spelling: %v", err)
	}
	t.Cleanup(ShutdownEngine)
	if got := currentAccount.Identity.Signer.Pubkey(); got != fixturePubkey {
		t.Fatalf("booted %s, want the key the fixture phrase derives (%s)", got, fixturePubkey)
	}
	if currentAccount.Mnemonic != "" {
		t.Fatalf("the imported account reported a phrase %q; it has none", currentAccount.Mnemonic)
	}
	if currentAccount.SealedContent != hexKey {
		t.Fatal("the engine booted something other than the imported key")
	}
	ShutdownEngine()

	// The same config with the backup under a name the struct does not have, and
	// the import is simply absent: no error about a backup nobody sent, just an
	// empty device. Note that a case slip would NOT be caught here, and is not a
	// hazard either - encoding/json matches a field name case-insensitively when
	// no exact match exists, so "ncryptSec" arrives just as well. Only a renamed
	// key vanishes, which is exactly the change this test has to notice. Pinned as
	// no-account so a future "helpful" refusal that guesses at the intent cannot
	// land here unnoticed either.
	empty := t.TempDir()
	renamed, err := json.Marshal(map[string]any{
		"dataDir":               empty,
		"password":              testPassphrase,
		"encryptedBackup":       backup,
		"encryptedBackupPasswd": exportPassword,
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := InitEngine(string(renamed)); err == nil {
		t.Fatal("a config whose backup field the struct does not know booted an account anyway")
	} else if reason := AccountReason(err); reason != ReasonNoAccount {
		t.Fatalf("reason = %q, want %q: a dropped field reads as a device holding nothing", reason, ReasonNoAccount)
	}
}
