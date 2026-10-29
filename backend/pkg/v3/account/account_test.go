package account

import (
	"errors"
	"fmt"
	"testing"
)

// TestReasonValuesAreStableStrings pins the wire vocabulary. These strings cross
// the Go/Dart boundary — on InitFailure.Reason from a boot that produced no
// engine, and on identity.changePassword's response from an attempt inside a
// running one — so renaming one is a cross-language change, and a typo here would
// look like a screen that never appears. Each row names the constant it checks,
// because a failure that printed only the value would not say which half moved.
func TestReasonValuesAreStableStrings(t *testing.T) {
	for _, reason := range []struct{ name, got, want string }{
		{"ReasonNoAccount", ReasonNoAccount, "no-account"},
		{"ReasonLocked", ReasonLocked, "locked"},
		{"ReasonWrongPassphrase", ReasonWrongPassphrase, "wrong-passphrase"},
		{"ReasonLegacyPlaintext", ReasonLegacyPlaintext, "legacy-plaintext"},
		{"ReasonAccountExists", ReasonAccountExists, "account-exists"},
		{"ReasonChooseAccount", ReasonChooseAccount, "choose-account"},
		{"ReasonNoSuchAccount", ReasonNoSuchAccount, "no-such-account"},
		{"ReasonWeakPassphrase", ReasonWeakPassphrase, "weak-passphrase"},
		{"ReasonBadMnemonic", ReasonBadMnemonic, "bad-mnemonic"},
		{"ReasonCorruptKey", ReasonCorruptKey, "corrupt-key"},
		{"ReasonStorage", ReasonStorage, "storage"},
	} {
		if reason.got != reason.want {
			t.Errorf("%s = %q, want %q", reason.name, reason.got, reason.want)
		}
	}
}

// TestReasonsAreDistinct catches the failure a vocabulary of loose strings drifts
// into on its own: two constants ending up spelled the same, which reads to a
// screen as one condition and silently merges two different user remedies (a
// lock screen and a "your device is out of date" screen, say).
func TestReasonsAreDistinct(t *testing.T) {
	all := []string{
		ReasonNoAccount, ReasonLocked, ReasonWrongPassphrase, ReasonLegacyPlaintext,
		ReasonAccountExists, ReasonChooseAccount, ReasonNoSuchAccount,
		ReasonWeakPassphrase, ReasonBadMnemonic, ReasonCorruptKey,
		ReasonStorage,
	}
	seen := map[string]bool{}
	for _, reason := range all {
		if seen[reason] {
			t.Fatalf("%q is spelled by two constants — the UI cannot tell two remedies apart", reason)
		}
		if reason == "" {
			t.Fatal("a reason constant is empty")
		}
		seen[reason] = true
	}
}

// TestFailCarriesItsReasonThroughWrapping is what the two callers depend on: the
// boot path wraps the refusal in stage context before the ABI reads it, and
// changePassword has to tell a refusal (a field to redden) from a real error (a
// thing to report). Both survive the wrap, and only one of them has a reason at
// all.
func TestFailCarriesItsReasonThroughWrapping(t *testing.T) {
	refusal := Fail(ReasonWrongPassphrase, "hyfae: wrong passphrase")
	if reason, ok := Reason(fmt.Errorf("identity: %w", refusal)); !ok || reason != ReasonWrongPassphrase {
		t.Fatalf("Reason(wrapped) = (%q, %v), want (%q, true)", reason, ok, ReasonWrongPassphrase)
	}
	if got := ReasonOf(refusal); got != ReasonWrongPassphrase {
		t.Fatalf("ReasonOf = %q, want %q", got, ReasonWrongPassphrase)
	}
	// The message stays the human-readable one: the reason is an extra half, not
	// a replacement for the text a bug report carries.
	if refusal.Error() != "hyfae: wrong passphrase" {
		t.Fatalf("Error() = %q", refusal.Error())
	}

	// A stray error has no reason, which is exactly why Reason returns a bool —
	// changePassword must not turn a storage failure into a red passphrase field.
	stray := errors.New("disk on fire")
	if reason, ok := Reason(stray); ok {
		t.Fatalf("Reason(stray) = (%q, true), want no reason at all", reason)
	}
	if got := ReasonOf(stray); got != ReasonStorage {
		t.Fatalf("ReasonOf(stray) = %q, want the %q default", got, ReasonStorage)
	}
	if got := ReasonOf(nil); got != ReasonStorage {
		t.Fatalf("ReasonOf(nil) = %q, want the %q default", got, ReasonStorage)
	}
}

// TestErrorUnwrapsToItsCause covers the other direction of the same relationship:
// a caller that matches on a sentinel (sealedkey.ErrWrongPassword, say) still can,
// because the reason rides alongside the cause rather than replacing it.
func TestErrorUnwrapsToItsCause(t *testing.T) {
	cause := errors.New("cause")
	err := &Error{Reason: ReasonCorruptKey, Err: cause}
	if !errors.Is(err, cause) {
		t.Fatal("the wrapped cause is not reachable through Unwrap")
	}
	if reason, ok := Reason(err); !ok || reason != ReasonCorruptKey {
		t.Fatalf("Reason = (%q, %v)", reason, ok)
	}
}
