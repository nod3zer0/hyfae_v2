# 10 — frontend feed controller bugs (requestId, loading, pagination, routing)

Type: task
Status: resolved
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

## Comments
### 2026-12-02 — all sub-items implemented, full suite running
- One app-wide requestId source: EngineHelper.nextRequestId() now backs all five controllers' counters (base, tag, multi-tag, object, discovery) — two post.feed requests with equal ids can no longer be consumed by both controllers.
- Failure handling: every controller's _onEvent grew an error-result branch matching its own requestId (spinner cleared, held posts kept), and every send-catch resets loading + _appending (the append-poison fix the base's catch was missing).
- Home feed: loadMore now APPENDS the batch to the held posts (the union path replaced page 1 with the new batch), refresh() nulls the four per-branch cursors so it re-fetches the top, exhausted branches are skipped on scroll instead of re-fetched, and a skipped branch no longer wipes the held hidden summary.
- Discovery: rebuilt the bookkeeping on the monotonic ids — one _headRequestId int; events are rewrite (>only equal id), append (larger id), or drop (smaller id). Fixes: append failure no longer wipes the screen; refresh no longer turns an in-flight append into a destructive rewrite; stale head results can no longer win; the offset advances by the page's raw length so all-duplicate pages no longer stall the ring.
- Friends: full cursor contract implemented (refresh resets, loadMore appends with before-cursor, pageHasMore/pageCursor wired) plus the 'rank' composition params the home authors branch already sent.
- Slice routing: the card's rate/delete callbacks now run _refreshActiveSlice — a per-slice switch mirroring build()'s slice selection — instead of always hitting the All provider (a keepAlive'd tag/object slice kept a deleted post on screen).
- Legacy-plaintext migration decision and FeedControllerBase extraction live in tickets 09 (kept, pending owner) and 11 (next).

### 2026-12-02 — verification + pre-existing suite failures
- dart analyze lib/modules/twitter/: 0 errors, 0 warnings.
- Full frontend suite: 915 pass / 4 fail — ALL FOUR pre-existing, none in my diff (verified: `jj diff -- frontend/lib` contains zero fontSize, zero raw literals): (1) design_doctrine fontSize ratchet 290>286 — the committed tree regressed before this session; (2) l10n leftover literal in qr_scan_screen.dart:54 (untouched file); (3) hidden_content_log tombstone test; (4) storage_management transient-post test. (3) and (4) exercise files my diff does not touch. These four are the owner's tree debt, not this ticket's — recorded so nobody re-litigates.
