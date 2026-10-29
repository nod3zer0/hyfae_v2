# 01: NIP-49 `ncryptsec` export and import in the engine

Type: task
Status: done. Export 2026-10-28, Go import 2026-10-28, **the app sends it
2026-10-29** (the gate's import form) — see Comments
Blocked by: —
ADR: 0040

## Why

The user keeps the key or they do not, and paper is losing (ADR 0040 Context). A
standard encrypted form is the artifact a password manager or a file is actually
suited to hold: opaque enough not to frighten, decryptable by other clients, and
never stale in the way `pkg/sealedkey`'s envelope would be — that envelope is
re-seated on every `identity.changePassword`, so a saved copy of it goes
silently wrong while the user believes it is a backup.

## Scope

New in `backend/pkg/sealedkey` or a sibling package (decide by looking at what
`pkg/sealedkey` already owns; do not bolt a second KDF onto it casually):

- `EncryptNcryptsec(privKey, password)` → `ncryptsec1…` bech32 string, per NIP-49:
  `concat(VERSION_NUMBER, LOG_N, SALT, NONCE, ASSOCIATED_DATA, CIPHERTEXT)`,
  scrypt KDF, XChaCha20-Poly1305. `golang.org/x/crypto` is a direct dependency of
  `backend/` already and carries both primitives; bech32 is reachable through the
  go-nostr stack already used by `nip19.Decode`.
- `DecryptNcryptsec(s, password)` → private key hex, with a refusal that
  distinguishes wrong password from malformed input (the AEAD tag says which).

New identity ops, wired through the same custody handle `identity.reveal` uses
(ADR 0037:76-85) so the gate is inherited rather than re-implemented:

- `identity.exportEncrypted {password}` → `{ncryptsec}`. Refuses with a named
  reason when there is no open account, no custody, or an extension identity —
  the same three refusals `reveal` already makes (`identity.reveal`'s behaviour,
  ADR 0037:104-109).
- Import path: decode → `identity.restore {key}`. **No new identity code** —
  `RestoreKey` at `backend/pkg/v3/identity/identity.go:68-86` already accepts a
  raw nsec/hex with no mnemonic. If that turns out not to hold, say so here
  rather than working around it silently.

The password used here is the export's own, chosen at export time — **never** the
sealing passphrase, for the staleness reason above. Say that in the op doc
comment, because the next person will be tempted to reuse it.

## Tests

- Round-trip, and a round-trip under a wrong password that refuses.
- Malformed / truncated / wrong-prefix inputs refuse without panicking.
- Empty password refused (NIP-49 permits one; this app should not — record the
  deviation in the code comment).
- The op refuses with no open account, and on a registry-built identity with no
  custody (MockHyfaeEngine / hyfsim path).
- If a test vector from the NIP or another implementation is obtainable, use it;
  a self-consistent round-trip alone does not prove interoperability, and if no
  vector is reachable, write here that interop is unverified rather than implied.

## Out of scope

Any UI (ticket 02). Changing `pkg/sealedkey`'s envelope format (it stays as the
at-rest form). Redefining redaction — check that `redactedConfigJSON`
(ADR 0037:111-115) blanks the new password field; its reflection-walking test
will fail until it does, which is the point of that test.

**2026-10-28, after implementing:** that check was run and does not apply. The
export password never enters `hy_init`'s config — it arrives in an
`identity.exportEncrypted` payload, so `redactedConfigJSON` and its
reflection-walking test have nothing new to blank, and the test stayed green
because nothing about the config changed.

That invites the right follow-up — the sealing path redacts the passphrase at the
engine boundary (`cmd/hyfae_ffi/account.go:320`) on the reasoning that a KDF does
not help if the passphrase lands in a log line, so does the same secret arrive by
that other door? **No.** The Dart FFI layer logs nothing: `frontend/lib/src/core/
ffi/` contains no `developer.log`, `debugPrint` or `print` at all. Go logs only
the redacted config (`cmd/hyfae_ffi/main.go:31`, `main_js.go:77`) and does not log
request payloads. Nothing *pins* that, however — the config has a
reflection-walking guard and the request path has none — which is what ticket 02
now carries.

