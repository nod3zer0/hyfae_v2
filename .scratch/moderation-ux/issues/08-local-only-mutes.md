# 08: Mutes stop publishing (kind:10000)

Type: task

Status: backend done (publication + ingest + version anchor removed, published field dropped, hyfsim mute invariant removed, tests revised); frontend verified: no published reads existed; stale mutes_provider doc comment rewritten local-only

## Owner decision (grilling 2026-11-17, verbatim)

"we should not publish mutes" — while settling that flagger
exclusions are local-only, the owner took the mute precedent local
too. The block-and-report spec's publication rationale ("backup/
portability, published the same way the follow list is") is overruled
by the owner; this file records the reversal.

## Problem

`moderation.mute` mirrors the local mute set into a published
kind:10000 mute-list event and ingests own editions (relay re-seed,
device restore). Publishing reveals the mute set on the wire — the
exact sensitivity the owner rejected for exclusions (ticket 05), and
mutes are at least as sensitive.

## Design

- Local table stays authoritative (already is); the publish step and
  the own-edition ingest subscription go.
- The `published` field in the mute response becomes meaningless —
  remove it (clean cutover: API.md, BACKEND_API.json, frontend
  callers, conformance test) rather than shipping a constant false.
- No migration: unpublished events may exist on relays from this
  node's past; they are simply no longer read or refreshed. No
  deletion ceremony (the owner has not released the app; ticket 03's
  no-migrations note applies).

## Verification

- Mute/unmute produce no outbound kind:10000 (network test asserts no
  publish); mute still gates storage/feeds exactly as before
  (existing mute tests stay green).
- Frontend mute surfaces unchanged in behavior; no code reads the
  dropped field.
