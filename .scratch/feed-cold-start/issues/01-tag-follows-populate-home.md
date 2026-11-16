# 01 — Tag follows populate the home feed

Status: resolved

## Problem (user report, 2026-11-16)

Home and all feed surfaces are empty when the user has no follows. But the user DOES follow tags (the interest picker / tag slices) — and following a tag should mean the feed gets posts from those tags, even from unknown people. Priority ordering: followed people first, then tag-derived content from interested-in tags. Unknown rating is the benefit of the doubt — a stranger's post from a followed tag is not excluded for being unrated.

## Design direction

The followed-tags source already exists (pinned tags / tag slices / interest profile). The feed pipeline (backend post.feed + the multi-tag family on the frontend) currently composes around authors (self + follows). It must additionally include tag-scoped reads: posts carrying the user's followed tags from ANY author, ranked below followed-author posts (follows have priority), with unknown-rating treated as the benefit of the doubt (no rating floor for tag-derived rows — the WoT prior already ranks, never gates, per ui-ux-principles "WoT is signal not gate").

## Acceptance

- A fresh node with zero follows but followed tags shows posts on Home from those tags.
- Followed-author posts outrank tag-derived posts when both exist.
- Tag-derived posts from unrated strangers appear (benefit of the doubt), ranked by the existing trust weighting (not excluded).
- The discovery ring is not the delivery path for these — tag posts are first-class feed rows.

## Open questions (investigate before implementing)

- Which backend read exists for tag-scoped, author-unfiltered posts (post.feed with tags? ListNotesByTag? the thin-tag widening path in post.go)?
- Where does the frontend's interest profile (followed tags) reach the home feed request?
- Does the feed builder's ranking already have a tier where tag-derived rows slot below follows?

## Comments (implemented 2026-11-16 — option B)

The delivery-layer fix: the pump stands a **tags-scoped REQ** (`Kinds: [1], #t: subscribedTags`) beside the posts REQ — strangers' posts carrying a followed tag land in the store as ORDINARY rows (the discovery-sub detection now requires an unconstrained filter, so the ring never sees them). The subscribed set reads fresh at each replan from `retention_active_interests` (exact-tag && subscribed), and the retention module gained `OnInterestsChanged` → `replanNetPump` (the follow-module's contract, applied to the feed's other delivery scope). The tags REQ is watermark'd as its own stream and rides the tags leg of the plan (atlas relays, pins/bootstrap at day zero).

Home's tags read stays local-first; its build-time request widens (the tag slice's own cold-start fallback) and refresh() never widens — the standing tags REQ is the continuous source afterwards. Unknown-rating rows rank via the existing WoT prior (benefit of the doubt — no rating floor on tag-derived rows).

Tests: `pump_tags_test.go` — the tags REQ stands (kinds/tag/no-authors/since) and a stranger's tagged post routes to the ENGINE as ordinary input (never the ring). All green.

Recorded: the discovery ring remains a separate bounded sample (option C deferred — its own decision).