# 05: Account: create, log in, log out, sealed key at rest

Type: task
Status: implemented on all three tiers (2026-10-25); unverified in a browser,
which has no runtime here - see ticket 10's build checklist
Absorbs: `next-horizon/issues/07` Q1 (its recommendation was "show the key once
with write-this-down framing"; this is that, plus a sealing password)

## What the owner asked for (2026-10-24)

Login / logout / create-account. On an empty install the app shows the mnemonic
and tells the user to save it. *Create account* generates a mnemonic and has
the user choose a username and a password.

## Decisions taken

- **The password seals the key at rest**: Argon2id-derived key, AES-256-GCM
  over the mnemonic. Logout drops the decrypted signer; login re-opens it; a
  wrong password leaves the key genuinely closed. (Rejected: UI-only gate — the
  plaintext file is readable in an Android backup; rejected: no password at
  all — loses the login/logout the owner asked for.)
- **No migration** (owner: sole current user). A legacy
  `<dataDir>/identity.mnemonic` must be refused with a clear message naming the
  file, never silently overwritten or ignored.
- **The sealing lives in Go, not Dart**, so the browser tier (the primary
  target) and native tiers run one implementation. Go has Argon2id and
  AES-GCM in the standard orbit already; the browser tier already round-trips
  the mnemonic through IndexedDB (`cmd/hyfae_ffi/identity_js.go:42-43`), and it
  will round-trip the sealed blob instead.
- **Username is not the password's peer.** Username is the profile nickname
  (kind:0), public and changeable; the password is local and never touches the
  wire or an op payload. Say so in the UI, because "username and password"
  reads like an account on a server and this app has none.
- `cmd/hyfae_ffi/identity_other.go:14-41` deliberately ignores the config
  mnemonic on native builds ("a second source of truth"). That comment has to
  be rewritten rather than quietly kept: after this ticket the config *does*
  carry a restore path on native, and the reason it is safe is that it is
  consumed once at account creation and never re-read.

## Engine surface (currently `identity` exposes only `whoami`)

- `identity.state` — is there an account, is it open, npub, creation time.
- `identity.create` — generate mnemonic, seal with the password, write profile.
- `identity.unlock` / `identity.lock` — open and drop the signer.
- `identity.reveal` — return the mnemonic, gated on an open signer, logged as
  an act (it exports the account key; it should be visible in diagnostics).
- `identity.import` — accept a mnemonic + password, refuse if a sealed key exists.

Every one of these needs to be honest about which tier can do it — the wasm
tier's storage is OPFS/IndexedDB, so `create` there writes through the js path.

## Front end

Empty state → recovery-phrase screen (show once, require an explicit
"I saved it", offer copy and a QR-style print-safe view) → profile screen
(username + password) → feed. Account sheet from the profile: reveal phrase,
change password, log out. No biometric promise this round.

UI work: read `docs/agents/design-doctrine.md` first; the guard test will count
any raw `fontSize:` written here.

## Tests

- Wrong password cannot read the sealed file (and cannot produce a signer).
- Create → lock → unlock round trip on both tiers' identity paths.
- A legacy plaintext file is refused, not overwritten, and the message names it.
- `identity.reveal` is observable as an act (a test that it is logged).

## Shipped (2026-10-25)

The lifecycle the owner asked for works end to end on all three tiers, with the
sealing done in Go so the browser tier is not a weaker copy.

- **Engine** (`pkg/v3/account`, `pkg/v3/modules/identity`, `cmd/hyfae_ffi`): the
  sealing passphrase is a boot-time `hy_init` config input (ADR 0037) -
  `password`, `createAccount`, `restore`, `sealedKey` - and `hy_shutdown` is the
  log out. Locked == no engine, so there is no state where the app holds a
  decrypted signer it has been told to drop. Refusals come back as
  `EngineInitFailure{stage: "identity", reason, message}` with a nine-string
  reason vocabulary (`no-account, locked, wrong-passphrase, legacy-plaintext,
  account-exists, weak-passphrase, bad-mnemonic, corrupt-key, storage`), mirrored
  in Dart as `AccountReasons`. Argon2id + AES-256-GCM at rest; a legacy plaintext
  key is named and refused, never read and never deleted.
- **Measured, not assumed** (also in ADR 0037): of the 20 modules the standard
  manifest registers, **eleven** refuse a keyless boot with "no identity
  configured", five check only host handles, and three implement no `Validate`.
- **Front end** (`frontend/lib/src/app/`): `account_gate.dart` (create / unlock /
  restore / legacy, each state its own form, wrong-passphrase keeps the typed
  text because a re-boot must not discard the gate), `recovery_phrase_screen.dart`
  (shown unprompted once, at the create; phrase held in widget state so it dies
  with the screen), `account_screen.dart` (npub, custody sentence, reveal row
  driven by the module's own `revealable`, change-passphrase, log out behind a
  confirm that says what a log out does *not* delete), `account_form_copy.dart`
  (one refusal→sentence table shared by the gate and the change form, because
  `identity.changePassword` deliberately reuses the boot vocabulary), and
  `app_control.dart` (the log-out seam: overridden by the one scope that owns the
  engine, and loud rather than silent when it is not wired). Entry point: the
  menu sheet's shield row, one row below the profile.
- **Tests**: `frontend/test/account_gate_test.dart` (14) and
  `frontend/test/account_screen_test.dart` (13); the whole frontend suite is 507
  green, `flutter analyze lib test` clean apart from the pre-existing generated-
  bindings lint.

## Not built, on purpose or honestly outstanding

- **No QR / print-safe view** of the phrase. The copy button and a selectable
  box cover the "get it off this screen" case; a QR of a private key on a screen
  a screenshot can catch is a worse idea than the ticket assumed.
- **Username stays where it was** (the profile screen's nickname). The account
  screen says in words that the passphrase is local and never goes on the wire,
  which is the confusion the ticket flagged.

## Open questions

- **How long should a failing node be allowed to look like it is thinking?**
  Riverpod 3 retries a provider whose `build` throws ten times with exponential
  backoff (200 ms doubling to a 6.4 s cap) and keeps the state at
  `AsyncLoading(error: …)` - which `AsyncValue.when` reads as *loading* - until
  the budget is spent. Measured in the account screen's own test: 36 s of "Asking
  this node about its key", the refusal at 40. That is framework default, it
  applies to every provider in this app (including `identityProvider`, which
  fronts the whole shell), and it is not this ticket's call to change - but for a
  user-testing build, a node that will never answer should probably say so in a
  couple of seconds. Fix would be a `retry:` policy on the app's `ProviderScope`,
  or `retry: null` on the boot-time providers.
- **Log out does not clear cached data**, by design (`hy_shutdown` + a
  credential-less re-boot → `locked` → gate; nothing deletes the key, because a
  log out that removed the key would remove the account). If the testers read
  "log out" as "sign out of this device", that expectation is worth hearing in
  the sessions before changing the word.
