# 02: Save the backup to the platform vault; save the passphrase separately

Type: task
Status: done 2026-10-29 (desktop vault, browser download, paper first; mobile tiers
  fall to paper and copy — see "Resolve before coding")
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

## Resolve before coding — answered 2026-10-29

**Is `flutter_secure_storage` the carrier, and does it cover Linux desktop?**
No, and no route through it. It is not in `pubspec.yaml` (checked, not assumed), and
what it would buy on Linux is a build dependency on libsecret headers in *every*
target, including the web and test builds that never touch a keyring, plus plugin
registration in the Linux embedder. The feature that would justify that price — a
read gated on fresh authentication — its Linux backend does not provide either,
because libsecret has no per-item access control to gate on. So: a plugin bought
against nothing.

**Then libsecret over FFI?** Not possible. The entry point needed is
`secret_password_store_sync`, which is variadic (attribute/value pairs terminated by
NULL) and `dart:ffi` cannot call a variadic function at all. The non-variadic form
takes a `SecretSchema` struct, a `GHashTable` and a `GAsyncReadyCallback`, and calls
back on a GLib main context the Dart thread does not run.

**The route taken:** libsecret's own CLI, `secret-tool`, from the `_io` arm. It is
the same API with the awkward parts done by a program built for it, it needs no
dependency, and it is packaged with libsecret itself (`libsecret-0` ships
`/usr/bin/secret-tool`; verified on Fedora 43, `libsecret-0.21.7-7.fc43.x86_64`).
The secret goes to it on **stdin**, never in argv: argv is world-readable through
`/proc/<pid>/cmdline` for the life of the process, and `store` reads standard input
precisely so it does not have to. Absent tool → `ProcessException` on spawn →
`VaultWrite.refused`, which is the tier saying "no vault here" in the same voice as a
refused write.

Measured against the real tool, and the measurements are recorded in the file's own
comments: a value written without a terminator comes back without one (11 bytes in,
11 out — so `_matches` is byte-exact, not newline-tolerant); `lookup` for a missing
item exits 1 with empty stderr, while a failure that *prints* something is a
different failure (so `unconfirmed` and `refused` can be told apart); two accounts
under different `account=` attributes coexist as two items; and — the one that
changed the design — `lookup` matches on an attribute **subset**, so a short
attribute list does not narrow the search, it randomises it. Dropping `account` when
`whoami` had not answered would have let the read-back compare against *another
account's* secret and report a write that landed as one that failed. The attribute is
therefore never dropped; an unnamed account gets the literal `unknown`, which no npub
can be.

**Android and iOS?** Out of scope this round, and the tier says so rather than
faking it. `user-testing-readiness/spec.md:25` puts native iOS explicitly out of
scope ("iOS/native-iOS is explicitly out of scope"), and there is no Android build
wired for Keystore here either. Those builds select the `_none` arm — no vault, no
download, the paper section and the clipboard, said plainly by
`recoveryVaultUnavailable`. Nothing pretends to have saved. When a native build comes
back into scope it gains an `_android`/`_ios` arm, not a change to this one.

**Is the browser tier's download a real file?** Yes — through `hyfae_bridge.js`, not
through Dart. The Dart half of this app runs inside the engine's **Worker**, which has
no DOM: no anchor, no click, no save. `hyfae_bridge.js` is the half on the main thread
that already owns everything the engine cannot reach (IndexedDB, OPFS) and now owns the
one anchor element a save needs: Blob → object URL → `a.click()` → `revokeObjectURL`
afterwards. The Dart side returns whether the browser *accepted the hand-off*, which
is all this process can honestly know, and the copy that follows points at the
downloads folder ("Your browser should ask where to put the file") instead of claiming
a save. Copy-the-ciphertext is the last-resort arm (`_none`), not the browser's first
answer.

**One more question the ticket did not ask, decided the same day.** `vaultSupported()`
is a fact about the *build*, not a probe of the device. The first draft probed the
keyring at startup and cached the answer; that made every widget test of the recovery
screen — including the ones that mount `HyfaeApp` and have no override slot — spawn
`secret-tool` against whoever-runs-the-tests' own keyring. Compile-time capability,
plus the refusal reported at write time where it is honest anyway, costs the user one
tap on a device whose daemon is down and buys back the whole test suite.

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

**Now pinned (2026-10-29):** `TestExportEncryptedLeavesNoSecretAnywhereInTheLog` in
`backend/pkg/v3/modules/identity/export_encrypted_test.go`. It runs the *successful*
export — the path nobody writes an assertion for because it does not look like a
failure — and asserts over every line the module logged, not merely the line this
operation wrote: no password, no phrase, no `ncryptsec`, no key hex. Plus its own
non-vacuity (the log must not be empty, or the assertions above pass on a feature
that left no trace at all). The existing
`TestExportEncryptedLogsTheActNotTheArtifact` checks the one line it writes; this one
checks the whole capture, which is where a future debug line would land.

(An earlier draft of this file claimed `engine_factory_io.dart` logged raw
request JSON at Debug, with a line number. It does not, the file is 20 lines, and
the claim came from a citation that was never checked. Kept here as a note because
it is the kind of confident, specific, wrong detail this feature cannot afford.)

## Out of scope

Biometric *unlock* (ADR 0037:151 defers it; a vault write may make someone ask,
and the answer is a new ADR, not this ticket). Changing the sealing format.

## Comments

**2026-10-29 — landed.**

