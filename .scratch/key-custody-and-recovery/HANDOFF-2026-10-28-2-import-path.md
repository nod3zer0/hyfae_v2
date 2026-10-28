# Handoff 2 — key custody & recovery, state at the second interruption

Supersedes the "next session" sections of `HANDOFF-2026-10-28.md` (that file is
banner-marked superseded; its §7 decisions and §8 read-first list are still the
right ones and are not restated here).

## 1. Objective and current goal

Objective (unchanged): make a copied key cheap to survive and expensive to
exploit — back the key up somewhere a normal user will actually use, and once
they say "my key was compromised" freeze its vouching power for every viewer
individually while a successor identity can be believed by attestation.

Current goal, narrowed: **ticket 01's import path** — open a NIP-49 `ncryptsec`
backup at boot and adopt it as this device's account. That is boot work in
`cmd/hyfae_ffi`, not an op: `identity` has no restore op, and an account cannot
be swapped under a running engine.

## 2. State of the working tree

- Committed and green: `a3344772 feat(identity): compromise alarm, migration
  attestations, viewer-local quarantine` (**ticket 04, complete** — see its issue
  file's Comments). Parent `8c2ce936` is ticket 03 (complete).
- Uncommitted, in empty-description change `vwuptozr`: **two modified files, and
  they are mid-edit.**
  - `backend/pkg/v3/account/account.go` — one added reason constant, **complete**.
  - `backend/cmd/hyfae_ffi/account.go` — a const alias (not yet gofmt-aligned) and
    two new `accountRequest` fields. **Nothing reads those fields yet.**
- Not build-verified since the edit (interrupted). Predictions, unverified:
  `go build ./...` compiles (unused struct fields are legal in Go);
  `gofmt -l` flags `account.go` (the const block's `=` alignment shifted);
  `go test ./cmd/hyfae_ffi/` **fails** — `config_log_test.go` walks every string
  field of `engineConfigSpec` and demands each is blanked or allowlisted, and the
  two new fields are on neither list yet. That failure is the guard working as
  designed, not a bug.
- The tree is therefore **not silently broken but silently inert**: an
  `ncryptsec` field also does not exist on `engineConfigSpec` yet, so an import
  request cannot reach the policy at all. There is no path where a user's import
  is accepted and ignored.

## 3. Inventory — everything done in this work package

| Item | State |
|---|---|
| `docs/nips/compromise-and-migration.md` | **Done, committed.** The wire contract: three kind:1985 label values, quarantine effects, discovery answer, tally rules, limits. |
| ADR 0041 (last consequence rewritten), 0040, 0042 | **Done, committed** earlier. |
| `.scratch/…/issues/03-…md` | **Done, committed** — status `drafted 2026-10-28`, four answers recorded. |
| `.scratch/…/issues/04-…md` | **Done, committed** — status `implemented 2026-10-28` + Comments with the four decisions (freeze = no-further-accrual; feed drop landed; the ADR-0041 denominator contradiction; the test-shape deviation). |
| `backend/pkg/v3/modules/moderation/identity_state.go` + `_test.go` | **Done, committed.** Ops, derivation, `Quarantined`, `FeedAuthorsHidden`; 9 tests. |
| `backend/pkg/v3/modules/rating/quarantine{,_test}.go`, `rating.go`, `endorsements.go`, `rating_test.go` | **Done, committed.** Freeze on trust-share + endorsement ingest; 3 tests. |
| `moderation/moderation.go` | **Done, committed.** Logger capture, 4 op registrations, foreign-vote gate. |
| `repository/repository.go`, `sql/{notes.go,schema.sql,queries/person_labels.sql,db/person_labels.sql.go}` | **Done, committed.** `ListPersonLabelsWithValue` + index; sqlc file verified additive. |
| `backend/pkg/v3/modules/post/post.go` | **Done, committed.** `authorQuarantine` seam, `dropFrozenAuthors`, wired into the three per-viewer passes (all four feed sites). |
| `pkg/v3/API.md`, `frontend/BACKEND_API.{md,json}` | **Done, committed.** Regenerated after the last code change; a second regeneration produced no diff, which is how I confirmed `FeedAuthorsHidden` (not an op) is not emitted. |
| `backend/pkg/v3/account/account.go` | **Uncommitted, complete.** `ReasonWrongExportPassword = "wrong-export-password"`. |
| `backend/cmd/hyfae_ffi/account.go` | **Uncommitted, incomplete.** Two request fields + one alias; no policy uses them. |
| Ticket 01's import path | **Not working. Not wired. Not tested.** Design finished (below), code 90% absent. |

## 4. What was attempted since the first handoff

Closed ticket 04 (feed exclusion of a flagged author: seam, predicate, pass, three
call sites, one test with a non-vacuity check, docs, ticket record, commit). Then
started ticket 01's import path: read `account.go`, the two tier twins,
`config_log.go`, `pkg/v3/account`, `identity.RestoreKey` and the `ncryptsec`
package; added the new refusal reason and the two request fields. Interrupted
before touching `resolveAccount`.

## 5. What is verified, and what said so

All after the final code change to each area, native build:

- `go build ./...` — clean.
- `go test $(go list ./... | grep -v hyfsim)` — no failures (whole repo minus the
  one package that rewrites `verification.json`).
- `go test ./pkg/v3/modules/{post,moderation,rating}/` — all ok.
- 12 new tests exist: 9 in `moderation/identity_state_test.go`, 3 in
  `rating/quarantine_test.go` (`grep -c "^func Test"` on both files).
- Non-vacuity, twice: disabling the vouching freeze made both freeze tests fail;
  disabling `dropFrozenAuthors` made the feed test fail with both posts present.
  Both reverted afterwards.
- `GOOS=js GOARCH=wasm go build -tags nop2p ./cmd/hyfae_ffi` — ok (a wasm build
  *without* that tag fails inside libp2p/webrtc; pre-existing dependency skew).
- `flutter test test/backend_contract_conformance_test.dart` — 2/2.
- `gofmt -l` clean on every file I authored. `post.go` and
  `moderation_internal_test.go` are gofmt-dirty **in tree**; I confirmed against
  `@-` that post.go's two complaints predate my change and left them (repo rule:
  do not reformat what you did not write).
- The gopls diagnostic `cannot range over evt.Tags.FindAll("t") … iter.Seq` is an
  LSP artifact: `go build ./...` exits 0 with that line present.
- `jj status` showed `verification.json` untouched throughout; I never ran
  `go test ./pkg/hyfsim`.

## 6. Single next action

Wire the two new config fields, in this order, because until they exist the
import request cannot reach the policy and the red guard test cannot go green for
the right reason:

1. `cmd/hyfae_ffi/engine.go` (~line 1667, beside `SealedKey`): add to
   `engineConfigSpec` —
   `Ncryptsec string \`json:"ncryptsec"\`` and
   `NcryptsecPassword string \`json:"ncryptsecPassword"\``, with a comment saying
   both are one-shot boot inputs, never stored, and that the second is *not* the
   sealing passphrase.
2. `cmd/hyfae_ffi/config_log.go`: `config.Ncryptsec = ""` and
   `config.NcryptsecPassword = ""` — neither belongs on `logSafeConfigStrings`.
   Then `go test ./cmd/hyfae_ffi/ -run Config` should go back to green; if it
   stays red it is naming a third field I have not found.
3. `gofmt -w cmd/hyfae_ffi/account.go` (only that file).

Then implement §7. Do not describe ticket 01's import as started-in-a-usable-sense
until §8's tests pass.

## 7. The decisions already taken on the import path (design done, code absent)

Write the policy in `resolveAccount`; it is build-tag-free so both tiers inherit
it, which is that file's whole reason to exist.

- **Three explicit requests, one branch:** `req.CreateAccount || req.Restore != ""
  || req.Ncryptsec != ""`. All three keep the existing `ReasonAccountExists`
  guard *first* — replacing an identity is the most destructive thing here.
- **Order of refusal:** export password **before** the device passphrase,
  mirroring `changeAccountPassphrase`'s stated rule ("the field that gates the
  operation is the one worth failing on"). The ncryptsec is what identifies the
  account; the sealing passphrase is a new requirement this boot imposes.
- **What goes in the envelope:** `sealedkey.Seal` seals an arbitrary string. A
  create seals its mnemonic; a restore seals the typed phrase; an **import seals
  the decrypted hex key**, because NIP-49 carries a key and no seed — there is
  nothing else to seal.
- **`accountAnswer` gains `SealedContent string`** — whatever this account's
  envelope opens to. `Mnemonic` stays mnemonic-only (empty for an imported key, so
  `identity.reveal` refuses honestly, as it already does for extension
  identities). `changeAccountPassphrase` must re-seal `SealedContent`, not
  `Mnemonic`, or an imported account could never change its passphrase. Its
  existing guard becomes `acc.SealedContent == "" || acc.Blob == ""`, which still
  refuses extension identities.
- **Unlock must learn to read both payload kinds:** at `account.go:197`, try
  `identity.RestoreMnemonic(content)`, and on failure `identity.RestoreKey(content)`.
  Both functions exist; no new identity code. `sealedkey.Open` has exactly two
  call sites, both in this file, so the blast radius is one line plus this
  fallback — the second site (`:252`) discards the payload and is unaffected.
- **Refusals:** `ncryptsec.ErrWrongPassword` → `ReasonWrongExportPassword` (new,
  added); malformed / unsupported version / implausible `LOG_N` / a key that will
  not decode → `ReasonCorruptKey`, which already means "re-asking cannot fix it".
- **Both tiers accept the input** — like `Restore`, it is something the user typed
  or pasted, not a second source of truth about the device's key (which is why the
  native tier still ignores config `SealedKey`).
