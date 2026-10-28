package main

// The composition root's half of the identity module's key (user-testing ticket
// 05). account.go decides what an account is and opens it; this file is how the
// running identity module finds out about the one that is open, so that
// identity.state can say what kind of key the account rests on,
// identity.reveal can show its phrase, and identity.changePassword can re-seal it
// — without the identity package ever owning a key, its passphrase, or the
// storage either lives in.
//
// Build-tag-free for the same reason account.go is: the two tiers differ in where
// the envelope sits, not in what revealing it means. The tier-specific part is
// reached through installSealedKey.

import (
	"fmt"

	v3identity "nod3zer0/hyfae-v2/backend/pkg/v3/modules/identity"
)

// accountCustody is the handle the identity module holds. It is a handle and not
// a holder: every method reads this cycle's account at call time, so reveal
// answers for the account that is open *now*, and once shutdownLocked drops it
// these methods report that there is nothing — which is the honest shape of a
// logged-out process instead of a phrase kept reachable by a stale reference.
type accountCustody struct {
	// dataDir is the native key's location, passed through to the shared policy.
	// The browser tier ignores it; the field exists because the two tiers share
	// one call signature, which is what keeps a passphrase change from having two
	// implementations to disagree.
	dataDir string
}

// Checked here rather than at the first reveal: the module reads its custody
// through its own interface, so the wiring in InitEngine has to satisfy it.
var _ v3identity.Custody = accountCustody{}

// Phrase reports the recovery phrase of the open account.
//
// Three states answer "there is none": an extension identity (ADR 0027), whose key
// lives in window.nostr and was never a phrase this device held; an account
// adopted from a NIP-49 backup, whose export carried the key and not the seed the
// words come from; and no account at all — a logged-out process, or one that never
// booted. All three make reveal refuse rather than show an empty box, and all three
// make state report the account as not revealable, so the settings row and the op's
// behaviour cannot disagree. The middle one is worth naming to the user in copy:
// that account can be exported again, but it can never be printed on paper.
func (c accountCustody) Phrase() (string, bool) {
	acc := accountSnapshot()
	if acc.Identity == nil || acc.Mnemonic == "" {
		return "", false
	}
	return acc.Mnemonic, true
}

// ChangePassphrase re-seals the open account, answering with the envelope the host
// has to store (empty on the tier that stores its own).
func (c accountCustody) ChangePassphrase(current, next string) (string, error) {
	acc := accountSnapshot()
	if acc.Identity == nil {
		// An error rather than a reason: no screen can offer this form while no
		// engine runs — there would be no request thread to ask on — so
		// reaching it is a wiring fault, and the vocabulary in pkg/v3/account
		// names conditions a user can act on, not this.
		return "", fmt.Errorf("hyfae: no account is open, so there is no passphrase to change")
	}
	return changeAccountPassphrase(c.dataDir, acc, current, next)
}

// LegacyPlaintext keeps naming the unsealed key this version refuses to read, for
// as long as it is still there: booting past it does not delete it, so the warning
// has to survive the reboot it was caused by.
func (c accountCustody) LegacyPlaintext() string { return accountSnapshot().LegacyPlaintext }
