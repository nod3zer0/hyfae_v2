# 10 — frontend feed controller bugs (requestId, loading, pagination, routing)

Type: task
Status: open
Priority: P0
Source: review P0 #6, #11-14, #18, #19

- One app-wide requestId source (EngineHelper's counter) for every `engine.send` — per-controller counters collide on the broadcast stream; deterministic on feed-screen entry.
- Tag/multi-tag/object controllers: reset `loading`/`_appending` in catch/finally (log-only catches at `twitter_tag_feed_provider.dart:156`, multi `:165`, object `:92`; `_appending` leak `twitter_feed_provider.dart:370`).
- Home feed: `loadMore` must merge like siblings (page 1 currently vanishes); `refresh()` must null the four cursors (`twitter_home_feed_provider.dart:126-138,268-271`).
- Discovery: append failure must not wipe the feed; add `_latestRequestId` guard; offset advances by raw fetched count (`twitter_discovery_feed_provider.dart:102-180`).
- Friends tab: implement the cursor contract + `'rank'` composition params (`twitter_friends_feed_provider.dart:289-386`).
- Delete/rate routing: `twitter_post_card.dart:1697-1699` + screen refresh `twitter_feed_screen.dart:990-996` act on All provider only — host-supplied seam.

Acceptance: widget tests per fixed behavior; no cross-controller event consumption with two feeds in flight.

## Comments
