
### 2026-12-02 — partial: the feed-path pagination dedup is done
- cutBeforeCursor: the (timestamp, event-ID) before-cursor filter, extracted from 3 identical copies in handleFeed (author, tag, and the multi-tag/object paths). The drift between copies would have meant one slice skips or duplicates rows another doesn't.
- capAndCursor: the hasMore check + page cap + next-page cursor derivation, extracted from 5 identical epilogue sequences across the non-composed paths.
- The wiki.go trust-write twin is already resolved (the wiki module is deleted).
- Remaining: the detachOffTopic/detachOffTopicSet merge (needs a unified interface for single-tag-with-aliases vs multi-tag-with-matchAll), the oversized function splits (InitEngine ~590, buildFeed ~425, startBackfill ~340), and the remaining duplication clusters. These are behavior-preserving extractions that benefit from careful, incremental work — each is a potential regression point in code that currently passes its full test suite.
