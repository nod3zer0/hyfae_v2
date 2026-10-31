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

## Implementation notes

Landed so far (2026-10-31): design item 1 and the `net.state` sink —
`pkg/v3/network/netstate.go` (`CoordSnapshot`, the three panels,
`CoordRecorder`, `NetState`), the increment sites in `fulfiller.go`,
`backfill.go`, `rendezvous.go` and ticket 01's publisher,
`NetworkView.KnownRelayIDs`, `Backfill.Pending`, and the read as the `net`
module's `state` op (`cmd/hyfae_ffi/netstate_host.go`, wired by
`wireCoordinationTelemetry` in `wire_coordination.go`).

Still open on this ticket, deliberately left as separate units of work:
`log_sink_debug.go` with the `verboseLogging` switch and the
containment/release-posture tests, and the Flutter Network panel (which the
ticket already defers to after ticket 03).

**The sim export landed next** (same day): `pkg/hyfsim/netstate.go` appends
`<runDir>/netstate.jsonl`, one line per persona per snapshot —
`{turn, persona, pubkey, state}` where `state` is the same
`network.CoordSnapshot`. Each relay-mode persona gets its own
`network.NetState` in `standSimCatchup` (installed on that persona's Backfill
and Fulfiller, which is where the two reporting components stand), and
`writeSnapshot` drives the append, so the file shares the snapshot cadence.

Deviation, with the arithmetic: the ticket said *per turn*. The counters are
cumulative, so a window's spend is a subtraction between two rows and the
coarser grid loses nothing, while 5 342 turns × 25 personas would put ~130k
copies of this struct (tens of MB) in the run dir for no extra information.
`--snapshot-every` is the knob for a run that needs finer resolution. A run
whose personas never stood the catchup legs (fake wire, `--no-backfill`)
writes **no file at all** — absence must stay distinguishable from "stood and
counted nothing".

Four departures, each with the reason.

1. **`net.state` is an operation, not `hy_net_state()`.** The C ABI is a
   fixed seven symbols (`cmd/hyfae_ffi/main.go:24-83`); reads ride the
   `hy_send_json` module/operation envelope. A new export per panel would mean
   re-shipping the Dart bindings for every read, and the screen calls the
   envelope anyway.
2. **It is its own host module (`net`), not an op on `relay` or
   `rendezvous`.** The figures span rendezvous, the relay module, and two
   components that are not modules at all. `suggesthost`/`relayhost` are the
   in-tree precedent for a composition-root host; a module claiming another's
   counters is how a figure comes to disagree with itself.
   Consequence: the op is outside the generated API docs, which enumerate the
   library module registry only (verified — `suggesthost` is absent from
   `frontend/BACKEND_API.md` too), so `go run ./cmd/apidocgen` is a no-op for
   this change.
3. **Two Indexing fields are unanswered, not approximated.**
   `NewestListAgeSeconds` is `-1` (unknown) because the newest edition's stamp
   lives in `node_relay_list_versions`, which `NodeRelayListRepository` does
   not expose; `HeldAuthors` stays `0` because "authors with ≥1 held item" is a
   distinct-author count over the note table that no read provides. Both need a
   query in the generated layer — a change of its own, and the `-1` sentinel
   exists so an absent figure cannot be read as a fresh one (the test asserts
   it).
4. **The relay-list emit is counted at the enqueue, not at the socket.**
   `DeliveryQueue` owns delivery (10 retries inside 24 h) and exposes no send
   callback, so the field means "editions this node produced" — never more
   than what went out, which is the direction an amplification budget must not
   be wrong in. `CountersPanel.Emitted` is therefore a *production* counter;
   ticket 07 should read it as such, and a wire-side figure remains the sim's
   `events.jsonl` job.

`CoordRecorder` is an interface with `*NetState` as its default zero
(`(*NetState)(nil)`, nil-receiver-safe methods) rather than a nil interface:
the increment sites are unconditional one-liners and an unwired component
counts nothing instead of panicking. `Rendezvous` cannot default the field in a
constructor — the engine builds it through its `New` hook — so it goes through
`recorder()`, which applies the same zero in one place.

Tests written: the payload-field walk (mutation-verified: a `Content string`
added to `IndexingPanel` fails it), counter equality against the recorder, the
fulfiller drift guard (refusal *reasons* distinguished — `trust-gate` vs
`no-name-index`, and an unwired recorder answering the same verdicts), nil and
unwired readability, `Backfill.Pending` ordering and read-only-ness, and the
composition-root read (`TestNetState_OpReportsWhatTheNodeDid`: pin → the op
says the list is published, names the relay, counts one emit, and the pin is
listed whether connected or not).

### Residual risks, not fixed here

- `NetState` records declines in a `map[string]int` with no bound on distinct
  reasons. Today the keys are all literals in this tree; when ticket 05's
  `Decision.Reason` strings arrive they must stay an enumerated set, or this
  becomes the one unbounded structure on the diagnostics path.
- The recorder is per init cycle: `netState = nil` at logout, so counters
  restart there rather than at process start. A "since install" figure does not
  exist.
- The snapshot's relay list is `liveness ∪ pinned`. A relay known only from
  someone else's kind-10002 is deliberately absent (issue 09 keeps it
  undialable anyway), so the panel is a connection story, not the directory —
  the directory's own numbers are the Indexing panel's job.
