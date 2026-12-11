# 23 — the fresh-boot schema verification; the census and idle-storm fixes

Date: 2026-12-11 ~19:00. The performance-measurement run found three
bugs; two fixed here, the third (the unlock bounce-back) archived
with its evidence.

## 23a — fresh-boot search failure (FIXED)

"Search failed: sqlite3: SQL logic error: no such table: nodes" (and
note_tags) on a brand-new wasm account; a reload healed it. The
snapshot on disk was verified CLEAN (integrity_check ok, all tables
present, 44 nodes / 721 notes / 151k note_tags rows — pulled out of
OPFS and inspected with the sqlite3 CLI), so the corruption was the
LIVE boot's in-memory state, not the file. The exact mechanism stayed
unproven despite finishing the boot sequence (the verifyCoreTables
probe itself caught a second real gap: notes_fts is created OUTSIDE
schema.sql, so any verification right after the exec would false-pass
past it).

Fix: the core-tables verification runs in finishStore AFTER the
schema exec AND the FTS init; a missing core table re-runs both
(idempotent) and verifies again before the store reaches any caller;
a second failure is fatal. Tables verified: notes, note_tags, nodes,
ratings, note_embeddings, feed_pool_posts, wot_self, wot_peers,
wot_epoch, notes_fts.

## 23b — the tag census read once and never again (FIXED)

YOUR TAGS showed 0 for every tag mid-session while the feeds held
hundreds — the census was a one-shot read at boot. It now watches the
ingest signal: every post.ingested tick re-runs it, so the counts
follow the holding store continuously.

## 23c — the idle retry storm (FIXED at three call sites)

The resource measurement caught the app burning ~100% of one core at
IDLE, driven by ~26 engine op timeouts per 30s:
- moderation.postLabels ×30 — the media area's effectsEnabled read
  fired the FULL per-post labels read per media card per build. It
  now reads the card tier's batched cache (which already carries the
  field).
- notification.list ×14 — the debounce was TRAILING-RESET (cancel +
  re-arm), so a steady notification stream delayed refresh forever
  while each delayed attempt burned and retried. Now leading+trailing
  with a 2s floor: at most one refresh per window, the trailing timer
  covers the remainder.
- post.trendingTags ×15 — the autoDispose FutureProvider re-read per
  feed build. Now a 30s cache keyed by limit, aged by the ingest
  signal (5 ticks) or wall time.

## 23d — the unlock bounce-back (ARCHIVED, open)

The perf account's unlock entered the app (feed requests fired) and
bounced back to the device-accounts screen within ~25s, repeatedly,
on a clean reload. No EngineInit/identity error in the console; the
engine stayed alive (timeouts kept arriving after the bounce). The
account-gate's return path under boot-storm timeouts is the suspect,
but the trigger is unproven — next session's first item with a fresh
slot and the :8080 dev server's own logs.

## Resource measurement (the ask, Chrome headless, fresh 5-tag account)

Baseline/approach numbers (renderer PID isolated via /proc):

| Phase | CPU | RSS |
|---|---|---|
| Idle after settle | ~100% of one core (the 23c storm) → post-fix expected low single digits | 880→1019MB across the session |
| Scroll storm (6× up/down, 12s) | 11% of one core, +24MB | 903MB |
| Media-heavy scroll (5 screens, 7.6s) | 104% of one core, +36MB | decode+raster dominated |
| Join-tag burst (subscription + backfill, 18s) | 18% of one core, +9MB | 1057MB |
| JS heap (main thread) | 28MB of 4192MB limit | 66 resources, 8.4MB transferred |

The wasm worker's heap is separate and not directly readable; the
renderer's RSS includes it (Go heap in wasm linear memory). The idle
storm was the dominant cost by far — fixing 23c is what makes the
app cheap at rest.

## Verification

sql suite green (with the new verifier test); home/ffi provider tests
17/17; analyze 0; full flutter suite (bg) at write time; wasm
rebuilt.

