# 03 — Name-save freeze + the 4-second timeout storm: the mirror checkpoint was the one holder the yield couldn't see

Status: done (2026-12-10)

## The report (owner, 2026-12-10)

1. "tried creating account and assigning nickname and it froze" —
   the name screen's Save never returned; console shows three
   `TimeoutException after 0:00:04` from `ProfileService.set` →
   `sendCommand` (`retries: 2` did its job, all three attempts timed
   out) and each surfaced as `Uncaught Exception` from
   `timer_patch.dart`.
2. "it seems that this happens when user waits before assigning
   nickname for some time" — the timing detail that pins the cause.
3. A second run (13:07, fresh profile): `no-account` boot, then ~20
   back-to-back 4-second timeouts from screen-mounted reads with no
   module tags.

## Root cause of the freeze: the mirror's checkpoint beat

The foreground-yield fix (ticket 09, fifth round) coordinates the
ingest loops against foreground ops — but there was a third holder of
the wasm tier's single store connection it never covered: **the mirror
plane's OPFS checkpoint** (`mirror_js.go`'s `checkpoint`). The
user's wait is the missing ingredient:

- While the reader sits on the name screen, the boot burst (1090
  knowledge events at 12:59:10 in the first log) writes the live db;
  every commit marks the mirror dirty (`CommitHook`), and the
  `mirrorCheckpointEvery = 500` threshold plus the 10 s idle beat both
  demand a checkpoint.
- The checkpoint is a **whole-file Backup copy** that holds the pool's
  one connection for its entire duration.
- The beat goroutine is not an ingest loop, so `maybeYieldForForeground`
  never runs in it, and `foregroundOps` says nothing to it: when the
  reader finally taps Save, `profile.set` queues behind a copy that
  does not know it should stand down.
- `retries: 2` re-issued into the same wall: 3 × 4 s, then the error
  landed. (The `Uncaught Exception` framing is the wasm JS runtime
  reporting every timer-callback throw through `errors_patch.dart`
  regardless of the awaited catch above it — the UI-side catch in
  `_save` did run; the visible defect was the ~12 s hang plus the log
  spam, not an escaped error.)

The 13:07 storm is the sibling: a fresh profile fires ~20 screen-mounted
idempotent reads inside the same congestion window, and the retry
adoption (ticket 09's "29-provider triage") had covered the loudest
surfaces only — the remaining ~25 call sites still shipped the default
4 s / 0 retries.

## Fixes (2026-12-10)

1. **The mirror checkpoint now stands down for foreground ops**
   (`backend/pkg/v3/repository/sql/foreground_gate.go` +
   `mirror_js.go`): `WithForegroundWaitGate` hands the store the
   engine's `foregroundOps` predicate; `checkpoint` consults it BEFORE
   acquiring the connection and pauses until the gate clears or the
   context's deadline bounds the wait (the deadline matters — one
   stuck op cannot retire the durability loop; the beat retries next
   interval). Wired in `engine.go`'s `NewStore` call, the same counter
   `handleRequest` books every UI op under. The gate is checked before
   acquisition deliberately: once the copy holds the connection it
   must finish — starting-and-fighting would just be a failed backup.
2. **Retry adoption for the remaining idempotent reads** (frontend):
   `retries: 2` on the read-only query sites in verdicts,
   saved_posts, standing_roles, moderation/settings screens, identity
   (whoami/state), identity_status, mutes, hidden-log, suggest tags,
   tag people, trending tags/objects, blocked tags, comment list,
   coverage, cw categories, flagger roster/detail, group policies,
   participation, people recommend, relay map, retention
   get/preview, topic candidates, and the six rating reads. Writes,
   the search box's per-keystroke query, `media.get` (own 60 s
   budget), `previewGet`, and the irreversible ops stay un-retried by
   the existing rule.
3. **`profile.fetch` (the enrichment ask) re-issues too**: it fires
   from the feed's first results inside the congestion window, was a
   guaranteed 4 s timeout per boot with a firehose, and is
   effect-idempotent (the engine drops a kind-0 it holds newer; the
   REQ re-publish costs one relay ask).
4. **New js contract tests** (`foreground_gate_test.go`, both green
   under wasmtest's Node harness): the wait loop releases when the
   foreground op clears, and a never-clearing gate answers the
   context's deadline instead of parking the beat forever. The
   pool-level race is deliberately NOT asserted under Node — a
   synchronous `sqlite Exec` there blocks the event loop and starves a
   concurrent goroutine, which is a harness limit, not a product
   property; the loop shape is the same one `maybeYieldForForeground`
   already proves under the same harness.

## Verification

- `make wasmtest`: all suites PASS (includes the new
  `TestCheckpointWaitLoop*` pair via the store's mirror filter).
- `flutter analyze lib test integration_test --no-fatal-infos`:
  0 errors.
- `flutter test`: **+889, all passed** (5 skips, pre-existing).
- Pre-existing ffi failures unchanged (verified against the clean
  base: `TestDemoSeed*`, `TestInitDoesNotBlockOnPumpDials`,
  `TestNetState_OpReportsWhatTheNodeDid`, plus the three rendezvous
  ones ticket 09 already recorded — none touched by this change).
- `go build ./...` + js vet clean on both tiers.
- All six e2e flows green on the rebuilt bundle
  (`transport_defaults` first per its own doc, then avatar_reload,
  compose_image, cors_image, p2p_two_tabs, unlock_twice);
  `web/hyfae.wasm` byte-identical with `build/web-e2e`'s.
- A mid-session `jj restore` (the double-comma cleanup) had reverted
  11 of the retry-adoptions; re-applied and re-verified — the final
  file set above is what the suite ran against.