Six new files under `frontend/lib/src/core/ffi/`: `secret_store_seam.dart`
(the conditional import, in `account_store_seam.dart`'s shape),
`secret_store_types.dart` (`VaultEntry`, and `VaultWrite` with three named states
rather than `bool?` — `kept` / `refused` / `unconfirmed` are three sentences, and the
one that is *not* the other two is the one a person acts on), and the three arms
`_io` / `_web` / `_none`. Plus `secret_store_actions.dart`: the two functions that
reach outside the process travel as one swappable object
(`SecretVaultActions.current`), because the arm `flutter test` selects is the desktop
one and a screen that called `saveVaultSecret` directly could not be tapped without
writing to whoever-runs-the-tests' keyring. A settable static and not a Provider for
the reason `model_download_provider.dart:52` gives for `modelStatusProbe` — `HyfaeApp`
builds its own `ProviderScope`, so an override handed to a harness has nowhere to be
attached. The two capability questions are *not* in it: they are compile-time tier
facts, and wrapping them would only give a test a second way to say what the build
already decided.

`RecoveryPhraseScreen` rewritten around three ways out, in the order the reader meets
them, because the order is the message: **paper first** (the only one that survives a
dead password manager), then the vault, then the clipboard. `recoveryBody` moved down
to sit with the paper section it describes. Two buttons, two prompts, never one "save
these things" screen — ADR 0040 keeps the backup password and the sealing passphrase
apart precisely because they fail differently, and a person who confuses them finds
that out on the day the device does not boot. The passphrase button exists only where
there is a vault to put it in: a plaintext passphrase must never reach a downloads
folder, so the tier without a keyring does not get the button at all rather than
getting a weaker version of it quietly. No key material in a provider or a field that
outlives a dialog: the dialog pops its value straight to the action that uses it, and
the controllers die in `dispose`.

`identity.exportEncrypted` joined `BackendEndpoints` (and therefore
`BACKEND_API.json`'s conformance gate); `AccountReasons.wrongExportPassword` was added
and deliberately **left out of `AccountReasons.all`** — `all` is the set this app can
be *handed*, no Dart caller sends an `ncryptsec` yet (ticket 01's import path is Go
side and boot-time), and adding the reason early would make the gate-coverage test pump
a reason no screen renders and pass by falling through to a wrong default screen. The
footnote is in the file.

**Verification.** `flutter analyze` clean on `lib/src/core/ffi`, `lib/src/app`,
`lib/l10n/generated` (one pre-existing info in the generated
`hyfae_bindings.dart`). Full `flutter test`: **594 passed**, including the three new
files. `go test ./pkg/v3/modules/identity` passes with the new whole-log assertion.

- `test/recovery_vault_test.dart` (13) drives the screen through a fake
  `SecretVaultActions` and pins each outcome's wording: kept, refused (which also puts
  the ciphertext on the clipboard in the same gesture, and the test reads the
  clipboard to check *what* went there), unconfirmed (which must not read as kept and
  must not reach the clipboard either), a module refusal that never reaches the vault,
  a response that carries data but no key, a keyring that throws, a mistyped repeat
  and a short password caught before any request leaves, the in-flight state that
  stops a double export, and that a vault entry is **not** an acknowledgement —
  `onDone` still fires only from "I have it saved".
- `test/secret_store_io_test.dart` (5) is the one place that asks the real keyring: a
  `kept` write read back through `secret-tool` itself (not through the function that
  wrote it), two accounts getting two entries, re-saving replacing rather than
  doubling, the passphrase and the key as two entries under one account, and the
  unnamed-account case. It `markTestSkipped`s where there is no Secret Service —
  decided by the same observation the production code makes, so a host that would see
  a refusal in the app cannot quietly look like a pass here. All five ran and passed
  on this machine; the entries it writes are tagged with the test pid and removed in
  `tearDown`.
- `test/secret_store_guard_test.dart` (10) is the tree-wide part: the seam names all
  three arms with `none` as the default, each tier's capability answers (read from
  source — `dart:js_interop` does not compile on the test VM, so the browser arm can
  be *run* nowhere here), no disk path (`File(`, `writeAsString`, `path_provider`,
  `SharedPreferences`, `flutter_secure_storage`, …) and no log path (`print(`,
  `debugPrint(`, `developer.log`, `DiagnosticsStore`, `TelemetryService`) anywhere in
  the secret surface, `SecretVaultActions` holding functions and no strings, the
  recovery screen being the *only* caller of the save/download in all of `lib/` (the
  "never pre-ticked, never automatic" rule in structural form: no boot path files a
  copy on someone's behalf), the browser save going through the bridge with its
  `revokeObjectURL`, the artifact handed to a file being the encrypted blob and never
  the passphrase, Czech for every `recovery*` string, and a ratchet that pins the
  English-only remainder to a named list of 26 pre-existing gaps so a new
  untranslated string fails something. Comments are stripped before the substring
  scans, because `secret_store_io.dart` spends a paragraph explaining why
  `flutter_secure_storage` is *not* used and a naive scan reads that as a use.

**Still open, named rather than forgotten.**

- The three render claims on this screen — contrast of the note text over
  `HyfaeTokens.surface`, the button row at 320 logical px, and whether the two-prompt
  dialog survives a small window without overflow — are **UNMEASURED**. The ux-ui
  kit's render gates cannot run here (no browser; the SessionStart preflight says so
  and the canvas-rendering argument in `docs/agents/design-doctrine.md` says they
  would not be the right gate anyway). The doctrine guard and the WCAG contrast test
  run in the normal suite over the token values; nothing here measured the *rendered*
  screen.
- No keyring on the machine running the tests skips `secret_store_io_test.dart`
  entirely, so CI has never seen those five assertions. They are the only ones that
  touch a real Secret Service.
- The vault entry is readable by any process running as this user in this session —
  that is what a session keyring is, and the consent sentence says it ("if your
  password manager is compromised…") instead of offering comfort. Fresh read-time
  authentication is ADR 0037:151's deferred biometric question, still out of scope.
- The mobile arms (`_none`) are untested on a device, because there is no mobile
  build in this round.
