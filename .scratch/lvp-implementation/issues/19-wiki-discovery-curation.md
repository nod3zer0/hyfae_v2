# 19: Wiki discovery and WoT curation

**What to build:** The v3 `wiki` module (ticket 12) covers writing and reading revisions (`publish`, `get`, `feed`, `fork`, `listRevisions`) and raw merge-request bookkeeping (`proposeMerge`, `listMergeRequests`), but nothing for *finding* or *curating* articles: no trending, no search, no personal save/library, no backlinks between articles, no revision DAG with endorse/debunk counts, and no WoT-weighted "accept this version as current" scoring. The pre-v3 Flutter wiki UI (910-line provider, six controllers) is built entirely around these — none of it can be pointed at the new engine until this lands.

**Blocked by:** 09, 12

**Status:** open

- [ ] Articles can be listed "trending" by some WoT-aware activity signal (ticket 09's trust propagation is the natural input), not just by tag or author.
- [ ] Articles are full-text searchable by title/content.
- [ ] A node can save/unsave an article to a personal library and list its saved + authored articles.
- [ ] Given an article (authorPubkey + dTag), its backlinks (other articles/revisions that reference it) can be listed.
- [ ] Given an article, its full revision DAG (fork lineage) can be retrieved with per-revision endorse/debunk counts, not just a flat `listRevisions`.
- [ ] A node can "accept" a specific revision as their own current view of an article, WoT-weighted (ticket 09) the same way `rating.rate`'s trust integration works for posts — this is a read-side/local computation, not a new mutation on someone else's article.

## Notes for whoever picks this up

Discovered while scoping ticket 17 Phase B (the Flutter cutover): the pre-v3 engine's wiki surface (`articles.trending`, `articles.search`, `wiki.get_dag`, `wiki.get_versions`/`accept_version`, `wiki.save_article`/`unsave_article`/`list_library`, `wiki.get_backlinks`) was never ported — ticket 12's own scope was deliberately the write/read/fork primitive plus non-replaceable-revision storage, not discovery/curation. Given the size, this is likely more than one ticket in practice (e.g. "search + trending" vs. "backlinks + DAG + accept-version" have very different implementations) — split it further once someone starts scoping the actual storage/query work, rather than treating this file as a single unit of work.

`pkg/v3/API.md` must stay accurate via the existing `apidoc` generator as these operations are added — no hand-maintained doc drift.
