# 08: Observability — one snapshot of indexing, providing and reading

Status: landed 2026-11-01 (snapshot + sink + sim export + verbose switch +
Flutter Network panel — all units closed; see the landed sections)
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

Still open on this ticket, deliberately left as a separate unit of work: the
Flutter Network panel (which the ticket already defers to after ticket 03) —
**landed 2026-11-01** (section below). The verbose sink that used to sit in
this sentence landed the next day and is described below.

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

## The verbose switch (landed 2026-11-01)

Five files under `cmd/hyfae_ffi/`, split so that the *release* posture is a
fact about which file the compiler picked rather than about a default value
someone might flip:

| File | Tag | Holds |
| --- | --- | --- |
| `log_sink_emit.go` | none | the shared half: `emitSinkLog`, `sinkModule`, `firstErrorAttr`, `capLogText`, `logEventTextCap` |
| `log_sink.go` | `!hyfdebug` | the vetted sink as it shipped before this ticket, plus `applyVerboseLoggingConfig` (report-and-ignore) |
| `log_sink_debug.go` | `hyfdebug` | the widened sink: `verboseLogging atomic.Bool`, the forwarding handler, `emitVerbose`, `verboseLogPayload`, the announcement |
| `log_sink_test.go` | none | the contract both builds owe — runs twice, once per tag |
| `log_sink_release_test.go` / `log_sink_debug_test.go` | each tag | the half only that build can answer |

The decision worth keeping:

1. **Build tag first, runtime switch second.** The tag answers the acceptance
   bullet "with `hyfdebug` absent, no code path can raise record verbosity" —
   in the untagged build the switch's implementation never touches a level, it
   only emits a report. The runtime bool exists *inside* the tagged build only,
   because a developer has to be able to turn tracing on mid-session, on a
   binary they already have loaded, in the middle of the repro they are chasing.
2. **Subtractive, not additive.** While verbose is on, the sink emits exactly
   one `verboseLog` event per record and *no* vetted `log` event. An additive
   rule would put two buffer entries behind every warning and leave the
   telemetry mirror running, which is precisely the thing the containment test
   has to survive; the subtractive rule makes "verbose on ⇒ the log path to
   telemetry is off" an invariant a test can read off the event channel rather
   than a filter it has to trust.
3. **A distinct event TYPE, not a payload marker.** A client build that
   predates this path drops an unknown type; a `log` event wearing a
   `verbose: true` field would be routed into the mirrored buffer by every
   client that forgot to update. The marker still rides every entry for whoever
   reads one out of band, but nothing keys on it. Same argument the store makes
   on the Dart side.
4. **The release build answers out loud.** An untagged init config carrying
   `verboseLogging: true` produces one warn `log` entry naming the field and
   saying it was ignored. The ticket asked for "rejected or ignored *and*
   reported" and the reason is real: the alternative is a developer reading an
   empty verbose section as an empty log, which is the kind of no-op that costs
   an afternoon.
5. **The switch is applied on every boot, unconditionally**, at the top of
   `InitEngine` before anything can log: the config's zero value is off, so a
   boot that did not ask is a boot that turns it back off after one that did.
   On the Dart side the request is compile-time too
   (`bool.fromEnvironment('HYF_VERBOSE')`, so a plain `flutter run` sends no
   field at all) — off is the binary's property, not a value that could arrive
   from storage.
6. **The Dart wall is structural.** `VerboseLogEntry` has no serializer method
   at all, so `exportText` cannot include one and `recordDiag` is never handed
   one; `_addVerbose` is `_add` minus the mirror line. The screen renders the
   ring, the copy button cannot reach it. The one `log` event a verbose session
   emits is the announcement itself, deliberately: its text is fixed, and it is
   what lets the *copied* report say "verbose was on during this session"
   without carrying a single verbose line.

Load-bearing detail: the forwarding handler overrides `Enabled`, not just
`Handle`. `slog.Logger.log` consults the *wrapper's* `Enabled` and then calls
`Handle` directly, which is what lets a Debug record reach us while the inner
handler stays at Info; a `TestSinkReachesDebugBelowTheInnerHandlersLevel` pins
it, because a reader who assumes the inner handler's level decides this would
write it the other way.