A correction kept on the record: an earlier draft of this paragraph asserted that
`engine_factory_io.dart:205` logs raw request JSON at Debug, with the line number,
and the vault ticket was written against that claim. The file is 20 lines and logs
nothing. The claim was written before it was checked, which is the entire lesson.

## Comments

**2026-10-28 — export path landed, import path not started.**

Landed:

- `backend/pkg/ncryptsec/` — `Encrypt`/`EncryptAtLogN`, `Decrypt`/`DecryptToHex`,
  `LogN`. scrypt (r=8, p=1) + XChaCha20-Poly1305 + bech32 `ncryptsec`, version
  byte `0x02`, payload 91 bytes. `DefaultLogN = 16` (64 MiB, ~100 ms per the NIP's
  own table, beside sealedkey's measured Argon2id cost); `maxLogN = 20` as a bound
  on imported cost parameters, named so that raising it is a decision.
- `identity.exportEncrypted {password} → {ncryptsec, reason}` — the same gate as
  `reveal` (custody attached, phrase present) and the same refusals, with
  `weak-passphrase` / `corrupt-key` carried in the payload per ADR 0037's rule that
  the ABI flattens a module error to prose. The log records the act and the pubkey
  and nothing else; deliberately not `words=`, because this response carries a key
  rather than a phrase and a word count would describe bytes that were never in it.
- `identity.PrivateKeyFromMnemonic` in `pkg/v3/identity` — the one place raw key
  bytes are exposed, as a function rather than a `Signer` method, so ADR 0027's
  "capabilities, never key material" still holds on the port and is crossed once.
- `KEY_SECURITY_BYTE` is written `0x00` (known insecure handling), because the
  recovery screen offers an unencrypted clipboard copy of the same secret; `0x01`
  would be a claim this client cannot support.
- Manifest regenerated: `pkg/v3/API.md`, `frontend/BACKEND_API.{json,md}`.

Verified, with what said so:

- `go test ./pkg/ncryptsec/` passes, **including NIP-49's own published
  decryption vector** — fixed ciphertext, `password="nostr"`, `log_n=16`, the
  published key. That is the interop proof; a round-trip alone only proves
  self-agreement. NFKC is pinned with the NIP's decomposed fixture spelled as `\u`
  escapes, because written as literals the editor normalized both spellings into
  one and the test passed by agreeing with itself.
- `go test ./pkg/v3/modules/identity/` — the export decrypts to the pinned NIP-06
  key for the all-abandon vector; refusal parity with `reveal` asserted on both
  no-custody and extension identities; a wrong password does not open it.
- `go test ./pkg/v3/...`, `go test ./cmd/hyfae_ffi/`, `go build ./...`, and
  `GOOS=js GOARCH=wasm go build` over the touched packages are clean.
  `flutter test test/backend_contract_conformance_test.dart` passes 2/2.
- `backend/go.mod`: `btcd/btcutil` and `golang.org/x/text` moved indirect → direct
  (`go mod tidy`; both were already in the graph, no version change, `go.sum`
  untouched).

Left for the next slice, on purpose:

- **Import.** `identity` has no restore op — restore is a `hy_init` config field
  consumed by the boot state machine in `cmd/hyfae_ffi/account.go` (ADR 0037), and
  an account cannot be swapped under a running engine. Opening an ncryptsec on a
  new device therefore means a new boot input beside `sealedKey`, a new state in
  that machine, and the "a refused change changes nothing" invariant held again.
  Boot work, not a handler.
- The browser tier's cost at `DefaultLogN` is unmeasured; wasm runs the generic
  path as it does for Argon2.

**2026-10-28 — import path landed (boot work, as predicted).**

Landed:

- Two one-shot `hy_init` inputs beside `restore`: `ncryptsec` and
  `ncryptsecPassword`, both blanked by `redactedConfigJSON` (the reflection guard
  went red until they were, which is that test doing what it exists to do). Native
  and browser both accept them — a backup the user pasted is in the same category
  as the phrase they type at the restore screen, and it becomes the device's
  account only by being sealed into the device's own store. `sealedKey` stays
  browser-only, and the distinction is written down where a reader would otherwise
  assume it was an oversight.
- `resolveAccount`'s explicit branch is now three-way (create / restore / import),
  with `adopt()` turning whatever arrived into (identity, envelope content,
  phrase). The envelope holds a **phrase** for a created or restored account and a
  **bare key** for an imported one, because NIP-49 carries a key and no seed.
  `restoreSealed()` reads either back — phrase first, key second.
- `accountAnswer` gains `SealedContent`, and `identity.changePassword` re-seals
  *that*. Guarding on `Mnemonic` instead (the obvious shape) strands an imported
  account behind a passphrase it can never change; `sealedkey.Seal` refusing to
  seal nothing is the only reason that bug surfaces as an error rather than as a
  key file that opens for nobody. It was caught that way, by the test.
- New reason `wrong-export-password`, deliberately not `wrong-passphrase`: the
  backup's password and this device's passphrase are two secrets by design, so the
  screen must re-ask a different box. Refusal order inside an import: the backup's
  password first (the gate), then the sealing passphrase's strength — pinned by
  asserting both orders against each other, since either assertion alone passes
  with the checks in either sequence.

Consequences, both honest and both needing copy rather than a fix:

- An imported account has **no mnemonic, ever** — `identity.reveal` refuses it (as
  it already refuses an extension identity), and a paper backup cannot be
  re-derived from it. `custody.Phrase`'s comment names the three states that mean
  "none".
- ADR 0042's rotation derives from the **seed**, which a NIP-49 export never
  contained. An account adopted this way can be exported again but cannot rotate;
  rotating it means restoring by words on some device first.

Verified: `go build ./...`;
`GOOS=js GOARCH=wasm go build -tags nop2p ./cmd/hyfae_ffi`;
`go test $(go list ./... | grep -v hyfsim)` all ok; `go test ./cmd/hyfae_ffi/`
including six new tests (import round-trip asserting the pubkey and the empty
phrase; wrong backup password → its own reason **and zero writes**, plus both
refusal orders; four malformed shapes → `corrupt-key`, not "type it again"; an
import never overwriting an existing account; an imported account unlocking; and
the native-tier change-passphrase round-trip above). `apidocgen` re-run produces
no diff — these are config inputs, not ops, so the three generated docs are
unchanged.

Still open: **no Dart sends these fields.** The screen that would (ticket 02's
"open a backup" affordance) does not exist yet, so the import is reachable from Go
tests and `hy_init` callers only. And the browser tier's scrypt cost at
`DefaultLogN = 16` remains unmeasured.

**2026-10-29 — the app sends them. The last "still open" above is closed except
the scrypt cost.**

Landed:

- `BootRequest` gained `ncryptsec` / `ncryptsecPassword`, and `toJson()` emits
  them under the spellings `engine.go:1673/1679` declares. Each field is one-shot
  like `restoreMnemonic`: it matters for the boot that consumes it and for nothing
  after, which is why the doc comments say so — a reader tempted to hold the
  backup password somewhere for later is holding a secret for no reason.
- `AccountGateMode.backup`, the gate's fifth state. The cold device now offers
  **"I have a recovery phrase" and "I have an encrypted backup" as peers** rather
  than a fallback chain, and the import form is reachable *only* from the create
  path: `restore` and `ncryptsec` onto a device that already has an account are
  refused `account-exists`, so offering it anywhere else would be a button whose
  only outcome is an error.
- Four fields in that form (blob, backup password, new passphrase, confirm), and
  three local refusals before anything boots: a blob that is empty, a blob that
  does not start `ncryptsec1`, and an empty backup password. Not impatience — an
  empty `ncryptsec` field is *indistinguishable from a boot that is not importing*,
  so sending one has the engine answer `locked`/`no-account` and carries the reader
  off the form they were filling in; and NIP-49 permits an empty export password
  while this app does not (`Encrypt` says so via `ValidatePassword`), so refusing
  it locally is the same rule enforced on the way in rather than a surprise later.
- `wrong-export-password` joined `AccountReasons.all`, and the reason it had been
  held out is written into its doc comment: `all` is what a screen must be able to
  render, so a reason enters with the field that can answer with it, not before.
  The coverage test now asserts every non-gate reason in `all` has a sentence, so
  the next reason the backend mints fails a test instead of shipping a blank.
- `accountFormCopy` takes `forBackup`, and `corrupt-key` on the import form reads
  "the backup you pasted" instead of "the key stored on this device" — the same
  engine answer about two different objects, and the stored-key sentence sends an
  importer to a recovery phrase they do not have. A parameter, not a fourth screen,
  so one refusal cannot read two ways depending on which widget caught it.
- Browser tier: the credential half of the boot crosses as five positional args
  (`bridge.init(passphrase, createAccount, restore, ncryptsec, ncryptsecPassword)`)
  and the worker adds the two fields to the config it hands `hy_init`. An import
  seals a new envelope exactly as a create does, so the existing
  `hyfaeNewSealedKey` write-back covers it — checked, not assumed:
  `identity_js.go:65`'s `Persist` fires for any explicit request.
- 13 l10n keys in `en` and `cs`. Czech avoids user-directed gendered participles
  ("a heslo k němu", not "které jsi zvolil") — the engine has no way to know the
  reader's grammatical gender and the address form should not guess.

Verified, with what said so:

- `flutter test` **630 passed** (619 before; +11 here). The new ones that carry
  weight: the import boots **three separate secrets** and asserts they stay
  separate (`ncryptsec` trimmed, `ncryptsecPassword`, `passphrase`, plus
  `createAccount: false` and `restoreMnemonic: null`); a paste that is not a backup
  never reaches the engine at all; `wrong-export-password` keeps the form, shows
  its own sentence, and keeps the paste in the field; `corrupt-key` on the import
  form names the backup **and not** the stored key, and the pre-existing unlock
  test now asserts the backup sentence is absent from *it*.
- A `toString()` test on `BootRequest`: the log-safe rendering says
  `backup: set` / `backupPassword: set` and contains neither the blob nor either
  secret. Nothing in `lib/src/core/ffi/` logs (established above), so this is the
  only place these strings could be printed by accident.
- **New gate on the Dart↔Go boot contract**, in Go:
  `TestInitEngineAdoptsABackupUnderTheNamesTheHostSends` marshals a config using
  Dart's exact spellings through `InitEngine` and then boots the *same* config with
  the fields renamed to unknown ones and asserts it refuses `no-account`. Before
  this, a field-name slip was silent green on both sides — Dart sends into a struct
  that ignores it, the engine boots a different account or none. Writing the test
  found that a *case* slip is not such a hazard at all: `encoding/json` matches
  field names case-insensitively when there is no exact match, so `ncryptSec` still
  lands. Only a genuinely renamed key drops, which is what the test now uses.
- `flutter analyze` clean on the touched files; `go build ./...` and
  `GOOS=js GOARCH=wasm go build -tags nop2p ./cmd/hyfae_ffi` ok;
  `go test ./cmd/hyfae_ffi/ ./pkg/ncryptsec/ ./pkg/v3/modules/identity/` ok;
  `node --check` on both JS files ok; `review_ui --skip_browser` **4/4 gates
  passed** (`check_no_emoji`, `lint_hardcodes`, `lint_native_select`,
  `validate_component_spec`).
- Per-file `dart format` only, on the three files whose delta was entirely my own
  lines; the rest left as found.

Not verified, stated rather than implied:

- **Render claims are UNMEASURED** — no browser on this host, so contrast,
  overflow, focus state and target size on a four-field form are unchecked. The
  widget tests stretch the surface to 1200×2400 to fit the form, which is the
  honest signal that it overflows the default test window; whether it overflows a
  real phone is not something these tests can say.
- The JS glue's argument names are checked by `node --check` (parses) and by
  reading, not by a web build being run. The Go worker side is compile-checked; the
  Dart→JS positional order is the sort of thing a positional signature hides, and
  nothing on this host exercises it.
- An imported account has **no phrase**, and the account screen says nothing new
  about that — `identity.reveal`'s existing refusal is the only surface. Ticket 02
  owns the copy that should tell the user so.
- The browser tier's scrypt cost at `DefaultLogN = 16` is still unmeasured, and
  importing makes it a boot-time cost rather than an export-time one.
