# 03: Measured-usefulness relay ranking and exchange

Status: open
Blocked by: ticket 01 (ranking signals get credible once lists are
published); can start behind a score seam immediately

## Problem

Relay selection today is topology-only: Convergence keeps the greedy
set-cover of follows' known outboxes (`SelectByCoverageOutbox`), pinned
relays win by fiat, and `DefaultPeerScore` returns everyone-equal with
an explicit "smarter logic later" comment (sourceselector.go). "Who
actually serves us" is measured — and then thrown away: the
contribution ledger records attributed serving (requester-side markers)
and our own serving (responder-side), the canary marks lying relays,
SeenOn records provenance. Ranking by those measured signals is the fix
the exchange mechanism needs before the directory can pick good hubs
rather than merely connected ones.

## Design

1. Inputs (all already produced):
   - contribution ledger attribution: which peer/relay actually served
     our fetches (marker attribution, `b.SetServedRecorder`);
   - canary/wiped verdicts (Healer) → hard-negative;
   - 10002 coverage gain (existing) → soft-positive;
   - freshness: newest event per follow seen per relay (derivable from
     note SeenOn + timestamp).
2. Sink points (both explicit seams, no new infrastructure):
   - `Convergence.weight func(pubkey)` — fold follow-level usefulness so
     coverage planning prefers relays that demonstrably deliver;
   - `SourceSelector.Score` — replace DefaultPeerScore's constant with
     ledger-anchored peer score (serves-me > follows > unknown), which
     ticket 04's direct fetcher then ranks by construction.
3. Exchange half: useful-relay knowledge propagates through tickets
   01+02 (published lists + referrals); no separate gossip kind —
   KindRelayCongestion (events.go:33) already exists for the
   negative/overload analogue if needed later.

## Where

- `pkg/v3/network/convergence.go` — weight seam (field exists).
- `pkg/v3/network/sourceselector.go` — Score seam (field exists).
- `pkg/v3/repository` — ledger read path for per-relay serving stats
  (join marker attribution with note SeenOn).

## Acceptance

- A relay that repeatedly serves our wants stays connected over an
  equally-covering idle one when MaxRelays forces the choice.
- A canary-wiped relay is dropped from scoring regardless of coverage.
- A peer with positive ledger entries outranks unknown peers for direct
  asks (Feeds ticket 04).

## Tests

- Unit: score function fixtures (served/wiped/fresh via fake ledger +
  view) assert ordering, including tie-breaks deterministic.
- Wire (doctrine 1/3): scripted fake fabric where relay A serves, B
  never answers; after N sweeps assert Convergence's target set and the
  selector's candidate order; assert no extra subscription churn beyond
  the existing connect-before-disconnect invariant.
- Regression: pinning still beats every score (documented invariant).
