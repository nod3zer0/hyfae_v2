# 01: NIP-49 `ncryptsec` export and import in the engine

Type: task
Status: export path implemented and tested (2026-10-28); **import path not
started** — it needs the boot state machine, see Comments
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
