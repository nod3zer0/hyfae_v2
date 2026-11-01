# 02: Stay signed in on this browser (WebCrypto wrap)

Type: task
Status: resolved
Blocked by: 01 (resolved 2026-11-02)
ADR: 0044 (written 2026-11-02, before the code)

## Why

The Worker dies with the page, so on wasm every reload is a cold boot
and the reader types the sealing passphrase again - the owner's
"App logouts anyway on reload". The chosen fix is the one that stays
honest to ADR 0040: a **non-extractable** WebCrypto key held by
IndexedDB wraps the sealed envelope, so a reload unwraps without the
passphrase and without plaintext ever sitting in storage. The middle
option (passphrase in sessionStorage) was rejected: XSS-readable
secret for the tab's lifetime.

## Scope

- An ADR first (docs/adr/): what enroll promises ("this browser keeps
  you signed in"), what it costs (the wrapped blob + the wrap key live
  in the same IndexedDB origin; anyone with that profile unlocked and
  that origin can open the app - the threat model of "stay signed in"
  anywhere), and the revocation story (log out destroys the wrap or
  marks it held, so the next load needs the passphrase).
- `web/hyfae_bridge.js`: enroll (generate the AES-GCM key with
  `extractable: false`, wrap the envelope, store wrapped bytes),
  resume (unwrap at init when enrolled), revoke. The Dart seam
  (`secret_store_web.dart` / `account_store_web.dart`) reports
  capability so the UI can say what this tier can do.
- Enrollment is an explicit ask, never pre-ticked (ADR 0040's UI rule
  in new form): the gate's unlock answer offers "keep me signed in on
  this browser" as a checkbox beside the passphrase.
- The gate stays the fallback: an unwrap failure (different browser,
  cleared storage, revoked) lands on the passphrase form naming the
  reason.
