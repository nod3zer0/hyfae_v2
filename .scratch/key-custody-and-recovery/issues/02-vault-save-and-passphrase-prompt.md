# 02: Save the backup to the platform vault; save the passphrase separately

Type: task
Status: not started
Blocked by: 01
ADR: 0040

## Scope

A `secret_store_seam.dart` under `frontend/lib/src/core/ffi/` in the exact shape
of `account_store_seam.dart` — conditional import, `_none` / `_web` / `_io`
bodies, because that file exists for the same reason: the engine cannot reach
platform storage, and a tier-invariant interface would carry methods whose honest
body on two of three tiers is "not applicable here". Key custody stays with the
composition root (ADR 0037:76-85); the engine never learns a vault exists.

`RecoveryPhraseScreen` (`frontend/lib/src/app/recovery_phrase_screen.dart`) gains
a button beside the existing copy button at `:141`. The phrase is already in
`_phrase` at `:39` and dies with the widget — keep that property; a provider
would be a regression (the class comment says why).

Three actions, and the copy must distinguish them by what they recover:

1. **Save the account key** (ncryptsec from ticket 01) to the vault — the thing
   that recovers *anywhere*.
2. **Save the sealing passphrase** — the thing that unlocks *this device*, closing
   ADR 0037:152-154's admitted "no recovery of a lost passphrase" gap. A separate
   prompt with its own sentence; if these two arrive as one "save these things"
   screen, users take the passphrase for the backup and skip the key.
3. **Download** on the browser tier, which cannot write to an OS vault at all —
   the absence of a button must not read as a bug.

## Rules that are not negotiable

- Never pre-ticked. Never labelled "secure backup".
- Verify the write and report whether the vault kept it. `lastBootKeyPersisted()`
  (`account_store_seam.dart:43`) is the existing precedent for telling the truth
  about a storage write that may have failed — copy that shape, including the
  three-valued answer.
- Where the platform can require fresh authentication to *read* the entry, it
  does (ADR 0040: without it, an unlocked phone becomes an exportable identity).
  Where it cannot, this tier offers the download instead of a weaker save, and
  says which it is doing.
- Copy carries the whole informed-consent obligation, one string: *if your
  password manager is compromised, someone can post as you and there is no way to
  undo it.*
- Paper stays offered. `recoveryBody` (`app_en.arb:4168`) moves down to sit with
  the paper option it describes, since it is no longer the only path.

## Resolve before coding (record the answer in this file)

- Is `flutter_secure_storage` the carrier, and does it cover **Linux desktop**?
  It is not in `pubspec.yaml` today; nothing in this repo touches a platform vault
  (grep for keychain/secure_storage/local_auth returns only docs). If Linux has
  no route, libsecret over FFI or "no vault on this tier" — decide and record.
- Do the Android and iOS builds have the Keystore/Keychain wiring a plugin needs,
  and is iOS in scope at all this round? `user-testing-readiness/spec.md` puts
  native iOS out of scope; say what happens there.
- Whether the browser tier's download is a file at all on the tester-facing
  embed, or whether the copy should be "copy the encrypted text" instead.

## Tests

- Widget test for the screen with the seam injected: button present on the vault
  tier, absent-but-explained otherwise, `onDone` still firing only for "I saved
  it" (the existing distinction at `:26-31`).
- The new ARB keys exist in every locale file that `l10n` generates from, not just
  English — see `.scratch/i18n/spec.md`.
- A guard that no key material reaches `SharedPreferences`, logs, or a provider:
  there is precedent in `test/design_doctrine_guard_test.dart` for this kind of
  tree-wide assertion.

## The export password is not logged, and nothing pins that

`identity.exportEncrypted` carries a password in its request payload, which is
the shape the sealing path treats as dangerous: `cmd/hyfae_ffi/account.go:320`
redacts the passphrase on the reasoning that "the KDF does not help if the
passphrase is in a log line". Checked, because the same secret arriving by a
different door is worth five minutes:

- The Dart FFI layer logs nothing at all — no `developer.log`, `debugPrint` or
  `print` anywhere in `frontend/lib/src/core/ffi/*.dart`.
- The Go side logs the engine *config*, redacted
  (`cmd/hyfae_ffi/main.go:31`, `main_js.go:77`), and does not log request
  payloads. `redactedConfigJSON` and its reflection test therefore have nothing
  new to blank: the export password is not a config field.

So today the password does not reach a log line, on either tier. What does not
exist is a *test* pinning that: the config has a reflection-walking guard, the
request path has none, so the first `log.Printf("send: %s", rawJSON)` added for
debugging reintroduces the leak silently and the suite stays green. If the vault
button is worth a test, so is that — and it is a cheaper test than most on this
ticket, since it needs a log capture and one op call, not a platform vault.

(An earlier draft of this file claimed `engine_factory_io.dart` logged raw
request JSON at Debug, with a line number. It does not, the file is 20 lines, and
the claim came from a citation that was never checked. Kept here as a note because
it is the kind of confident, specific, wrong detail this feature cannot afford.)

## Out of scope

Biometric *unlock* (ADR 0037:151 defers it; a vault write may make someone ask,
and the answer is a new ADR, not this ticket). Changing the sealing format.