- **Consequences to record in the ticket when this lands:** an imported-key
  account has **no mnemonic**, so `identity.reveal` refuses and paper backup
  cannot be re-derived; and ADR 0042's rotation works from the seed, so an account
  adopted from an `ncryptsec` of a rotated key **cannot rotate again** until it is
  restored by words. Both are honest, both must be said in copy, neither is a bug
  to fix quietly.

## 8. Tests to write (none exist yet)

- Round-trip: `resolveAccount` with `Ncryptsec` + correct password on an empty
  store → identity whose pubkey equals the exported key's, envelope persisted,
  `Mnemonic == ""`, `SealedContent == <hex key>`.
- Wrong export password → `ReasonWrongExportPassword`, **and the store still holds
  nothing** (the refused boot changed nothing — the invariant the ticket names).
- Malformed / truncated / wrong-prefix / absurd-`LOG_N` → `ReasonCorruptKey`.
- Import requested while an account exists → `ReasonAccountExists`, envelope
  untouched.
- **Unlock of an imported account:** reopen the persisted envelope with the
  passphrase via the mnemonic-then-key fallback → same pubkey, `Mnemonic` still
  empty; then `changeAccountPassphrase` on it → succeeds, and the *new* passphrase
  unlocks it.
- Weak sealing passphrase with a correct export password → `ReasonWeakPassphrase`
  (pins the refusal order above).