- Log out (01's hold) revokes the resume for that account.

## Boundaries

- Extension-mode accounts are the extension's unlock story, not this
  ticket's wrap.
- No change to the backup blob or its password (ADR 0040 stays as
  written for the artifact the user carries away).

## Resolution

Shipped 2026-11-02. ADR 0044 was written before the code, as this file
asked, and it is where the promise, the cost and the revocation story now
live.

- **The thing wrapped is the passphrase, not the envelope.** This ticket's
  own wording said "wraps the sealed envelope", and that cannot work: the
  envelope is sealed *under* the passphrase (ADR 0037), so handing the same
  bytes back still needs the passphrase and buys nothing. ADR 0044 records
  the two rejected alternatives too - the passphrase in `sessionStorage`
  (a clear-text secret readable by any script in the origin, and two lines
  of code, which is exactly why it would have been chosen by default) and
  the *unsealed* key in IndexedDB under a non-extractable key (the
  stronger-sounding option: it protects the key itself rather than one
  string, needs a new `hy_init` path that accepts key material from the
  host, and every rule about rotation and re-seating has to be re-derived).
  Wrapping the passphrase means a resume hands `hy_init` the same string a
  typing hands it, so no new code path anywhere holds unsealed key
  material, nothing in `backend/` changed, and a passphrase change re-wraps
  one string.
- **Enrolment.** `web/hyfae_bridge.js` generates AES-GCM-256 with
  `extractable: false`, wraps the passphrase that just worked, and stores
  `{key, iv, data}` under `resume:<pubkey8>` in the identity database it
  already owns. Written only after `ready.status === 0`, only when the
  reader ticked the box, and only where that account's record really has an
  envelope (`enrollResume` refuses otherwise) - a wrapped passphrase beside
  no sealed key is a promise the next load cannot keep. The extension's key
  never enrols: there is no passphrase of ours to wrap, and
  `_askExtension` builds its `BootRequest` without the field, which a test
  pins.
- **Resume is read by one kind of boot alone**: one that carries no
  passphrase, no verb and no account name - the reload, the app's own
  probe. Two things outrank it, both named in the ADR: ticket 01's hold
  (read first, so a resume cannot undo the log out - the gap 01 left
  pointing here) and a picker tap naming an account, which resumes *that*
  account or asks for its passphrase. With several accounts on one browser
  it resumes when exactly one of them is enrolled; with two, the picker
  asks, because opening an account in front of somebody who is not looking
  is worse than one more typing. That mirrors the existing "the only local
  account there is" preload habit rather than inventing a second selector.
- **Revocation is deletion, at three moments.** Log out revokes:
  `holdSession` - which ticket 01 introduced - now deletes every resume
  record as well as setting the hold, deliberately in that one call so log
  out keeps a single door and `logout_flow.dart` does not say the same
  thing twice. A passphrase change re-wraps through the write that already
  holds both halves (`adoptSealedKey(pubkey, blob, passphrase:)` from
  `account_screen.dart`), and renews an enrolment that exists without ever
  making one: a settings form is not where somebody agrees to be
  remembered. Clearing the profile clears everything, as before, because
  nothing leaves the browser.
- **The ask.** A `CheckboxListTile` under the passphrase, in every state
  that asks for one - create, unlock, the narrowed picker form, restore,
  import - because offering it in only some would make the box mean
  different things on different screens. Never pre-ticked, on any state and
  any load (ADR 0040's rule in the web tier's form), and its subtitle says
  the cost in the same breath: *"Anyone using this browser could then open
  this account without asking you. Logging out ends that."* The
  non-extractable flag stops the key's bytes from leaving and does nothing
  about using them in place; a label that promised only convenience would
  imply the stronger property in the one sentence anybody reads. Where the
  tier cannot keep anything - no `crypto.subtle` (an insecure context), no
  IndexedDB, every native tier - the row is absent rather than greyed out,
  the rule ticket 03 set for the extension's row, read through
  `keepSignedInProvider` so a widget test can pin either answer.
- **A resume that cannot be unwrapped says which thing failed.** Missing
  record, unreadable record, an IV that no longer opens, *and* a resumed
  passphrase the engine then refused: the record is deleted and the gate
  gets a one-shot note (`takeResumeNote`, page lifetime, consumed on read).
  Deleting on an engine refusal is deliberate - a row that produces a
  refusal on every reload has no other way out, since typing the right
  passphrase does not touch it - and what it costs is one more typing,
  which the sentence names. The note is the gate's own sentence and not a
  `AccountReasons` value for the reason ticket 03 gave: no state of the
  device changed, and that list mirrors `backend/pkg/v3/account`. It ranks
  under every field sentence and under the extension refusal, and it is
  worded as *needing* the passphrase rather than asking in that box, since
  it can appear above the account list as well as above a field.
- Side effect worth naming: the `identityMode` pointer (ticket 03 made it a
  record) now covers less. A remembered account is chosen by its own
  record; what is left to the pointer is the extension's key, which has no
  passphrase to wrap.

Verified: `node --check web/hyfae_bridge.js`; `flutter analyze` at its
4-info baseline; full frontend suite **681 green** (from 672), including
`test/gate_keep_signed_in_test.dart` (9: the row offered where the tier can
keep and absent where it cannot, unticked, the tick carried by a create and
by an unlock, absent from the extension's boot, the note shown over an
untouched screen, the note spent once, a field error outranking it) and the
widened boot-shape test that neither browser-only ask reaches a Go engine.
The four browser-free ux gates pass on the changed widget.

Not verified, and this is the honest half: **no WebCrypto code in this
ticket has ever run.** `web/hyfae_bridge.js` has no JS harness - the
standard for it is `node --check` plus the Dart seams, so the wrap, the
unwrap, the `extractable: false` flag, the delete on log out and the
re-wrap on a passphrase change are read, not exercised. No non-extractable
key has ever been created, stored or used in this repo. Nothing here was
looked at in a browser either, so the row's actual rendering (a dense
`CheckboxListTile` with a two-line subtitle) is unmeasured - the render
gates cannot run in this environment. The owner's check: tick the box at the
gate → reload → in, without typing; log out → the gate stays *and* the next
reload asks again (that pair is the whole ticket, and ticket 01 alone cannot
show the second half); change the passphrase → reload still resumes, which
is the re-wrap working; open a second browser or a private window → nothing
is remembered and nothing pretends otherwise.

Known gaps, said rather than left: an enrolment that fails (crypto or the
write) only warns in the console - the reader learns by being asked again on
the next load, which is a visible failure but not an explained one. And
there is no per-account "this browser remembers you" indicator or revoke
button in Settings; log out is the revoke, which is the story the ADR tells,
but a reader who wants to see what is remembered cannot currently see it.
