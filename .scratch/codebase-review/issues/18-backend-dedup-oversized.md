# 18 — backend: dedup clusters + split oversized functions

Type: task
Status: open
Priority: P2
Source: review MEDIUM 24-25, P2

- Feed-path before-cursor cut ×3 + page epilogue ×4 in `handleFeed` (`post.go:2716-3116`); `detachOffTopic` vs `detachOffTopicSet` verdict loops (`post.go:3316-3467`); `adjustFlagTrust`/`adjustEditingTrust` same nine-line wot write (`moderation.go:2063-2077` vs `wiki.go:1417-1435` — extract to `wot`); emission gate spelled three ways (`wiki.go:2133-2152`, `moderation.go:2418-2427,2531-2540`); resurrect-guard ×4 (`moderation.go:2442-2481`); delete-walk ×3 with disagreeing edition-edge cleanup (`notes.go:286-292`, `blocked_tags.go:100-152` leaves orphan `post_editions` rows).
- Split oversized functions: `InitEngine` (~590), `Wiki.Validate` (~512), `handleFeed` (~478), `buildFeed` (~425), `startBackfill` (~340), `broadcastTrustShare` (~326), `handleTagNewest` (~316), `OnDiscovery` (~300 — shrinks once fulfiller.go:474-490 dead gate scaffolding is removed), `startEventPump` (~270), `tallyLabelsWith` (~274), `refIDs` (~329), `evaluateEnvironment` (~235).
- Low batch: wiki widen-failures abort local reads (`wiki.go:1064-1071,1195-1204` vs contract `:930-939`; `post.go:3813` vs `:3896-3901`); stale package doc `moderation.go:10-39`; orphaned FeedEffects doc `:2132-2140`; `Provision` reset gaps; per-boot `delete(modules, …)` instead of manifest removal (`engine.go:448-449`); `newStore` pool leak on one ensure error path (`store.go:~104`); misplaced doc comments (`repository.go:897-932`).
- Hot path: `handleCoverage` O(relays²·authors); uncapped per-Have goroutines for profile queries; 100ms reply poller scanning all pending asks; `TickCanary` full-pool copy per relay.

Acceptance: tests green; behavior-preserving moves only (pure extraction), noted per function.

## Comments
