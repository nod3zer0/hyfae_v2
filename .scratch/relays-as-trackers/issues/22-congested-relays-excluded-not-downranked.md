# 22: a confirmed-congested relay is excluded from selection, not just down-ranked

Type: task
Status: resolved 2026-11-07 (fresh fabric/net.state validation remains in 11)
Fixes: 11-reads-starve-behind-one-congested-pinned-hub.md (Q1, the open
question ticket 20 could not close within its own scope)

## Context

Ticket 20 built the consumer side of read-subscription rebalancing: a
listener that cancels and re-subscribes a read subscription once
re-planning its filter stops including a congested relay. It's correct and
tested — but its own investigation found the actual gap one level deeper:
**congestion is not currently an input to relay selection anywhere in this
codebase, only to sort order.** `rankEndpoints`, `selectByCoverageLocked`,
and `RelaysByTagActivity` all leave congestion out of candidate
*membership* — a congested relay stays eligible, just ranked lower —
and `Subscribe` fans out to every endpoint a plan returns regardless of
rank. So re-planning after a congestion signal typically returns the same
relay set a subscription already has, and ticket 20's redirect correctly
declines to act (per its own "don't tear down if nothing better exists"
rule) — which is safe, but means ticket 11's original starvation (4
subscriptions piled on one 10-second-latency pinned hub while 5 healthy
relays sit idle at 1 subscription each) doesn't actually resolve.

## Decision

A relay the congestion detector has *confirmed* slow (past whatever
debounce/hysteresis window Healer's detection already uses — reuse it, per
ticket 20's own established pattern, don't add a second one) is **excluded**
from candidate selection, not merely down-ranked — a hard rule, mirroring
the existing `IsUserDisabled` exclusion already used elsewhere in relay
selection.

Two design questions this ticket needs to settle before implementation
(not yet decided — this file records the problem and the fix shape, the
exact recovery/un-exclude semantics are the next grilling round's job):

1. **Recovery**: how does a relay get un-excluded once it's no longer
   congested? Does it age out after the same confirmation window that
   excluded it, or does it need a fresh confirmation of health (symmetric
   hysteresis) before re-entering candidate selection? An asymmetric rule
   (quick to exclude, slow to re-admit) avoids flapping but risks
   permanently abandoning a relay that recovers; a symmetric rule risks
   oscillation.
2. **Last-resort override**: if excluding every congested relay from a
   filter's candidate set would leave zero candidates (the congested relay
   is genuinely the only source), does selection fall back to including it
   anyway (congested-but-present beats empty), or does the subscription
   simply go unfulfilled until a healthier source exists? Ticket 20's
   existing "don't tear down if nothing better exists" logic suggests the
   answer is probably the former, but this needs to be explicit at the
   selection layer, not just the redirect layer.

## Scope (once the above is settled)

- `backend/pkg/v3/network/relay.go` (`rankEndpoints`) and wherever
  `selectByCoverageLocked`/`RelaysByTagActivity` build candidate sets:
  apply the confirmed-congestion exclusion at membership time, mirroring
  `IsUserDisabled`'s existing exclusion mechanics exactly.
- Verify against ticket 11's own evidence: a fresh `net.state` snapshot
  reproducing the original scenario (one pinned hub at 10s+ latency,
  congested, carrying 4 subscriptions while 5 healthy relays carry 1 each)
  should show the 4 subscriptions redistributed once this lands, via
  ticket 20's existing redirect mechanism — no changes to ticket 20 itself
  should be needed, since it already does the right thing once selection
  stops including the congested relay.

## Out of scope

- Any change to ticket 20's redirect/rebalancing logic — it's correct,
  it just needs selection to actually produce a different plan to redirect
  toward.
- Publish-side relay selection — Healer's existing outbox/inbox migration
  already excludes via a different path; this ticket is about the read
  subscription planner specifically (`readPlan`/`rankEndpoints`'s shared
  candidate-selection code, used by both, should be checked for whether
  the fix here incidentally also tightens publish-side selection — note
  but don't scope-creep into separately verifying publish behavior here).

## Testing (once implemented)

A relay confirmed congested past the debounce window is absent from a
filter's candidate set, even though it would otherwise rank highest by
raw evidence. It reappears in candidate sets once un-excluded per whatever
recovery rule gets decided. A filter whose only possible source is a
congested relay still gets that relay as a last resort, not zero
candidates — unless the design questions above settle on starving over
which behavior the test actually asserts.

## Resolution (2026-11-07)

The two open policy questions are settled as follows, without introducing a
second timer or a separate admission cache:

- **Recovery is symmetric with the existing congestion state.** Clearing the
  local detector's verdict re-admits the relay on the next plan. Expiry of the
  last trusted peer report does the same. There is no new pause or health
  hysteresis beyond Healer's existing detection cadence.
- **Last-resort delivery wins.** Congested relays are excluded when a usable,
  uncongested candidate exists. If every candidate is congested, the ordinary
  ranked congested candidates remain available. User-disabled relays never
  re-enter through this override.

### Implementation

- `rankEndpoints` partitions resolvable, enabled candidates into ordinary and
  congested-fallback groups. It returns ranked healthy candidates when any
  exist, otherwise ranked fallbacks. Membership is dynamic: no new state has to
  be reconciled separately on restart.
- `RelaysByTagActivity` applies that preference before its per-tag cap, so
  high-activity congested relays cannot consume the entire budget and hide a
  less active healthy relay. `selectByCoverageLocked` similarly uses congested
  coverage only when no healthy coverage candidate exists.
- `RecordCongestion` no longer copies an expiring trusted peer report into the
  persistent local `RelayHealth.Congested` verdict. The two states remain
  separate and are folded by the existing `CongestionPenalty` read. Without
  this small correction, peer-report recovery could never occur.
- `BestAlternative` excludes both locally congested and currently
  peer-reported alternatives. `net.state`'s existing `congested` field still
  reflects either source through the combined read, rather than concealing
  peer reports after separating their storage.
- Ticket 20's subscription-redirect implementation is unchanged. Its tested
  re-plan path now omits the congested relay and installs a fresh subscription
  against the alternative. The shared planner also affects historical,
  publish and mirror plans. The pre-existing trusted-congestion publish test
  was updated for that shared contract; no independent Healer publish
  migration change or broader publish validation was added.

### Verification

- `go test -tags sqlite_fts5 ./pkg/v3/network`: passed.
- `go vet -tags sqlite_fts5 ./pkg/v3/network`: passed.
- Focused `-race` run over the new planner, recovery, coverage and redirect
  tests: passed.
- `go test -tags sqlite_fts5 ./pkg/v3/...`: passed, exit 0.
- The seven new regression tests cover local exclusion and re-admission on
  clearing, tag-budget replacement, congested-only fallback without reviving a
  user-disabled relay, trusted-report expiry, coverage recovery/fallback,
  alternative selection after report expiry, and an actual ticket-20
  subscriber redirect caused solely by a local congestion verdict.
- A fresh fabric/live-wasm `net.state` reproduction was **not** available in
  this offline pass. Ticket 11 remains open for that live redistribution
  check; the deterministic test is not claimed as a substitute for it.

