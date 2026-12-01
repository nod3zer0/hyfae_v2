# 11 — frontend: extract FeedControllerBase + port multi-tag onto feedPageCache

Type: task
Status: open
Priority: P2
Source: review P2 #1
Depends on: 10

Seven controllers copy-paste subscription lifecycle, counters, `_latestRequestId` guard, `_pageSize`, parse, append-merge, load-more, refresh with drift (that's where issue-10 bugs live). Extract `FeedControllerBase`; collapse `HomeFeedKey`/`MultiTagFeedKey` duplicates; port multi-tag onto the `feedPageCache` seam it alone skips (`twitter_multi_tag_feed_provider.dart:103-104`).

Acceptance: all feed behaviors from issue 10 still pass; controllers reduced to their distinguishing parameters.

## Comments
