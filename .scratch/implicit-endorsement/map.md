# Map: implicit endorsement + retention + discovery

## Notes

Grilling session (2026-02) over the user's cold-start spec proposal:
reposts without quote and likes as implicit endorsement feeding per-tag
trust, so hyfae can judge non-compass nostr users (mirror bots etc.).
Converged 22 questions; spec at spec.md. Tickets split by dependency:
schema first (01), derivation (02), wire split (03), retention (04),
discovery (05), frontend page size (06), history visibility (07).

## Decisions so far

- [01/02] Implicit support = kind:6 repost + kind:7 "+" or empty;
  opposition = kind:7 "-"; other reaction content ignored (spec Q1).
- [01/02] Derived signals are ratings rows with a source column;
  local-only, never broadcast (Q7, Q8).
- [03] Follow-scoped sub kinds [1,6,7]; global sub drops kind:6; kind:7
  never global (Q10, Q17).
- [04] Count-based retention, defaults 100/friend 200/tag, per-scope
  overrides schema-ready, oldest-first eviction, own+rated+commented
  posts protected, orphan sweep (Q14/Q15/Q18/Q19).
- [05] Bounded discovery ring (~150) in the main notes table flagged, so
  friends'/fof ratings evaluate strangers; dedicated tab + pointer card
  on empty All feed (Q20/Q21/Q22). Done: third pump REQ (global kind:1
  live-tail via discoverySink, shared dedup map keeps module-sub-first
  notes ordinary), SQL-level feed exclusions, per-ingest trim,
  post.discoveryFeed op, Discover rail chip, follow flip promotes
  sampled posts to first-class notes.
- [06] Frontend computes page size from viewport + buffer; backend
  ceiling 100 (Q13).
- [07] Derived rows visible in history with source icons (Q5/Q11b).
- Deferred: emitting kind:7 ourselves, per-person supports-view UI,
  per-scope retention UI, sentiment inference on arbitrary reactions.
- [08, 2026-12-05] Acting on a Discovery post (flag/rate/repost) fails
  "post does not exist": the ring trims ~150 after every ingest and has
  a per-author cap, so the note can vanish between card and action, and
  moderation/rating have no transient-note fallback (only post.get's
  fetchById rescue does). Fix: pin-then-act via fetchById (mechanical),
  promotion of engaged rows out of the trim set (correctness follow-up).
- [08, 2026-12-05, resolved] Fix (a) shipped: ensurePostHeld preflight
  (fetchById) wired into rating.rate, the moderation sheet's post-flag
  submit, and the boost op call. Fix (b) — trim-set promotion of
  engaged rows — remains open follow-up.
