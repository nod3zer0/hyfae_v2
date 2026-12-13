//go:build !js

package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// sealedKeyFileName is where a slot keeps its account: the sealed envelope
// from pkg/sealedkey, never the mnemonic itself. One per slot directory, next
// to the slot record (slotRecordFileName).
const sealedKeyFileName = "identity.sealed.json"

// slotRecordFileName is a slot's picker-facing half: whose key the envelope
// is, and the cached kind-0 fields the locked gate may show (multi-account
// ticket 02, design 01 decision 1). Public data by design - a locked device
// reads exactly this file to list its accounts, which is why the cache is
// written here and the envelope never is.
const slotRecordFileName = "slot.json"

// legacyMnemonicFileName is the pre-ticket-05 location: the mnemonic, in the
// clear, at the data dir's root where it predates slots entirely. This build
// neither reads nor overwrites it; it names it. See resolveAccount for the
// refusal, and the comment on fileKeyStore.Legacy for why the file is left in
// place rather than helpfully deleted.
const legacyMnemonicFileName = "identity.mnemonic"

// fileKeyStore is the native persistence: one directory per account under
// DataDir, named by the slot's eight-char key (multi-account ticket 02;
// before slots, the envelope sat at the root as a single identity.sealed.json
// - the design ticket's "no migration" decision means an old root envelope is
// simply not a slot, and its owner moves it in through the restore screen).
// The config's sealed-key field is deliberately not consulted here - see
// accountFor for why a native build that read two places for one key would be
// a bug waiting to happen.
type fileKeyStore struct {
	dataDir string
}

func newFileKeyStore(dataDir string) keyStore {
	return &fileKeyStore{dataDir: dataDir}
}

func (s *fileKeyStore) slotDir(pubkey8 string) string {
	return filepath.Join(s.dataDir, pubkey8)
}

func (s *fileKeyStore) envelopePath(pubkey8 string) string {
	return filepath.Join(s.slotDir(pubkey8), sealedKeyFileName)
}

func (s *fileKeyStore) recordPath(pubkey8 string) string {
	return filepath.Join(s.slotDir(pubkey8), slotRecordFileName)
}

// isSlotDirName is the whole admission rule for enumerating slots: exactly
// eight lowercase hex chars. Anything else in the data dir - the database,
// the legacy file, a stray backup - is not an account, and a directory that
// fails this test was certainly not written by this store, so it must not be
// offered on the picker either.
func isSlotDirName(name string) bool {
	if len(name) != 8 {
		return false
	}
	_, err := hex.DecodeString(name)
	return err == nil
}

// Slots lists the accounts this device holds, for the picker and for an
// unlock's chooseSlot. A slot with no readable record still counts (its
// envelope may be there from a create interrupted between the two writes):
// the record enriches the row, it does not admit it.
func (s *fileKeyStore) Slots() ([]Slot, error) {
	entries, err := os.ReadDir(s.dataDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var slots []Slot
	for _, entry := range entries {
		if !entry.IsDir() || !isSlotDirName(entry.Name()) {
			continue
		}
		slot := Slot{Pubkey8: entry.Name(), Mode: SlotModeLocal}
		if record, err := s.readRecord(entry.Name()); err == nil {
			mergeSlotRecord(&slot, record)
		}
		slots = append(slots, slot)
	}
	return slots, nil
}

func (s *fileKeyStore) Load(pubkey8 string) (string, error) {
	raw, err := os.ReadFile(s.envelopePath(pubkey8))
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	return string(raw), nil
}

// Persist writes a slot's envelope atomically and refreshes its record in the
// same act - the interface's "never two chances to half-happen" rule. The
// record is merged, not overwritten: a re-seal (a passphrase change) arrives
// with only the identity fields set, and the cached name and avatar the
// picker shows are the whole reason the record exists.
func (s *fileKeyStore) Persist(slot Slot, blob string) error {
	if err := os.MkdirAll(s.slotDir(slot.Pubkey8), 0o700); err != nil {
		return fmt.Errorf("create %s: %w", s.slotDir(slot.Pubkey8), err)
	}
	if err := writeFileAtomically(s.envelopePath(slot.Pubkey8), []byte(blob), 0o600); err != nil {
		return err
	}
	record := slot
	if existing, err := s.readRecord(slot.Pubkey8); err == nil {
		mergeSlotRecord(&record, existing)
	}
	if err := s.writeRecord(slot.Pubkey8, record); err != nil {
		return err
	}
	return nil
}

// readRecord reads a slot's record, tolerating its absence: an envelope can
// legally outlive the record (the create was interrupted between writes), and
// Slots treats that as a row with no cache, not as no account.
func (s *fileKeyStore) readRecord(pubkey8 string) (Slot, error) {
	raw, err := os.ReadFile(s.recordPath(pubkey8))
	if err != nil {
		return Slot{}, err
	}
	var record Slot
	if err := json.Unmarshal(raw, &record); err != nil {
		return Slot{}, fmt.Errorf("parse %s: %w", s.recordPath(pubkey8), err)
	}
	return record, nil
}

// writeRecord installs a slot record atomically, world-readable-trimmed to
// the same 0600 as the directory it lives in: the contents are public by
// design, but the permissions stay uniform so "which of these files may this
// device share" never needs a second answer.
func (s *fileKeyStore) writeRecord(pubkey8 string, record Slot) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal slot record: %w", err)
	}
	return writeFileAtomically(s.recordPath(pubkey8), raw, 0o600)
}

