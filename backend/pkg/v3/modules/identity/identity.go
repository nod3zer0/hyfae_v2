// Package identity exposes the running node's own identity over the module
// contract (ticket 17 Phase B): the engine provisions a signer internally and
// never accepts a private key over the wire, unlike the old engine's
// identity.generate/identity.restore. The frontend still needs two things from
// here — its own pubkey to display, and, since user-testing ticket 05, the
// phrase behind that pubkey when the person who owns it asks for it.
//
// What this module does not do is hold a key. It reaches key material only
// through module.Context (a Signer, per ADR 0027: capabilities, never bytes),
// and it reaches the recovery phrase through the Custody handle below, which a
// composition root hands to a pre-made instance. That split is deliberate and
// it is the reason reveal can be honest: the module that answers for the
// identity has the phrase only for as long as the engine that opened it is
// alive, and it has no way to write one back. Creating, unlocking and locking an
// account are therefore not operations here at all — they belong to the
// composition root that owns the key's lifecycle (see cmd/hyfae_ffi/account.go,
// and that file's comment on why eleven of the twenty manifest modules refusing
// to boot keyless makes "locked" an engine state rather than a field value).
package identity

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/ncryptsec"
	"nod3zer0/hyfae-v2/backend/pkg/sealedkey"
	"nod3zer0/hyfae-v2/backend/pkg/v3/account"
	v3identity "nod3zer0/hyfae-v2/backend/pkg/v3/identity"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

func init() {
	module.Register(&Identity{})
}

// Custody is the composition root's side of the key: the handle that lets this
// module say what the account is made of, show its phrase, and re-seal it under
// a new passphrase, without this package ever owning the key or its storage.
//
// A nil Custody is a legitimate state — a host that registers this module from
// the plain registry (hyfsim's scripted personas, a unit test) has an identity
// but no sealable key behind it — so every operation answers it with a refusal
// that says so rather than a panic or an empty string.
type Custody interface {
	// Phrase returns the recovery phrase of the account this engine opened.
	// The bool is false when there is none to give: an extension identity
	// (ADR 0027) has no phrase, and an account this host cannot re-open is not
	// this module's to describe.
	Phrase() (mnemonic string, ok bool)
	// ChangePassphrase verifies the passphrase the user just typed against the
	// envelope the account was opened from, and re-seals the phrase under the
	// new one. The returned string is the blob the *host* must persist on tiers
	// that cannot write their own storage (the browser tier, where IndexedDB is
	// unreachable from inside a synchronous Go call); it is empty where the key
	// file was already rewritten.
	ChangePassphrase(current, next string) (hostBlob string, err error)
	// LegacyPlaintext names an unsealed key this version refuses to read, for
	// the screen that keeps telling the user it is still sitting there. Empty
	// when there is none.
	LegacyPlaintext() string
}

// CustodyMode* are the values StateResponse.Custody takes. Two, because that is
// how many kinds of key this build can run: one this device holds and can lose,
// and one the browser extension holds and this device cannot export.
const (
	CustodyModeLocal       = "local"
	CustodyModeExtension   = "extension"
	CustodyModeUnavailable = "unavailable"
)

// Identity is the module. self is captured once, at Provision — nothing
// here is resolved on its own.
type Identity struct {
	pubkey    string
	npub      string
	anonymous bool
	custody   Custody
	log       *slog.Logger
}

func (*Identity) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{
		ID:  "identity",
		New: func() module.Module { return &Identity{} },
	}
}

var (
	_ module.Provisioner = (*Identity)(nil)
	_ module.Validator   = (*Identity)(nil)
	_ module.Handler     = (*Identity)(nil)
)

// AttachCustody is called by a composition root on a pre-made instance, before
// the engine is built — the same override-the-manifest wiring the relay, follow
// and media modules use for their own host handles. A module registered from the
// plain registry never sees this, and answers state/reveal accordingly.
func (i *Identity) AttachCustody(c Custody) { i.custody = c }

// SetAnonymous marks a session-only public reader. The signer exists only so
// public relay/media requests remain valid signed Nostr events.
func (i *Identity) SetAnonymous(anonymous bool) { i.anonymous = anonymous }

