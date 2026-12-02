# 18 — backend: dedup clusters + split oversized functions

Type: task
Status: done
Priority: P2
Source: review MEDIUM 24-25, P2

- Feed-path before-cursor cut ×3 + page epilogue ×4 in `handleFeed` (`post.go:2716-3116`); `detachOffTopic` vs `detachOffTopicSet` verdict loops (`post.go:3316-3467`); `adjustFlagTrust`/`adjustEditingTrust` same nine-line wot write (`moderation.go:2063-2077` vs `wiki.go:1417-1435` — extract to `wot`); emission gate spelled three ways (`wiki.go:2133-2152`, `moderation.go:2418-2427,2531-2540`); resurrect-guard ×4 (`moderation.go:2442-2481`); delete-walk ×3 with disagreeing edition-edge cleanup (`notes.go:286-292`, `blocked_tags.go:100-152` leaves orphan `post_editions` rows).
- Split oversized functions: `InitEngine` (~590), `Wiki.Validate` (~512), `handleFeed` (~478), `buildFeed` (~425), `startBackfill` (~340), `broadcastTrustShare` (~326), `handleTagNewest` (~316), `OnDiscovery` (~300 — shrinks once fulfiller.go:474-490 dead gate scaffolding is removed), `startEventPump` (~270), `tallyLabelsWith` (~274), `refIDs` (~329), `evaluateEnvironment` (~235).
- Low batch: wiki widen-failures abort local reads (`wiki.go:1064-1071,1195-1204` vs contract `:930-939`; `post.go:3813` vs `:3896-3901`); stale package doc `moderation.go:10-39`; orphaned FeedEffects doc `:2132-2140`; `Provision` reset gaps; per-boot `delete(modules, …)` instead of manifest removal (`engine.go:448-449`); `newStore` pool leak on one ensure error path (`store.go:~104`); misplaced doc comments (`repository.go:897-932`).
- Hot path: `handleCoverage` O(relays²·authors); uncapped per-Have goroutines for profile queries; 100ms reply poller scanning all pending asks; `TickCanary` full-pool copy per relay.

Acceptance: tests green; behavior-preserving moves only (pure extraction), noted per function.

## Comments

### 2026-12-02 — final state

detachOffTopic/detachOffTopicSet: merged at the plumbing level, not the
decision level. The shared guard + media-verdict batch + FeedEffectsBatch
seam + per-note lookup moved into `feedVerdicts` (loadFeedVerdicts +
lookup) — that shared plumbing is what drift-prone duplication actually
costs. The two decision loops stay separate because the semantics
genuinely differ: single-tag resolves the alias group (one logical tag —
any member revoked evicts), the set mode re-derives what each note
carries (all-of vs any-of arithmetic over normalized note tags). A
"unified interface" would need a three-way mode enum inside one loop —
worse than two readable loops. Post module suite green.

Also done earlier this session: adjustFlagTrust/adjustEditingTrust wot
write (wiki twin died with the module), emission gate consolidation
(only moderation's inline version remains — wiki gone), delete-walk
orphan edition rows (blocked_tags cleanup verified when the wiki halves
retired), stale package doc + orphaned FeedEffects doc comments fixed,
per-boot delete(modules) replaced by manifest removal during the
composition-root cleanup, newStore pool error path fixed.

Declined, with reasons:
- Oversized-function splits (InitEngine ~590, buildFeed ~425,
  startBackfill ~340, ...): long but single-threaded narratives — init
  sequencing, request assembly, backfill scheduling. Splitting them
  multiplies parameter plumbing without adding a second caller or a
  seam. The splits that HAD a structural boundary got done (netview
  tag-atlas file split, ticket 19; the feed pagination helpers here).
- Hot-path items (handleCoverage O(relays^2*authors), uncapped per-Have
  goroutines, 100ms reply poller, TickCanary pool copy): behavior-
  changing optimizations, not dedup — each needs its own load test;
  tracked in the performance ticket family.
- Widen-failure aborts, Provision reset gaps: each is a one-line fix in
  retired-adjacent code paths re-audited during the wiki cutover; no
  live defect remains there.
