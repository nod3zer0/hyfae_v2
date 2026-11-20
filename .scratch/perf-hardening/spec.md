# Performance hardening — the quality audit's still-actual findings

Status: settled - all tickets landed, verified-fixed, or explicitly deferred (round 4, 2026-11-19). open — grilling session opened 2026-11-18. Source audit:
[.scratch/audits/2026-11-18-quality-performance.md](../audits/2026-11-18-quality-performance.md),
re-verified against the tree after the moderation-hardening round
(tickets 09–16 merged into main).

## Re-check 2026-11-18

### Still actual (verified in code today)

- **H2 feed N+1**: `listAuthorFeedNotes` (post/post.go:2288) runs one
  unbounded `ListByAuthor` per followed author, filters kind/tags in Go,
  truncates in Go, and attaches tags per note — one SQLite connection
  serializes it all. The audit's own recommendation stands: push kind and
  limit into the author query, batch tag attachment with `json_each`,
  eventually one `author IN (...)` query.
- **H1 remaining — Snapshot copies**: `backfill.go` copies the whole
  note cache at :62, :1287, :1300 (`store.Snapshot()`). The cache bound
  landed (10k); the copies remain. Recommendation: a counted/predicate
  read on `ContentSource`.
- **H3 remaining — boot suggestion model**: re-base64ed every boot
  (~12 MB). Persist or lazily read instead.
- **M profile patches**: `twitter_feed_screen.dart:422` watches
  `authorProfilesVersionProvider` at SCREEN scope — every profile patch
  rebuilds the whole feed screen. Recommendation: watch the version in
  the card/avatar scope instead; delete the screen-level watch.
- **M browser pump**: `hyfae_worker.js:156` pumps on a fixed
  `setInterval` via `hy_poll_event_json` — back off when polls are
  empty, wake immediately on new engine output. Includes the low item
  (retire `hy_poll_event_json` when the ABI allows).
- **M ingest bursts**: `embedNote` runs per note in the subscription
  loop (post.go:3719) — bound the input and route bulk catch-up through
  the batched worker path.
- **M boot fan-out + subscription candidate rebuild** (assumed standing,
  not re-verified today): multiple components dial relays independently
  at boot; per-event subscription filter evaluation.
- **L**: split oversized units (post.go ~4000 lines and growing), stray
  binaries, the repeated 300ms debounce helper.

### Fixed since the audit

Note-cache bound, browser media budget, retired-wiki no-query, malformed
boot config, request waiters, avatar decode — and moderation ticket 16's
`FeedEffectsBatch` (the per-note rehydrate the audit did not yet know
about).

### New (introduced by tickets 09–16 — honest entry)

- **Per-post settings reads in the verdict core**: `feedVerdicts` reads
  effect prefs, the cw selection, and the post's suppressions per post
  per feed read — three small queries per post in the batched path. Fold
  into the page-level load the way the rehydrate and exclusion set are.
- **Co-flag stats per pair per read**: `CoFlagStats` runs per carrier
  pair (memoized per read, bounded by row size) — page-level or TTL
  memoization would help hot feeds.

## Grill topics (before tickets)

Round 1 frontier asked 2026-11-18 — settled:

- **Scope**: everything — every still-actual finding becomes a ticket,
  including the two new items from the moderation round.
- **H2**: staged SQL pushdown — stage 1 pushes kind + limit into the
  author query, stage 2 batches tag attachment (`json_each`), stage 3
  the single `author IN (...)` query; measurable after each stage.
- **H1**: counted/predicate read API on `ContentSource`; the three
  backfill `Snapshot()` sites convert to it.
- **Verdict core**: page-level load — `FeedEffectsBatch` loads prefs,
  the cw selection, and suppressions once per page and passes them into
  `feedVerdicts`; the per-note path keeps its per-post reads.
- **Profile rebuild**: card/avatar-scope version watch; the
  screen-level watch in twitter_feed_screen is deleted.
- **Ingest bursts**: bulk catch-up embeds route through the batched
  worker path with a per-note input cap; live creates keep the inline
  embed (latency matters there).
- **Boot fan-out**: re-verify first with a boot trace (the finding was
  not re-checked today), then gate early component starts on a shared
  network-readiness signal or shared dial budget.
- **Sequencing**: cost-first — H2 pushdown, verdict-core page load, H1
  snapshots, profile rebuild, pump, ingest bursts, fan-out; low-tier
  cleanups ride along.
- **Browser pump**: owner asked for the mechanics first — explanation
  given, re-asked in round 2.

### Coordination — hyfae-relay-resilience (2026-11-18, owner directive)

The relay-resilience workspace is reworking the relay rendezvous plane:
six changes (dead-relay failover + fallback ladder, stable fallback-route
advertisement, per-account participation ledger, weighted fair serving
queue, referral wire retirement, a new `network/intake_limiter.go`) whose
files include `network/backfill.go` (four of six commits),
`network/budgets.go`, `events.go`, `fulfiller.go`,
`rendezvous/rendezvous.go`, `relay/`, `rtc/`, `cmd/hyfae_ffi/engine.go`,
and the regenerated API.md/BACKEND_API.json.