Deviations: the **web tier is not wired for the define** — the browser engine
has no log sink to widen, so the request would be a field nothing reads.
`verboseCapacity` is 512 (a trace, not a failure list; 256 Info lines cover
seconds) and the screen renders the newest 50 of them, since an unbounded
`ListView` of `Text` widgets is exactly how a dev screen becomes unscrollable
on the day it is needed. Attrs are capped at 32 keys and 400 runes per value at
the *producer*, with `attrsMore` naming what was dropped.

Tests, all four guard cases mutation-verified (each broken on purpose, seen
red, restored): the release build reports-and-ignores a verbose request and
still drops a `body` attr; the debug build forwards an Info record with its
attrs, *replaces* rather than joins the vetted entry on a warning, reaches
Debug below the inner handler's level, stops on switch-off while the error path
survives, bounds attr count and attr length; the Dart store routes a
`verboseLog` event to the verbose ring only, rings independently, and cannot put
one in `exportText`; and `test/verbose_log_containment_test.dart` asserts the
absence against the **actual encoded POST body** through the shipping
`client` seam, with a positive control that a vetted `log` line *does* reach the
collector — without which every absence in the file would also be explained by a
flush that never sends.

### The Flutter Network panel (landed 2026-11-01)

Design item 2d, the deferred half of this ticket: the three panels + the
per-relay usefulness readout live on Settings → Diagnostics now, as one card
under the failure ring. `net_state_provider.dart` reads the `net.state` op
through a 45 s `Timer(ref.invalidateSelf)` (never a periodic ticker, gated on
the screen existing), keeps the payload as `rawJson` and parses defensively —
a missing field reads as zero, never as a throw the reader has to debug.

The screen work's three calls, all doctrine-driven rather than taste:

- **Fold order is the focal-point decision.** The section was wired above
  the failure ring first and immediately broke two existing tests — the
  second entry tile fell under the 800x600 fold. The call: the failure ring
  keeps the top fold (it is what a reader opening THIS screen came for), the
  Network section goes under it, above the verbose tail. The old tests now
  scroll before asserting, the same lazy-ListView idiom the verbose lines
  already used. Baseline-measured, not argued: the two tests were re-run
  green on the pre-change files before the scroll fix.
- **A disabled relay never wears red.** The red icon is reserved for a relay
  that promised and failed; a relay the reader switched off gets the quiet
  icon plus the words "disabled by you" — assigning the act to whoever did it
  is the sentence copy always owed the reader.
- **The copy button pastes the wire truth.** `snapshot.rawJson` is the op's
  answer re-encoded, so wire fields the screen does not draw (the counter
  tallies) still reach the support case; the button is `onPressed: null`
  until a snapshot exists — ticket non-negotiable 3, pinned by a test that
  finds the disabled button and only then taps it.

Instrumentation finding (worth remembering beyond this ticket): the mock
engine's `ack` for an unstubbed op is recorded by the diagnostics store as a
*no-data op entry*, and an empty `{}` result payload counts as no-data too.
The diagnostics screen had never sent an engine query on open before, so the
moment this panel added one, every older test's buffer grew a phantom entry.
All buffer-asserting tests now stub `net.state` with a truthy payload.

Screen copy: 25 keys × (en + cs), plurals driven for every count ("No
relays known yet", "{rows} relays from {holders} lists", hit rates named
"answered: 2 of 3 names" — the proportion keeps BOTH sides, a lone hit count
would hide whether the index is tried at all).

Suite status: `test/diagnostics_network_panel_test.dart` (5 tests — populated
snapshot reads off the wire numbers, empty reading as true statement, error
keeps words readable + Retry re-asks, copy carries the exact JSON, disabled
until loaded) plus the four gate/en cs neighbor suites and the **full
frontend suite: 599/599 green**. `design_doctrine_guard_test` and
`theme_contrast_test` included; the token-only rules (HyfaeText styles,
0.5 full outline, no fontSize literal, no raw color) checked by the guard,
not by claim. Render gates remain UNMEASURED on this checkout (no browser;
the preflight says so), so every layout claim above is widget-tree
measured, not painted-pixel measured.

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