## 23e - the unlock bounce-back: not reproducible (2026-12-11 ~21:00)

Ticket 23d's repro (unlock -> app -> back on the device-accounts
screen ~25s later, no console error) did not reproduce under a
controlled run: fresh unlock (keep-me-signed-in both checked and
unchecked), 5+ minutes in-app, reload with an enrolled resume booting
straight back in, scroll and Discover widening, a starving thread
screen - no bounce in any of it. Static side checked too: the only
`bootstrapApp` callers are main's probe and app.dart's `_boot` paths;
nothing re-boots on a timer or on lifecycle events, and `sessionHeld`
(resume) is consumed exactly once per boot with an explicit
credential required to clear it.

The 25s return in the original measurement is plausibly its own
artifact: on the picker's layout, "All accounts" sits within a couple
of pixels of the unlock button's recorded y - a mis-aimed tap
navigates back to the picker after the feed had already loaded, which
reads exactly like a bounce. Archived with that verdict; reopen only
with a fresh reproduction that distinguishes navigation from boot
failure.

## 23f - thread screen: bounded context poll, standing error (FIXED)

Reproduced while hunting 23d on the live bundle: a thread whose
engine reads starve shows an endless spinner. Two defects, both in
`post_screen.dart`'s context poll:

1. The 3s poll re-ran `_fetchPostAndReplies` while the previous pass
   was still in flight, and every pass entered with `_error = null`,
   wiping the failure sentence the reader had just been shown. A read
   that keeps timing out produced spinner -> error -> spinner,
   indefinitely - the visible "feature freeze" while the rest of the
   app stays alive.
2. Nothing bounded the poll: as long as replies stayed missing, the
   passes kept going forever.

Fix: the poll tick stands down after 5 consecutive failed passes
(the outbox's bounded-attempts shape), skips a tick while a pass is
in flight, and poll-initiated passes no longer erase `_error` - only
a reader act (retry, ask-network, fetch-anyway) or a fresh navigation
does. The error panel with its Retry button is where a starved thread
lands, the same place every other failed surface lands.

Testing: the poll never armed under the test binding (pumpAndSettle
cannot complete under a periodic timer), which is why the unbounded
poll shipped untested. `PostScreen` gains `debugArmContextPoll` for
the test that owns the real surface - it pumps explicit durations and
asserts the sentence stands, the sends stop at the budget, and the
reader's Retry recovers the thread.

Verification: load_more_thread_test + comment_thread_provider_test
8/8; analyze 0 errors (18 pre-existing warnings in files this change
does not touch); full flutter suite at write time; e2e bundle
rebuilt, engine wasm byte-identical.

## 23g - refused sends leaked a live 4-second timeout timer (FIXED)

Found while re-pinning the notification burst test to 23c's
leading+trailing contract (the test still pinned the old
trailing-only shape and failed; the provider change in 23c had
missed it). Isolating the pair exposed a real `EngineHelper`
defect, not a test problem: when `engine.send()` itself throws
(a transport error on the wasm tier, a torn-down engine at
log-out), the refused path rethrows but leaves the wait future's
already-armed `.timeout()` timer running. Four seconds later the
abandoned future completes with an unhandled TimeoutException -
the `errors_patch.dart:40 Uncaught Exception {stack: undefined}`
noise the wasm logs show after every refused send. The non-zero
send-status path already called `futureEvent.ignore()`; the
thrown-send catch now does the same.

Test updates: the burst test now pins 23c's contract (leading
refresh at once, one trailing after the window, the 2s floor
holding a second burst's leading leg, a fresh burst after the
floor leading again), and keeps the container alive 6s past the
assertions so the regression the timer leak caused can never
hide behind a later test again.

Verification: notification file 7/7; full flutter suite +898 all
passed; analyze 0 errors (18 pre-existing warnings elsewhere);
e2e bundle rebuilt.
