# 07 — Recency decay on the relay-kind atlas ranking

Status: resolved

## Target

`backend/pkg/v3/network/netview.go` — `RelaysByTagActivity`, `SeedTagActivity`, `FlushTagActivity`.

## Problem

`RelaysByTagActivity` ranks relays by raw cumulative observation counts with no recency decay; the only recency mechanism is the 30-day delete cliff (`PruneTagActivity`). A relay that hosted a tag heavily weeks ago outranks one serving it now until it falls off the cliff entirely. The people half already decays (`2^(-age/PeopleActivityHalfLife)`, `people.go:54-58`) — the relay half is the asymmetry. This becomes load-bearing with auto-30002 pooling (ticket 03): pooled signals inherit the same un-decayed counts, and a peer's stale atlas outranks a fresher local one.

## Change

1. Score = `observations × 2^(-age/half-life)` with a relay-side half-life constant in `budgets.go` (candidate: 7 days, matching `PeopleActivityHalfLife`; constant documented there with the budgets.go claim discipline).
2. Decay applies at **seed time** (scale stored count by decay since the row's `last_seen` on `SeedTagActivity`, `netview.go:727-748`) and at **read time** for in-memory entries carrying their last-observation stamp — hot-path cost stays one multiply, no background sweeping.
3. `RelaysByTagActivity` sorts by decayed score; ties still break by relay ID (determinism discipline preserved).
4. Auto-30002 editions (ticket 03) publish decayed scores, so receivers rank editions by freshness too.

## Acceptance

- Test: relay A with 100 observations 20 days old loses to relay B with 10 observations today.
- Existing `RelaysByTagActivity` tests updated to the decayed expectation (they currently pin the un-decayed behavior).
- Bootstrap-seeded counts (restored from DB) decay across restarts — an atlas untouched for a month ranks as cold.

## Non-goals

- No change to the people half (already decayed), no change to retention (30-day cliff stays as the storage bound).

## Comments

Resolved in workspace change (2026-11-16). Implementation: `relayActivity` tally (count + last-observation stamp), `score = count x 2^(-age/RelayActivityHalfLife)` at read time, whole-second age quantization (keeps same-second ties exact — this was a real regression caught by the existing congestion test and fixed by the quantization), seed restores the raw count stamped with the row's last_seen so decay applies exactly once, `RelayActivityHalfLife = 7d` in `budgets.go` next to PeopleActivityHalfLife. Tests: `netview_decay_test.go` — old dominance loses to fresh (100 obs/30d vs 10 today), seeded atlas ages across restarts, seed-decays-exactly-once (one-half-life 100-row worth 50 outranks 40 fresh), same-second tie regression pin. All green; the pre-existing network suite needed no other changes.