- Reuse `account_test.go`'s existing fake `keyStore`; `ncryptsec.EncryptAtLogN`
  with a low `logN` keeps the suite fast.
- Check `backend/pkg/v3/account/account_test.go` — it pins the reason vocabulary
  and very likely enumerates the constants, so the new reason probably has to be
  added there. **Unverified.**

## 9. Verification boundaries

- Render gates cannot run in this environment (no browser): every contrast,
  overflow, target-size and responsive claim for tickets 02/05 is UNMEASURED, and
  a skipped render gate printing exit 0 is not a pass. Browser-free gates work:
  `design_doctrine_guard_test.dart`, `theme_contrast_test.dart`.
- Nothing about the import path has been compiled, run, or reasoned about at the
  Dart layer: `hy_init`'s config gains fields nobody on the Flutter side sends
  yet. Ticket 02/05 own that wiring; until then the feature is Go-side only.
- `ncryptsec` interop rests on NIP-49's published decryption vector in
  `pkg/ncryptsec`'s tests (that is real and passes); the browser tier's cost at
  `DefaultLogN = 16` is still unmeasured.
- `flutter_secure_storage` remains absent from `pubspec.yaml`; Linux desktop vault
  coverage is still ticket 02's open question, unresolved.
- The NIP-32 quotes in `docs/nips/compromise-and-migration.md` came through an
  unexpected proxy URL rather than the canonical one; three fetches agreed
  verbatim, but treat the exact wording as second-hand.

## 10. Remaining work, in order

1. **§6 then §7 then §8** — finish the import path. *Why first:* it is the only
   half-written code in the tree; leaving it means an unexplained red guard test
   that the next session will mistake for its own doing. *Traps:* the
   `config_log_test` reflection walk; the const-block gofmt alignment; the
   reason-vocabulary test in `pkg/v3/account`.
2. **Ticket 01 close-out** — append the Comments section (what landed, the
   no-mnemonic and no-rotation consequences above, the browser cost still
   unmeasured), `jj status` (watch `verification.json`) → `jj describe` → `jj new`.
3. **Ticket 02 — vault save + separate passphrase prompt + download fallback.**
   Resolve its three recorded open questions *in the file* before coding (Linux
   carrier, Android/iOS wiring, download vs copy-text). `secret_store_seam.dart`
   copies `account_store_seam.dart`'s conditional-import shape exactly; never
   pre-ticked; never "secure backup"; three-valued write verification; ARB keys in
   **en and cs**; plus the cheap guard that no op request payload ever reaches a
   log (nothing pins it today).
4. **Ticket 05 — the UI.** Doctrine first. Never render the compromised key's own
   affirmation; the tally ships the two numbers the engine actually computes
   (`Attestations` / `TrustedAttestations`), **not** ADR 0041's "24 people you
   trust most" — that contradiction is recorded in ticket 04's Comments and still
   needs an ADR edit or a code change.
5. **ADR 0041 edit** (or `migrationState` change) so prose and engine agree.
6. **Final gate sweep**: full `go test` minus hyfsim, `flutter test`, wasm build,
   both Flutter gates, `jj describe`/`jj new`.

## 11. Most likely to be false, or out of date, within a week

1. **"The ncryptsec import works."** Two struct fields and a new reason string are
   all that exist. Anyone who reads `accountRequest.Ncryptsec`'s doc comment will
   reasonably believe the feature is there.
2. **"The working copy's tests pass."** `config_log_test.go` is expected red right
   now — deliberately, and only until §6 step 2 — but a session that assumes green
   at the start will misattribute it.
3. **"The engine's quarantine protects a user from other clients' behaviour."**
   No other client writes or honours these label values, and `key-compromised` is
   unregistered vocabulary; the design's own docs say so, and it is easy to forget
   when reading the tests, which are entirely self-contained.