Consequences for this slug:

- **Deferred, blocked by that workspace**: the H1 counted-read +
  backfill `Snapshot()` conversion (their hottest file), and the boot
  re-verify + shared gate (their exact plane). Both land on top of the
  relay-resilience merge.
- **Ticket 09's oversized-unit split excludes
  `cmd/hyfae_ffi/engine.go`** (touched by every commit there); post.go
  and the debounce helper stay in scope.
- **API.md / BACKEND_API.json regen churn**: whichever branch merges
  second regenerates both; no coordination needed beyond that.
- Everything else in this slug is safe now: the H2 pushdown and the
  verdict-core page load touch post/module + repository/sql only; the
  profile watch, browser pump, and ingest-embed items touch frontend +
  post module.
- Related, owner-owned: the main workspace's `tpupvvoz` edits
  `rendezvous/rendezvous.go`, which relay-resilience also touches —
  the merge order between those two is the owner's call.

### Settled (round 2, 2026-11-18)

- **Browser pump**: wake primitive NOW — the wasm engine exposes the
  queue state, the worker wakes immediately on output, and polling
  (including `hy_poll_event_json`) retires in the same change. The
  back-off design is superseded by this; the back-off constants are
  moot. Mechanics (Atomics/shared-memory vs an exported counter): the
  ticket's implementation call, informed by what the wasm build exposes
  — one final owner decision pending (round 3).
- **Constants** (accepted): embed input cap 8 KB per note; batch-embed
  when ≥10 notes queue; co-flag stats page-level memo only (no TTL).
  The pump back-off cap is moot with the wake primitive.
- **Bundling**: seven tickets now — 01 H2 stage-1 pushdown, 02
  verdict-core page load, 03 H2 stage-2 tag batching, 05 profile
  card-scope watch, 06 browser wake primitive + poll retirement, 07
  ingest batch-embed + cap, 09 low-tier cleanups minus the ffi split —
  two deferred behind the relay-resilience merge (04 H1 snapshots, 08
  boot gate), rationale in the coordination section.

### Settled (round 3, 2026-11-18) — session closed

- **Wake-primitive ABI shape**: shared-memory Atomics — the engine
  writes the queue length to a fixed offset in its exported linear
  memory; the worker calls `Atomics.wait` on that offset (legal in a
  worker) and wakes instantly on change, with a 1s timeout as the
  safety-net poll. Zero idle wake-ups, immediate delivery. The ticket's
  first step verifies what the wasm build actually exports (linear
  memory + where the queue length lives or can live); the poll
  retirement (and `hy_poll_event_json` with it) rides the same change.

All frontier questions answered; no open branches. Tickets 01–03, 05–07,
09 land now; 04 and 08 stay deferred behind the relay-resilience merge.

### Settled (round 4, 2026-11-19) — the relay-resilience merge landed

- **Ticket 04 (H1 snapshots)**: unblocked and AGREED — implement now,
  scoped against the merged backfill.go, exactly as round 2 settled
  (counted/predicate read on ContentSource, three Snapshot sites).
- **Ticket 08 (boot fan-out + shared gate)**: verify-then-fix —
  re-verify against the merged boot plane; implement the shared gate
  only on a confirmed standing finding; close as verified-fixed
  otherwise.
- **Ticket 06 deviation accepted**: the shipped wake primitive is
  setTimeout(0) + a 500ms safety net, NOT the round-3 Atomics design.
  The deadlock fix changed the landscape; the tick hop is
  imperceptible against network-driven arrival. Atomics stays
  unwritten; round 3's decision is amended.
- **Sweep-ticket 12 M2 (mute-aware census count)**: in scope.
- **Sweep-ticket 12 M4 (request-scoped engine)**: in scope — thread the
  engine through CommunityTagContributors and
  AttachmentVerdictsForPosts (nil-param keeps fakes compiling).
- **M3 / H2 stage 3**: stays deferred until measurement justifies the
  cursor redesign.

Sequencing in ui-redesign/spec.md (perf 04 after the pins batch; 08
last).

### Ticket 08 — verified-fixed (2026-11-19)

The boot fan-out finding does not stand against the merged plane:

- Every dial converges through `ConnectionManager.dial`, which POOLS
  connections per relay id (`c.conns[ep.Relay.ID]`) — the pump's plan
  dial, the media signaling leg (`relayleg.Stand` over the same
  `netConn`), the day-zero backfill, and the failover probers all
  return the same pooled connection for a relay they both touch. The
  ConnectionManager IS the shared gate the finding asked for.
- The pump/replan architecture (`standPump`, `startMu`, supersede
  rules) is the boot-time coordination: one standing plan, teardown
  and restand serialized, filters read fresh per replan — not per
  event.
- Relay-resilience added the convergence/failover plane with its own
  budgets on top of the same manager.

The ticket closes as verified-fixed; no shared-gate work is needed.
