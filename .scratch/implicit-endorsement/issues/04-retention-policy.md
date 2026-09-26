# 04 - Retention policy (RetroShare-style cache budgets)

Status: resolved

Blocked by: 01

## Problem

Spec Q14/Q15/Q18/Q19: cache growth is unbounded. Count-based budgets per
scope (friend / subscribed tag), global defaults with schema-ready
per-scope overrides, oldest-first eviction, hard protections, and an
orphan sweep.

## Work

Backend:
- Settings keys: `retention.defaults` (JSON {per_friend, per_tag}; defaults
  100 / 200) and `retention.overrides` (JSON map "friend:<pubkey>" |
  "tag:<tag>" -> count) via SettingsRepository. ASCII-only comments in
  sqlc queries.
- New module ops `retention.get` / `retention.set` (defaults readable and
  settable; set accepts an optional scope for a single override write -
  schema-ready per Q19, no UI yet). Register in apidocgen surface and
  regenerate docs.
- Eviction run: for each followed author, keep newest N (override or
  default) of their kind:1 notes; for each subscribed tag, keep newest N
  of that tag's posts. Oldest first (Q18). Protections (Q15): never own
  posts; never posts with any rating row (compass or derived) by anyone?
  - settle from spec: posts you rated or commented on persist. Others'
  ratings do NOT protect a post (spec: "compases/comments/posts from
  others may be removed"). Sweep orphans after eviction: delete others'
  comments, others' compass ratings, and derived rows whose target post
  no longer exists.
- Timing: opportunistic - at startup after the pump settles, and on scope
  changes (follow add/remove, tag subscribe/unsubscribe).
- Discovery-flagged notes (ticket 05) are exempt from these budgets (the
  discovery ring has its own trim).

Frontend:
- Storage settings section: two numeric fields (posts per friend, posts
  per subscribed tag), cached-posts count readout, wired to retention.get/
  set. Where exactly this section lives: settle from code (relay list
  screen is the existing settings-ish surface).

## Acceptance

- Test: over-budget author with protected posts - oldest unprotected
  evicted, protected survive, orphans swept, budget met.
- Test: rating a post then evicting keeps the rated post.
- frontend `flutter test` green.

## Post-review notes (code-review pass, 2026-09-26)

- Follow/Friend naming: the wire keys (perFriend, "friend:<pub>") are
  spec-locked (Q19 names them literally) and stay; Go names, comments,
  and UI copy now use follow language per CONTEXT.md's glossary.
- Q15 comment leg: others' comments are evictable and count toward
  the author's per-follow budget (posts + comments budgeted together
  — a separate comment budget would leave comment growth unbounded).
