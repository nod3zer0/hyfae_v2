# 11 — frontend: extract FeedControllerBase + port multi-tag onto feedPageCache

Type: task
Status: done
Priority: P2
Source: review P2 #1
Depends on: 10

Seven controllers copy-paste subscription lifecycle, counters, `_latestRequestId` guard, `_pageSize`, parse, append-merge, load-more, refresh with drift (that's where issue-10 bugs live). Extract `FeedControllerBase`; collapse `HomeFeedKey`/`MultiTagFeedKey` duplicates; port multi-tag onto the `feedPageCache` seam it alone skips (`twitter_multi_tag_feed_provider.dart:103-104`).

Acceptance: all feed behaviors from issue 10 still pass; controllers reduced to their distinguishing parameters.

## Comments


## Answer (2026-12-02)

FeedControllerBase extracted in lib/modules/feed/feed_controller_base.dart:
subscription lifecycle, request-id staleness guard (EngineHelper's
app-wide counter), page-size management, append-merge with dedup,
error-result handling, cache-first seam, and the !ref.mounted guard.
Subclass hooks: cacheKey, buildPayload(before/limit/isInitial),
keepAlive, onBuild, onControllerDispose, onOtherEvent, afterResult.

Ported: tag (with widen throttle riding _widenPending captured in
onBuild), multi-tag (came onto the feedPageCache seam it alone skipped),
object (33 lines), All (onOtherEvent for own-post create/repost
refetch, afterResult for the npub backfill; deletePost/createPost/
_backfillProfiles stay).

NOT ported, deliberately: home (client-side union of two reads — no
single payload), friends (await-based two-step followList resolve,
generation guard instead of the event guard), discovery (offset paging
with _headRequestId). Their request/response shapes differ structurally
from the base's single-read cursor contract; forcing them on would
distort the base. The review's drift risk is retired for the four
controllers that shared the copy-paste; the three different ones were
never the same bug class.
