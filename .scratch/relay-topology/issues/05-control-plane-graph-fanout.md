# 05 — Control-plane reads follow the social graph

Status: implemented

Blocked by: 04

Ticket 04 proved the hole twice over: 457 kind:30007 rows published across
three hubs and **0 delivered off their author's hub**, check-reach 3/68
against factcheck3's 114/117, each hub's ledger exactly its residents' own
row count. The cause is the subscription *plan*: the pump's control REQ
carries kinds and a since-cutoff only, and a filter naming neither author
nor tag selects no endpoint, so `Subscribe`'s empty-plan fallback gives the
node its own pinned hub — for the whole session. Annotations publish to
their author's hub and are read by that hub's residents.

Author-filtering the control REQ is not the fix: those kinds are
stranger-legitimate by ADR 0024's deliberate choice (labels, ratings,
replies, attached checks about a post the reader can already see are mostly
authored by people the reader does not follow), and ticket 04's own numbers
say hub-scoped exposure is 4.7× author-scoped (10,668 vs 2,272 viewer-slots
over 528 successful attaches). What is needed is a plan wider than the
author set and narrower than the world.

## Task

- A planning directive on `network.Filter` that lets a read plan from the
  social graph **without** the graph filtering what the relay answers; the
  graph set being `NetworkView.SelectByCoverageOutbox`'s existing cap-4
  set-cover, i.e. the relays `Convergence` already keeps connected, plus the
  pins.
- A replan trigger for the case ticket 03 could only sequence around:
  outbox knowledge arriving after the last follow-set change.
- Both pumps (FFI and sim) get the directive and the trigger; posts and
  discovery REQs untouched.
- The fan-out must be measurable, not asserted: report how many hubs each
  node's control subscription actually sits on.
- A scripted fabric test, then a fabric re-run compared against relayrun on
  the same extraction method (`crossHub` attachments, check-reach,
  cross-hub pairs and lag, hub ledgers, engine-error families).

## Answer

Implemented; the run numbers are pending (see *Open questions*).

Shipped as **ADR 0036** (`docs/adr/0036-graph-scoped-control-plane-reads.md`):

- `Filter.GraphScoped` (`pkg/v3/network/query.go`) — a planning directive,
  unmapped in `toNostrFilter`, so the wire REQ stays kinds-only;
  `TestGraphScopedDirectiveNeverReachesTheWire` holds that invariant.
- `Rendezvous.GetOptimalRelays` graph branch (`pkg/v3/network/relay.go`):
  coverage set-cover over self+following at `maxCoverageRelays`, unioned with
  the pins, ranked as any other plan. Day zero still plans nothing, so
  `Subscribe`'s pinned+bootstrap fallback still carries a fresh install.
  Tests: `pkg/v3/network/graphscope_test.go`.
- `Convergence.OnConverged(fn)` (`pkg/v3/network/convergence.go`) fires when
  a pass connects a hub the previous pass had not — the first pass is a
  silent baseline, and a pass whose dial failed keeps the growth pending so
  the signal lands when the hub is reachable. This is the trigger that lifts
  ADR 0024's "not re-established onto relays Convergence later adds".
- The FFI pump (`cmd/hyfae_ffi/engine.go`) sets the directive on the control
  REQ and hooks the trigger through `pumpReplanDebouncer`: a 30-second quiet
  period per Init cycle, one trailing rebuild per run of gains, a debouncer
  that dies with its cycle so a late timer cannot churn its successor. The
  sim pump (`pkg/hyfsim/relaynet.go`) does the same without the debounce —
  loopback dials cost milliseconds — and says so in its doc comment.
- `Subscription.Relays` reports the relays a stream is live on; the sim
  records it per persona and the report's relay section prints
  `hubs per node: min/median/max`, where 1 is the pre-ticket shape.

Scripted evidence, deterministic (`go test ./pkg/hyfsim -run Relay`):

- `pkg/hyfsim/relayfanout_test.go` — three hubs, one followed author, one
  stranger homed where nobody in the reader's graph publishes: day-zero plan
  is the pin alone → a follow edge does **not** widen it → the outbox fact
  alone does (no follow change after it, which is the ticket-03 gap) → the
  followed author's 30007 renders on the reader's `getContext`, the number
  relayrun recorded as 0 of 457 → and the stranger hub stays out of both the
  plan and the reads, with its own store holding the row so the absence is
  scope, not a failed publish.
- `pkg/hyfsim/relayverify_test.go` (ticket 03's run) now asserts the
  asymmetry instead of recording a symmetric hole: `eva_visible_contexts`
  0 → 1, `lena_visible_notes` still 0, and its stale comments corrected.

## Open questions

- **The fabric re-run has not run.** `runs/relayfanout` needs
  `E_INFRA_API_TOKEN` exported in the launching shell; it is absent from
  non-interactive shells here, and launching without it produces an all-idle
  run (the failure looks like a code fault, per the project memory). The
  guarded launch, once the token is in the environment:

  ```sh
  cd backend
  if pgrep -x hyfsim; then echo REFUSE; else
    go build -o hyfsim ./cmd/hyfsim &&
    rm -rf runs/relayfanout runs/relayfanout.log &&
    nohup ./hyfsim run cmd/hyfsim/relaydefault.yaml \
      --rundir runs/relayfanout --max-turns 3000 \
      > runs/relayfanout.log 2>&1 &
  fi
  ```

  Verify relay mode from sockets before trusting the numbers (3 hub
  listeners, established loopback connections), and keep the run sequential:
  the token is single-tenant, concurrent runs 429 each other.
- Whether the ~4 h cast actually re-plans often enough to matter is a
  question the run answers: the directive only pays once personas'
  kind:10002 lists arrive on the wire, and relayrun's coverage 154/154 says
  they do.
- Volume: the honest after-figure for "how much more does a node ingest" is
  hubs-per-node × that hub's control-kind volume, which the run reports. If
  it is uncomfortable, the cap (`maxCoverageRelays`) is the dial to turn, and
  it is shared with convergence — turning it down narrows both.
