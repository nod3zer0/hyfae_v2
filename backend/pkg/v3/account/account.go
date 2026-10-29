// Package account holds the one vocabulary both halves of user-testing ticket
// 05 need: why a device will not produce an identity.
//
// The composition root needs it because a boot that refused must say so in
// hy_last_error_json's reason field, and the identity module needs it because
// identity.changePassword answers a wrong current passphrase with the same word
// rather than inventing a second one. Two packages naming the same condition
// differently is how a UI ends up with a screen that never appears, so the
// strings are written down once, here, and pinned by a test.
//
// This package deliberately holds vocabulary and nothing else. The policy that
// produces these values — create / restore / unlock, and the refusals — lives in
// cmd/hyfae_ffi, next to the two tier-specific key stores it is shared between;
// moving it here would put a filesystem and a syscall/js global behind an
// interface used by one caller.
package account

import (
	"errors"
	"fmt"
)

// The reasons. They travel on InitFailure.Reason (a boot that produced no
// engine) and on identity.changePassword's response (an attempt inside a
// running one), and the UI branches on them, so they are part of the wire
// contract between Go and Dart, not internal codes.
const (
	// ReasonNoAccount: this device has never had an account created and holds no
	// phrase to restore from. The create screen, not a passphrase field.
	ReasonNoAccount = "no-account"
	// ReasonLocked: there is an account and nobody has typed the passphrase yet.
	// The lock screen's opening state.
	ReasonLocked = "locked"
	// ReasonWrongPassphrase: the envelope is intact and this was not the key for
	// it. The same field, re-asked; nothing changed on disk.
	ReasonWrongPassphrase = "wrong-passphrase"
	// ReasonLegacyPlaintext: an unsealed key this version refuses to read, named
	// so the user can act on it. Restore-by-typing is the way past it.
	ReasonLegacyPlaintext = "legacy-plaintext"
	// ReasonAccountExists: a create, restore or import was asked for whose key
	// this device already holds, as one of its several accounts. Replacing an
	// identity is the most destructive thing this software can do, so it is
	// never a side effect. (multi-account ticket 02: it once meant "this device
	// has an account"; with slots it means "this pubkey has a slot".)
	ReasonAccountExists = "account-exists"
	// ReasonChooseAccount: several accounts live on this device and the boot
	// named none of them. The picker's opening state - never a passphrase
	// field, because nobody yet knows whose passphrase to ask for.
	// (multi-account ticket 02.)
	ReasonChooseAccount = "choose-account"
	// ReasonNoSuchAccount: the boot named an account this device does not hold.
	// The slot went away between the picker and the unlock (deleted, or a
	// stale list); the answer is the picker again, freshly read, not a re-try.
	// (multi-account ticket 02.)
	ReasonNoSuchAccount = "no-such-account"
	// ReasonWeakPassphrase: below the sealing package's rule. The form should
	// have said so first; the Go side refuses anyway.
	ReasonWeakPassphrase = "weak-passphrase"
	// ReasonBadMnemonic: a typed recovery phrase that is not one. The words were
	// misread or mis-typed; nothing was stored.
	ReasonBadMnemonic = "bad-mnemonic"
	// ReasonWrongExportPassword: an imported NIP-49 backup that is well formed but
	// does not open with the password offered. Deliberately its own reason rather
	// than ReasonWrongPassphrase, which the lock screen answers by re-asking the
	// *sealing* field — a different box, on a different screen, for a different
	// secret. The backup's password and this device's passphrase are two secrets by
	// design (ADR 0040), so their failures must not share a word.
	ReasonWrongExportPassword = "wrong-export-password"
	// ReasonCorruptKey: the stored envelope is not a key this build can open, for
	// a reason that is not a wrong passphrase (bad format, unknown KDF,
	// implausible cost). Re-asking for a passphrase cannot fix it.
	ReasonCorruptKey = "corrupt-key"
	// ReasonStorage: the device, not the user. A key that could not be read, a
	// file that could not be written. The screen names the data directory and
	// invites a report; it does not touch the passphrase field.
	ReasonStorage = "storage"
)

// Error is a refusal with a reason attached. It exists because a boot failure is
// reported as one string today, and that string is written for a bug report
// (verbatim engine text) while the screen a user sees needs the other half — the
// same split that makes InitFailure carry its stage separately.
type Error struct {
	Reason string
	Err    error
}

func (e *Error) Error() string { return e.Err.Error() }
func (e *Error) Unwrap() error { return e.Err }

// Fail builds a refusal. The message is written for a log line or a bug report;
// anything the user reads is localised from the reason instead.
func Fail(reason, format string, args ...any) error {
	return &Error{Reason: reason, Err: fmt.Errorf(format, args...)}
}

// Reason reports the reason attached to an error, and whether there was one at
// all. A caller that has two different responses — "the form can act on this"
// versus "report this" — needs the bool, which is why this is not just ReasonOf
// with a sentinel string.
func Reason(err error) (string, bool) {
	var ae *Error
	if errors.As(err, &ae) && ae.Reason != "" {
		return ae.Reason, true
	}
	return "", false
}

// ReasonOf reports the reason, defaulting to ReasonStorage: an error that came
// from nowhere in the account policy is a failure the user cannot act on except
// by reporting it, which is what "storage" means to a screen.
func ReasonOf(err error) string {
	if reason, ok := Reason(err); ok {
		return reason
	}
	return ReasonStorage
}
