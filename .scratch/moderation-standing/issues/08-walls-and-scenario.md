# 08: Walls — purity pins and the guided-ring scenario

Status: open
Type: task
Blocked by: 02, 03, 04, 05, 07

## Problem

ADR 0055 §4's two walls are behavioral, so they must be pinned by tests,
not comments — and the guided-bot-ring scenario
(`.scratch/network-resilience/issues/04-guided-bot-ring-containment.md`)
should show the structural floor's effect on the timeline of influence.

## Work

Pins (each a failing-if-violated test):
- Wall 1: `feed_builder.go` scoring reads no structural axis and no
  role policy — a feed for a viewer with extreme role settings and a
  target with maximum structural standing is byte-identical to one
  without (isolate ordering inputs; ADR 0033's distinct-feeds pin is
  the precedent for feed-level equality tests).
- Wall 2: an applied person flag writes no opinion axis (person paths
  never touch overall/per-tag axes) — extension of the ticket 02 pin to
  the moderation write side.
- Roles absent from the 8803 vector (from ticket 05) and from serving
  decisions (`TrustGated` unreadable through the role store).

hyfsim: extend the network-resilience adversarial suite's scenario 4
(trust-acquired ring) with the structural axis live — the ring's
influence-accrual timeline (time-to-carrier, time-to-tally-apply)
before/after the floor; the declared-ground-truth metric panel
unchanged.

## Acceptance

- All pins green in the normal suite.
- Scenario 4 report shows the ring's influence curve slowed by
  structure without any newcomer's feed presence reduced (entry stays
  free).
