# 02: Structural axis in the WoT engine

Status: open
Type: task
Blocked by: 01

## Problem

The one kernel (ADR 0039) has only opinion axes. ADR 0055 §1 adds a
`structure` axis fed from ticket 01's facts — the sybil-cost floor.

## Work

- New axis `structure` in the engine: evidence accrual from structural
  facts only — r-only conversion (positive testimony from presence
  tenure/kind diversity; no `w` from anything, ever). Slow decay:
  year-scale half-life, named constant beside the existing config
  constants (ADR 0039's "constants live in one config place").
- Read-time view: same `GetOpinion` shape; thin = high u (new keys),
  established = high b. Define the thin/established read the carrier
  rule (03) will call — e.g. a `StructuralStanding(pubkey)` helper with
  a named threshold constant.
- No graph input anywhere in the accrual (no follows, no trust-shares).
  This is the axis's integrity property — pin it in a test.

## Acceptance

- A year-old continuous key reads established; a fresh key reads thin
  (high u) regardless of how many follows it bought.
- Opinion writes (flags, ratings, votes) cannot move the axis — test.
- Decay constant named once; reads are lazy like the opinion axes.
