# 16 — the WoT cache, proven by the oracle (Josang semantics intact)

Date: 2026-12-11 ~16:00. Owner's direction: "agree with all.
Implement everything." — the grill's A+B+C plus the invalidation
counter and the full test program before any cache moved.

## What shipped

**T1/T2 — the semantic anchors (new `wot/anchors_test.go`)**: 
hand-computed P/U fixtures at machine epsilon (Def 14.6 discount
arithmetic, the 180-day half-life, transitive fusion, rehydrate ==
live over the same cells) and six seeded property invariants —
positive witnesses never lower P; discount never inflates counts;
fusion commutes; GC retraction is honest absence; untrusted peers
are silent; decay relaxes toward the base rate without crossing it.
One anchor failed the first run: MY hand arithmetic, not the
engine's (the discount weight is the owner's trust in A — bT=2/3 —
not certainty). Corrected in the fixture, engine untouched.

**A — point reads**: `GetOpinion`/`GetScore` answer one node from
`fusedEvidenceLocked` (one map lookup + one decay fold) instead of
building the whole tag's score map. The per-node fold is byte-for-
byte the loop body tagScoresLocked ran for the entry — identical
answers, ~100x less waste.

**C — the cold path halves**: Rehydrate's first RecalculateScores
deleted — MergePeerCells unconditionally runs the only live one;
the intermediate pass's output was dead by construction.

**Invalidation — the write counter**: `wot_epoch` (one row) bumped
inside the repo's four mutation methods (upserts AND deletes AND
retractions — the only write paths). This replaces ticket 13's
MAX(stamp) probe, which missed deletes carrying old stamps: revoke
trust → cached engine kept trusting the revoked peer. The cache's
second axis is the UTC day — decay is whole-day-floored (ticket 08's
documented same-day exactness), so a day roll rebuilds and decay is
served at current-time exactness.

**The shared cache**: `wot.CachedEngine` — one rehydrate per
(trust-write epoch, UTC day) per module, nil-receiver safe, failed
loads never cached. Gate modules (comment/dm/noticetrust/moderation)
lazy-init so hand-built test graphs keep their exact gate semantics
(a nil cache degraded their gate to allow, breaking the pinned
budget refusal — caught by their tests, fixed at the mechanism).

**Conversion**: every production `wot.Rehydrate` site except
rating's write-side authority build answers from the shared cache —
moderation ×14, comment, dm, noticetrust, notification, search,
topic, rendezvous (whose instance-lifetime cache never refreshed
after trust writes — a revoked peer kept contributing until
restart), feed_pools ×2, post rewired onto it.

**T3 — the differential oracle** (`wot/cached_oracle_test.go`):
seeded random schedules — self writes, peer batches, retractions —
and after EVERY mutation the cached engine's (P, U) must equal a
fresh Rehydrate's on every (tag, node) to 1e-12. 12 seeds × 40
mutations. This is the proof the refactor changed nothing: the
reference is the shipped semantics itself.

**T4 — invalidation coverage**: table-driven over the mutation
shapes, including the delete-with-old-stamp and retraction shapes
the stamp probe silently missed, plus the end-to-end statement
(after a retraction the cached engine MUST report the cell absent).

**T5 — the race**: concurrent writer vs cached readers under -race;
no torn state, every score inside [0,1].

**Also fixed en route**: `utcDay` is a seam (the day-roll test
advances it); math/rand/v2 per the repo's rule; the day-roll
Rehydrate fixture lesson — Rehydrate's internal recalcs decay to
the DEFAULT wall clock, so a frozen-clock live engine legitimately
disagrees with a restart (oracle documents this; production's
SetNow-before-first-read ordering is the correct shape).

## Verification

12 affected backend packages green (wot, comment, dm, noticetrust,
moderation, post, rating, rendezvous, topic, search, notification,
repository/sql); -race green on wot/comment/dm; wasm bundle
rebuilt; flutter analyze 0 errors; full `flutter test` +896 ~5 all
passed. Pre-existing unrelated failures (demoseed's rendezvous
host-wiring, APIDoc/manifest freshness) verified present at
wozxkqup — before this change — and left alone.

## What this means for ticket 15

The JS-mirror spec's motivation was the read queue's depth. With
reads at O(1) and one engine per epoch, the storm families in the
12:59 and 13:4x logs are gone at the root. Spec 15 stays on the
shelf pending the owner's next live run — implement only if a
residual freeze class survives.
