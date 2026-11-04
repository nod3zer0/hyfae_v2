# 22: a confirmed-congested relay is excluded from selection, not just down-ranked

Type: task
Status: open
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
including, in which case this inverts; the decision made above governs
which behavior the test actually asserts.