func (i *Identity) Provision(ctx module.Context) error {
	i.pubkey = ""
	i.npub = ""
	// The logger is the host's, pre-tagged with this module's ID. The fallback
	// is a nil-guard for a hand-built Context in a test harness, not this
	// module naming its own logger.
	i.log = ctx.Log
	if i.log == nil {
		i.log = slog.Default()
	}
	if ctx.Identity == nil {
		return nil
	}
	i.pubkey = ctx.Identity.Pubkey()
	npub, err := nip19.EncodePublicKey(i.pubkey)
	if err != nil {
		return fmt.Errorf("identity: encode npub: %w", err)
	}
	i.npub = npub
	return nil
}

// Validate rejects a configuration with no identity before any operation
// could return an empty pubkey/npub silently.
func (i *Identity) Validate() error {
	if i.pubkey == "" {
		return fmt.Errorf("identity: no identity configured")
	}
	return nil
}

// WhoamiRequest takes no parameters — whoami always answers for the
// running node's own identity, never anyone else's.
type WhoamiRequest struct{}

// WhoamiResponse is the running node's own public identity.
type WhoamiResponse struct {
	Pubkey    string `json:"pubkey"`
	Npub      string `json:"npub"`
	Anonymous bool   `json:"anonymous"`
}

// StateRequest takes no parameters.
type StateRequest struct{}

// StateResponse is what a *running* engine can honestly say about its own
// account: who it is, what kind of key that rests on, and whether the phrase
// behind it can be shown.
//
// What it deliberately does not report is "locked" or "no account". Both are
// states in which this module is not running — the engine cannot boot keyless
// (its modules' own Validate guards refuse), so the answer to "is this device
// locked?" comes from the boot that failed (InitFailure.Reason on
// hy_last_error_json), not from a query. A screen that asked this op instead
// would hang, and a screen that invented an answer here would be reading a
// field nobody sets.
type StateResponse struct {
	Pubkey string `json:"pubkey"`
	Npub   string `json:"npub"`
	// Custody is "local" (a key this device holds, sealed at rest behind a
	// passphrase) or "extension" (window.nostr signs; this device holds no key
	// and has no phrase to show).
	Custody string `json:"custody"`
	// Revealable is whether identity.reveal would answer. It is the account
	// sheet's cue to show or hide the recovery-phrase row, so the row's
	// visibility and the op's behaviour cannot drift apart.
	Revealable bool `json:"revealable"`
	// LegacyPlaintext names the unsealed key this version refuses to read, when
	// one is still on this device. The UI keeps naming it until it is gone:
	// deleting it is the user's call, never this build's.
	LegacyPlaintext string `json:"legacyPlaintext,omitempty"`
}

// RevealRequest takes no parameters: the gate is that the account is open at
// all, which on every tier means somebody typed the passphrase this session.
type RevealRequest struct{}

// RevealResponse is the recovery phrase — the whole account, in twenty-four
// words. It is returned rather than pushed because asking is the only way it
// moves, and it is logged as an act on the way out (see handleReveal) so the
// export leaves a trace in diagnostics even though the phrase itself does not.
type RevealResponse struct {
	Mnemonic string `json:"mnemonic"`
}

// ChangePasswordRequest carries both halves of a passphrase change. `current`
// is verified against the stored envelope rather than trusted: an unlocked app
// on an unlocked phone should not be able to re-key the account on a single tap.
// `next` is checked by pkg/sealedkey's own rule, so the form and the sealing
// cannot disagree about what a passphrase is.
type ChangePasswordRequest struct {
	Current string `json:"current"`
	Next    string `json:"next"`
}

// ChangePasswordResponse answers a change attempt. `changed` false with a
// reason is a *successful* call whose outcome the form has to show in a field
// error — the ABI carries a module error as one human-readable string, so a
// machine-readable reason has to travel in the payload or it is lost (and
// localising a message by matching on English prose is not an option).
//
// `sealedKey` is the new envelope, non-empty only on the browser tier: this
// module cannot reach IndexedDB from inside a Go call, so the host that can must
// be handed the bytes to write. Native rewrites its own key file and returns
// nothing, which also keeps the envelope out of a process that never needed it.
type ChangePasswordResponse struct {
	Changed   bool   `json:"changed"`
	Reason    string `json:"reason,omitempty"`
	SealedKey string `json:"sealedKey,omitempty"`
}

