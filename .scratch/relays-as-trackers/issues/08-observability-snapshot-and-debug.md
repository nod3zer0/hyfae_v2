# 08: Observability — one snapshot of indexing, providing and reading

Status: open
Blocked by: none (lands early — it is the instrument tickets 02-07
measure with). The app-facing panel lands last, once ticket 03's
per-relay rows exist to render.

## Problem

Nothing in the tree lets a human answer "what does this node actually
know, what is it serving, and why did it refuse me?" The counters this
spec needs already exist implicitly — the fulfiller decides to serve or
stay silent, the backfill emits wants, rendezvous ingests 10002s — but
they evaporate at the decision point. Consequences: ticket 07's budget
assertions would each invent their own counting, the ticket 06 metrics
gate has no measurement source, and debugging a "it just didn't load"
report means re-deriving state from log guesses.

The existing spine is half-built and should be extended, not bypassed:
`ctx.Log` → slog → `log_sink.go` forwards Warn/Error as a `log` engine
event → `frontend/lib/shared/diagnostics/diagnostics_store.dart` ring
buffer → `Settings → Diagnostics`. That spine carries **failures**. This
ticket adds the **state** path beside it.

## Design

1. **`pkg/v3/network/netstate.go` — `CoordSnapshot`, the single source
   of truth.** A plain struct (JSON-tagged, no payload fields) with
   three panels, mirroring the three questions asked of it:

   - *Reading*: live relays, subscriptions, pending gaps (author, since,
     attempts), wants emitted, direct sessions (peer, ICE verdict,
     bytes), last successful backfill per follow.
   - *Providing*: wants received, answered (per kind: Have / Referral /
     FetchReject + reason), declined with the `Decision.Reason` string
     from ticket 05's policy, bytes+items served per requester class
     (trusted / unknown-on-allowance / refused), welcome-allowance
     remaining per pubkey, budget usage against every `budgets.go`
     constant.
   - *Indexing*: row counts and newest-entry age for each index this
     spec consults — `nodeRelays` (NIP-65 directory), the author-name
     search index behind `searchNames`, the d-tag index behind
     `searchDTag`, SeenOn coverage (authors with ≥1 held item), plus our
     own published kind-10002's content and age (ticket 01).

   Counters are incremented at the emission/decision sites (fulfiller,
   backfill, rendezvous ingest, relay publish), behind a small
   `Recorder` interface so the network layer stays test-injectable, and
   exported by `Snapshot()`. **Doctrine note (spec): this is the only
   place these numbers are produced** — tests, the sim export and the
   screen all read it, so a figure cannot disagree with an assertion.

2. **Four sinks, one producer.**
   - `slog` Info on demand (a `net.state` op) and on demand only — not a
     ticker; a periodic dump in a simulation is flake bait and log spam.
   - **hyfsim per-turn export** (JSONL, same struct) — ticket 07's
     scale-run assertions read this file, not ad-hoc counters.
   - **FFI read** (`hy_net_state` next to the existing reads) returning
     the JSON, plus re-emission on state-change at a debounce so the
     screen can refresh without polling.
   - **`Settings → Diagnostics → Network`** section: the three panels, a
     per-relay usefulness table (ticket 03's scores), recent serving
     decisions with their reason strings, and a "copy snapshot" button
     alongside the existing buffer copy.

3. **Verbose attrs, opt-in and un-shippable (decision 11).** Today
   `log_sink.go` forwards message + level + module + the first `error`
   attr, and deliberately drops every other attr ("attrs are where a
   future call site would put the unreviewed thing"). For development
   speed that ceiling is lifted — **inside a build tag**:

   - `log_sink_debug.go` (`//go:build hyfdebug`) forwards Info/Debug and
     all attrs; the release file is untouched and is the only one that
     compiles into shipped builds — no passthrough code exists there to
     flip or audit.
   - Within a tagged build, a `verboseLogging` init-config switch,
     **off at boot always** — including in dev builds and `flutter run`.
     It is turned on deliberately, per session.
   - Verbose entries reach **stderr / browser console / the on-screen
     buffer only**. They never reach telemetry: they go into a separate
     typed list the telemetry payload builder has no way to read (a
     different type, not a filtered slice) — structural, same argument
     `diagnostics_store.dart` makes about note bodies.
   - Every verbose entry carries `verbose: true`, and while the switch
     is on the Diagnostics screen shows a standing line: *verbose
     logging is on — this buffer may contain private data; do not share
     it*.
   - The `CoordSnapshot` path is **not** the verbose path: its fields
     are enumerated at compile time (pubkeys, relay URLs, counters,
     reasons — never payload text), so the screen stays safe to share
     while verbose stays unsafe.

## Where

- `pkg/v3/network/netstate.go` (new) — `CoordSnapshot`, `Recorder`.
- `pkg/v3/network/fulfiller.go`, `backfill.go`,
  `pkg/v3/modules/rendezvous/rendezvous.go`, ticket 01's publisher —
  increment sites (one line each; the counting lives here).
- `cmd/hyfae_ffi/log_sink.go` + `log_sink_debug.go` (new, tagged) +
  `config_log.go` (the `verboseLogging` field, redaction unchanged).
- `cmd/hyfae_ffi/engine.go` / `wire_coordination.go` — the `net.state`
  op and the FFI read.
- `pkg/hyfsim/` — per-turn JSONL export of the same struct.
- `frontend/lib/shared/diagnostics/` + `modules/settings/diagnostics_screen.dart`
  — the Network panel.

## Acceptance

- `hy_net_state()` on a running node answers: which relays are live,
  which gaps are pending, what we answered and refused *and why*, how
  many 10002s are indexed and how stale, whether our own list is
  published and its age.
- A tester's "the images never load on this profile" is answerable from
  the Network panel + snapshot copy, without a debugger.
- Every budget constant in `budgets.go` has a matching snapshot field,
  so ticket 07's post-run assertions are field reads.
- With `hyfdebug` absent, no code path can raise record verbosity; with
  it present, verbosity is off until switched.

## Tests

- **Producer single-source**: drive a fake-fabric fulfiller + backfill,
  assert the snapshot's counters equal the counting-fake call counts —
  the guard that the instrument and the assertions cannot drift.
- **Verbose containment (the important one)**: with the switch on, a
  record carrying a payload-shaped attr appears in the sink buffer and
  is **absent from a telemetry flush body** (assert against the actual
  encoded POST body via the existing `client` seam / MockClient).
- **Release posture**: extend `log_sink_test.go`'s walk to assert attrs
  are dropped in the untagged build, and that an untagged init config
  carrying `verboseLogging: true` is rejected or ignored *and reported*
  (no silent no-op that later reads as "verbose was on").
- **Snapshot shape**: field-list test asserting no field's name or type
  can hold a note body/URL path (same style as the diagnostics-store
  "no field a payload could live in" argument).
- **Screen**: widget test that the Network panel renders a fixture
  snapshot, including the verbose warning line's presence/absence.
