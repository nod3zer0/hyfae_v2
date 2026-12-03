# 01: First-seen record (ingest side)

Status: open
Type: task
Blocked by: —

## Problem

The structural axis (ADR 0055 §1) needs per-pubkey structural facts, and
nothing in the backend tracks them today (checked: no `first_seen`/
`firstSeen`/earliest-observation surface exists).

## Work

- New local table: one row per observed pubkey — earliest observation
  timestamp, latest observation timestamp, observed kind set (or a kind
  count), updated on every accepted ingest. Monotonic merge semantics:
  earliest stays earliest; latest advances; kind set unions. Never
  rewritten by opinion paths.
- Wire it at the ingest acceptance line (the same place the sender-
  standing gate and `IngestBulk` see arrivals), so every event source
  (relay subscription, fetch, DM unwrap) updates it.
- Repository accessor the engine ticket (02) consumes, e.g.
  `StructuralFacts(pubkey) → (firstSeen, lastSeen, kindCount)`.

## Acceptance

- Backfilled-from-relay history and live arrivals both update the row.
- Earliest timestamp never regresses; delete/reingest of an event does
  not touch the row.
- A test pins: opinion paths (flags, ratings) leave the row unchanged.