// ExportEncryptedRequest asks for the account key as a NIP-49 `ncryptsec`
// string: the key encrypted under [Password], for a password manager or a file
// (ADR 0040).
//
// [ExportEncryptedResponse] explains why that password is the caller's own and
// not the sealing passphrase.
type ExportEncryptedRequest struct {
	Password string `json:"password"`
}

// ExportEncryptedResponse carries the encrypted export, or the reason there is
// none.
//
// The password in the request is deliberately *not* the account's sealing
// passphrase, and the reason is a staleness bug this format exists to avoid:
// sealing is re-seated by identity.changePassword (ADR 0037), so an export made
// under it would go quietly stale the next time the user changed their
// passphrase, with a vault entry that still looked like a backup. An ncryptsec
// is sealed under its own password, chosen at export, never rotated underneath
// the person holding it.
//
// Reason is `weak-passphrase` when the password is below the same floor the
// sealing path enforces — the form reddens a field — and `corrupt-key` when the
// open account's own phrase no longer derives a key, which is the sentence the
// gate already has. Both are refusals in the payload rather than transport
// errors for the reason ADR 0037 gives: the ABI flattens a module error to one
// human-readable string, and a screen cannot localise English prose.
type ExportEncryptedResponse struct {
	NCryptsec string `json:"ncryptsec,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

func (i *Identity) Operations() []module.Operation {
	return []module.Operation{
		module.Op("whoami", i.handleWhoami),
		module.Op("state", i.handleState),
		module.Op("reveal", i.handleReveal),
		module.Op("exportEncrypted", i.handleExportEncrypted),
		module.Op("changePassword", i.handleChangePassword),
	}
}

func (i *Identity) handleWhoami(context.Context, WhoamiRequest) (WhoamiResponse, error) {
	return WhoamiResponse{Pubkey: i.pubkey, Npub: i.npub, Anonymous: i.anonymous}, nil
}

func (i *Identity) handleState(context.Context, StateRequest) (StateResponse, error) {
	state := StateResponse{Pubkey: i.pubkey, Npub: i.npub, Custody: CustodyModeUnavailable}
	if i.custody == nil {
		// A registry-built instance: an identity, no custody handle, so nothing
		// about sealing or phrases is knowable. Reported, not guessed.
		return state, nil
	}
	mnemonic, ok := i.custody.Phrase()
	if ok {
		state.Custody = CustodyModeLocal
		state.Revealable = mnemonic != ""
	} else {
		state.Custody = CustodyModeExtension
	}
	state.LegacyPlaintext = i.custody.LegacyPlaintext()
	return state, nil
}

// handleReveal exports the account key. It is the one operation here that hands
// out something unrecoverable-if-stolen, which is why it is loud in the log and
// silent about the content: the line records that a human looked at the phrase,
// at what identity, and nothing else.
//
// It refuses, rather than returning an empty mnemonic, on the two paths where
// there is genuinely nothing to show: no custody handle (a host that runs this
// module without a sealable key), and the extension identity, whose key lives in
// window.nostr and was never ours to write down.
func (i *Identity) handleReveal(_ context.Context, _ RevealRequest) (RevealResponse, error) {
	if i.custody == nil {
		return RevealResponse{}, fmt.Errorf("identity: this host keeps no recoverable key for this node")
	}
	mnemonic, ok := i.custody.Phrase()
	if !ok || mnemonic == "" {
		return RevealResponse{}, fmt.Errorf("identity: this identity has no recovery phrase to reveal (it is signed by a browser extension, not by a key this device holds)")
	}
	i.log.Info("identity: recovery phrase revealed",
		"pubkey", i.pubkey,
		// The word count and nothing else: enough to spot a truncated phrase in
		// a bug report, never enough to reconstruct one.
		"words", wordCount(mnemonic),
	)
	return RevealResponse{Mnemonic: mnemonic}, nil
}

// handleExportEncrypted is reveal's encrypted sibling: same gate (an open
// account, custody attached, a phrase that exists), same refusals, and the same
// record made in the log — a human caused the account key to leave the process,
// which is the fact worth keeping. What differs is the artifact: reveal answers
// with words a person copies, this answers with a ciphertext a person stores.
//
// It is the only operation in this module that derives the raw key, and it does
// so through a function rather than through the Signer, because ADR 0027's rule
// that a port carries capabilities and never key material is exactly the rule an
// export has to cross once and only once.
func (i *Identity) handleExportEncrypted(_ context.Context, req ExportEncryptedRequest) (ExportEncryptedResponse, error) {
	if i.custody == nil {
		return ExportEncryptedResponse{}, fmt.Errorf("identity: this host keeps no recoverable key for this node")
	}
	mnemonic, ok := i.custody.Phrase()
	if !ok || mnemonic == "" {
		return ExportEncryptedResponse{}, fmt.Errorf("identity: this identity has no recovery phrase to export (it is signed by a browser extension, not by a key this device holds)")
	}
	if err := sealedkey.ValidatePassword(req.Password); err != nil {
		// The form is supposed to say this first; refusing anyway is what keeps
		// the two from disagreeing about the floor (sealedkey owns the number,
		// ADR 0040).
		i.log.Warn("identity: encrypted export refused a weak password", "pubkey", i.pubkey)
		return ExportEncryptedResponse{Reason: account.ReasonWeakPassphrase}, nil
	}
	privHex, err := v3identity.PrivateKeyFromMnemonic(mnemonic)
	if err != nil {
		// The phrase came out of an account that is open right now, so a phrase
		// that will not derive is a broken key on disk, not a user mistake —
		// which is what "corrupt-key" means to a screen, and the gate already
		// has a sentence for it.
		i.log.Error("identity: encrypted export found an unusable phrase", "pubkey", i.pubkey, "err", err)
		return ExportEncryptedResponse{Reason: account.ReasonCorruptKey}, nil
	}
	priv, err := hex.DecodeString(privHex)
	if err != nil {
		return ExportEncryptedResponse{}, fmt.Errorf("identity: exported key did not decode: %w", err)
	}
	blob, err := ncryptsec.Encrypt(priv, req.Password)
	if err != nil {
		// A wrong-password refusal is impossible here (this call made the
		// password) so anything coming back is a real failure, and it is
		// reported as one rather than dressed up as a refusal.
		return ExportEncryptedResponse{}, fmt.Errorf("identity: encrypted export: %w", err)
	}

	// The identity and the act, and nothing else. Not the word count reveal
	// records: this response carries a key rather than a phrase, so a word count
	// would describe bytes that were never in it — and the password, which is the
	// one string here that a log line must never learn.
	i.log.Info("identity: account key exported encrypted", "pubkey", i.pubkey)
	return ExportEncryptedResponse{NCryptsec: blob}, nil
}

// handleChangePassword re-seals the existing key. "Re-seals" is the whole
// contract: the identity is unchanged (a changed password that changed the
// pubkey would have destroyed the account rather than protected it), and a
// refusal leaves the old envelope byte-for-byte in place.
func (i *Identity) handleChangePassword(_ context.Context, req ChangePasswordRequest) (ChangePasswordResponse, error) {
	if i.custody == nil {
		return ChangePasswordResponse{}, fmt.Errorf("identity: this host keeps no sealable key to change the passphrase of")
	}

	// The reason vocabulary is the boot vocabulary (pkg/v3/account), so the same
	// wrong passphrase produces the same word whether it was typed at a lock
	// screen before the engine existed or into this form after it.
	sealedKey, err := i.custody.ChangePassphrase(req.Current, req.Next)
	if err != nil {
		reason, refusal := account.Reason(err)
		if !refusal {
			// Not a refusal the form can act on: a storage or format failure,
			// which is an error to report rather than a field to redden.
			return ChangePasswordResponse{}, err
		}
		i.log.Warn("identity: passphrase change refused", "pubkey", i.pubkey, "reason", reason)
		return ChangePasswordResponse{Changed: false, Reason: reason}, nil
	}

	i.log.Info("identity: passphrase changed", "pubkey", i.pubkey)
	// No Reason on the success path: the vocabulary in pkg/v3/account names
	// refusals, and inventing a word for "it worked" would put a string the UI
	// must remember to ignore into every response.
	return ChangePasswordResponse{Changed: true, SealedKey: sealedKey}, nil
}

// wordCount counts spaces+1 without allocating a split, because it runs on the
// way out of a reveal and the phrase should not be copied around further than
// the response already copies it.
func wordCount(phrase string) int {
	if phrase == "" {
		return 0
	}
	n := 1
	for _, r := range phrase {
		if r == ' ' {
			n++
		}
	}
	return n
}