// mergeSlotRecord overlays a fresher record onto a slot being assembled, one
// field at a time so that an empty field in the source never erases a known
// one: the identity halves (Pubkey, Mode) are the newer record's to assert,
// the cache halves (DisplayName, AvatarURL) are the older one's to keep until
// something fresher replaces them.
func mergeSlotRecord(into *Slot, from Slot) {
	if from.Pubkey != "" {
		into.Pubkey = from.Pubkey
	}
	if from.Mode != "" {
		into.Mode = from.Mode
	}
	if from.DisplayName != "" {
		into.DisplayName = from.DisplayName
	}
	if from.AvatarURL != "" {
		into.AvatarURL = from.AvatarURL
	}
}

// writeFileAtomically is the envelope's old write-then-sync-then-rename,
// generalized rather than copied: a truncated envelope is an unrecoverable
// key, and a truncated slot record is an account the picker stops being able
// to name. Write-then-rename for the atomicity, fsync before the rename
// because on the filesystems this runs on a rename can outlive the data it
// points at, and fail loud throughout - unlike suggesthost.go's artifact
// write, neither of these files can be downloaded again.
func writeFileAtomically(path string, data []byte, perm os.FileMode) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("write %s: %w", tmp, err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("sync %s: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("close %s: %w", tmp, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("install %s: %w", path, err)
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

// accountFor is the native identity seam: the sealed keys in the slot
// directories under DataDir, the chosen one opened with the passphrase the
// host passed through the config.
//
// It ignores identityMode and pubkey (window.nostr does not exist off the
// browser, so native always uses the local key) and it ignores both secret-ish
// config blob fields, for the reason this file has always given - native owns
// a writable DataDir, so a key handed in through the config would be a second
// source of truth about what this device's account is, and the two disagreeing
// is the bug that file existed to prevent.
//
// What changed in user-testing ticket 05 is what that one source of truth now
// is: the sealed envelope, opened with a passphrase, instead of a plaintext
// mnemonic read off disk at boot with no further ceremony. The config's mnemonic
// field is never consulted, which is also what keeps the legacy file from being
// silently adopted - resolveAccount only ever names it. The one path onto this
// device's account list is the user typing their words into the restore screen,
// after which they are sealed.
// An ncryptsec import is accepted here even though SealedKey is not, and the
// distinction is the one the paragraph above draws: a backup the user pasted is
// something they brought, in the same category as the phrase they type at the
// restore screen, and it becomes one of this device's accounts only by being
// sealed into its own slot. A key handed in as the device's own state would be
// the second source of truth this tier exists to avoid.
func accountFor(config engineConfigSpec) (accountAnswer, error) {
	return resolveAccount(accountRequest{
		Password:          config.Password,
		CreateAccount:     config.CreateAccount,
		Restore:           config.Restore,
		Ncryptsec:         config.Ncryptsec,
		NcryptsecPassword: config.NcryptsecPassword,
		TargetPubkey:      config.AccountPubkey,
	}, newFileKeyStore(config.DataDir))
}

// installSealedKey writes an already-sealed envelope as the named account's
// key. The sealing itself happened in the shared policy
// (changeAccountPassphrase), so this twin is only "where do the bytes go" -
// which is the whole seam account.go claims exists, and the reason a
// passphrase change cannot behave differently across the tiers in any respect
// a user can notice.
//
// Native returns the empty string: the file written here is the storage the
// next boot reads, so the host has nothing left to carry.
func installSealedKey(dataDir, pubkey, sealed string) (hostBlob string, err error) {
	slot := Slot{Pubkey8: slotKey(pubkey), Pubkey: pubkey, Mode: SlotModeLocal}
	if err := newFileKeyStore(dataDir).Persist(slot, sealed); err != nil {
		return "", accountFail(ReasonStorage, "hyfae: cannot store the sealed key: %v", err)
	}
	return "", nil
}

// slotsJSON answers hy_slots_json: the accounts this device holds, fully
// locked, in the picker's wire shape (multi-account ticket 02). It is a
// free-standing answer rather than an op because a locked boot has no engine
// to send an op to - precisely the state the question matters in. An error
// reading the store comes back as the JSON's error field rather than a C
// failure: the ABI's other strings are all success-or-empty, and the picker
// treats a read failure as "no list", which lands the reader on the gate's
// passphrase-free paths instead of a crash.
func slotsJSON(dataDir string) string {
	slots, err := newFileKeyStore(dataDir).Slots()
	if err != nil {
		out, _ := json.Marshal(map[string]string{"error": err.Error()})
		return string(out)
	}
	if slots == nil {
		slots = []Slot{}
	}
	out, _ := json.Marshal(map[string][]Slot{"slots": slots})
	return string(out)
}

// cacheSlotProfile is the native half of the slot-record cache (multi-account
// ticket 02): a profile set, or a kind-0 of self's that arrived over ingest,
// refreshes what the locked picker may show. The write goes through the same
// merge the re-seal uses, with the cache halves - name and avatar are exactly
// the fields a fresh record asserts. A failed write is logged by the caller
// (if at all) and nothing more: the profile itself was already saved, and the
// cache losing a race must never bounce back into the op that won it.
func cacheSlotProfile(dataDir, pubkey, name, avatarURL string) {
	store := newFileKeyStore(dataDir).(*fileKeyStore)
	p8 := slotKey(pubkey)
	record, err := store.readRecord(p8)
	if err != nil {
		// No slot yet, or a record that will not parse: write only what the
		// cache knows. The envelope's home is created at create time, so a
		// missing record here is the interrupted-create case - and refreshing
		// the cache is exactly how it heals.
		record = Slot{Pubkey8: p8, Pubkey: pubkey, Mode: SlotModeLocal}
	}
	record.DisplayName = name
	record.AvatarURL = avatarURL
	// Silence errs the same way for the same reason: the cache is advisory.
	_ = store.writeRecord(p8, record)
}

// hy_delete_account_json: remove one local account's storage from this device.
// Like hy_demo_seed, a free-standing function over a data dir rather than an
// engine op: the caller has just logged out (or is deleting from the picker),
// and the whole point is that the account stops existing afterwards - no
// engine should be booted for it, and the picker lists whatever slots survive.
// Follows the same JSON-answer contract: never a C failure, the error travels
// inside the answer.
//
// The slot directory is the whole storage an account has (the envelope, the
// record, the database), so deleting it deletes the account; the legacy root
// plaintext and every other slot are deliberately left alone - the legacy file
// predates slots and this build neither reads nor overwrites it, so a deletion
// that swept it up would be erasing a key no slot ever held.
type deleteAccountRequest struct {
	DataDir string `json:"dataDir"`
	Pubkey  string `json:"pubkey"`
}

type deleteAccountResponse struct {
	Ok    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func deleteAccountFail(format string, args ...any) string {
	out, _ := json.Marshal(deleteAccountResponse{Error: fmt.Sprintf(format, args...)})
	return string(out)
}

// validFullPubkey admits exactly a full 64-lowercase-hex pubkey: anything
// shorter, longer, upper-case or non-hex is a caller bug or a tampered
// request, and neither may name a slot - slotKey would happily derive a
// directory name from garbage.
func validFullPubkey(pubkey string) bool {
	if len(pubkey) != 64 {
		return false
	}
	_, err := hex.DecodeString(pubkey)
	return err == nil
}

// deleteAccountJSON is the implementation behind the //export in main.go:
// validate the request, refuse while the account is open, and remove exactly
// that account's slot directory.
func deleteAccountJSON(requestJSON string) (result string) {
	fail := deleteAccountFail

	var req deleteAccountRequest
	if err := json.Unmarshal([]byte(requestJSON), &req); err != nil {
		return fail("hyfae: cannot parse the delete request: %v", err)
	}
	if req.DataDir == "" {
		return fail("hyfae: the delete needs a dataDir")
	}
	if !validFullPubkey(req.Pubkey) {
		return fail("hyfae: the delete needs a full 64-hex pubkey")
	}
	p8 := slotKey(req.Pubkey)

	// The lifecycle lock is what makes the refusal honest rather than
	// advisory: InitEngine and shutdownLocked hold it across their whole
	// work, so between this check and the RemoveAll no boot can open the
	// account whose files are about to vanish under it. Checking the
	// pointer needs the same lock the writers use - accountSnapshot is
	// deliberately lock-free for request threads, which is the wrong
	// convention here, where the answer gates a destructive write.
	lifecycleMu.Lock()
	if acc := currentAccountPtr.Load(); acc != nil && acc.Identity != nil &&
		slotKey(acc.Identity.Signer.Pubkey()) == p8 {
		lifecycleMu.Unlock()
		return fail("hyfae: cannot delete the account that is currently open; log out first")
	}
	lifecycleMu.Unlock()

	store := newFileKeyStore(req.DataDir).(*fileKeyStore)
	slotDir := store.slotDir(p8)
	record, err := store.readRecord(p8)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fail("hyfae: no account in slot %s", p8)
		}
		return fail("hyfae: cannot read the slot record: %v", err)
	}
	// The eight-hex directory name is a prefix of the pubkey, not the pubkey:
	// verify the record's full key before touching anything, so a prefix
	// collision can never delete another account's slot. A slot with no
	// readable record is refused above for the same reason - the demo seed's
	// emptyNativePartialSlot draws the same line from the other side.
	if record.Pubkey != req.Pubkey {
		return fail("hyfae: slot %s holds a different account than the one requested", p8)
	}
	if err := os.RemoveAll(slotDir); err != nil {
		return fail("hyfae: cannot remove the slot: %v", err)
	}
	out, _ := json.Marshal(deleteAccountResponse{Ok: true})
	return string(out)
}
