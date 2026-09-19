# 19: Wiki discovery and WoT curation

**What to build:** The v3 `wiki` module (ticket 12) covers writing and reading revisions (`publish`, `get`, `feed`, `fork`, `listRevisions`) and raw merge-request bookkeeping (`proposeMerge`, `listMergeRequests`), but nothing for *finding* or *curating* articles: no trending, no search, no personal save/library, no backlinks between articles, no revision DAG with endorse/debunk counts, and no WoT-weighted "accept this version as current" scoring. The pre-v3 Flutter wiki UI (910-line provider, six controllers) is built entirely around these — none of it can be pointed at the new engine until this lands.

**Blocked by:** 09, 12

**Status:** partial (Group A landed; Group B — backlinks, revision DAG, accept-version — still open)

- [x] Articles can be listed "trending" by some WoT-aware activity signal (ticket 09's trust propagation is the natural input), not just by tag or author. — Group A: `wiki.trending` ranks articles by the sum of raw `ratings.quality` received by each article's author (same trust-agnostic aggregate ticket 18's compass uses; ticket 09's propagation question still applies, see ticket 18).
- [x] Articles are full-text searchable by title/content. — Group A: `wiki.search` is a case-sensitive `LIKE %query%` over title/content (deliberately not FTS5 — see Group A notes below), so "full-text" here means substring match, not ranked/stemmed full-text. Revisit if the corpus grows.
- [x] A node can save/unsave an article to a personal library and list its saved + authored articles. — Group A: `wiki.save` / `wiki.unsave` / `wiki.library`.
- [ ] Given an article (authorPubkey + dTag), its backlinks (other articles/revisions that reference it) can be listed.
- [ ] Given an article, its full revision DAG (fork lineage) can be retrieved with per-revision endorse/debunk counts, not just a flat `listRevisions`.
- [ ] A node can "accept" a specific revision as their own current view of an article, WoT-weighted (ticket 09) the same way `rating.rate`'s trust integration works for posts — this is a read-side/local computation, not a new mutation on someone else's article.

## Notes for whoever picks this up

Discovered while scoping ticket 17 Phase B (the Flutter cutover): the pre-v3 engine's wiki surface (`articles.trending`, `articles.search`, `wiki.get_dag`, `wiki.get_versions`/`accept_version`, `wiki.save_article`/`unsave_article`/`list_library`, `wiki.get_backlinks`) was never ported — ticket 12's own scope was deliberately the write/read/fork primitive plus non-replaceable-revision storage, not discovery/curation. Given the size, this is likely more than one ticket in practice (e.g. "search + trending" vs. "backlinks + DAG + accept-version" have very different implementations) — split it further once someone starts scoping the actual storage/query work, rather than treating this file as a single unit of work.

`pkg/v3/API.md` must stay accurate via the existing `apidoc` generator as these operations are added — no hand-maintained doc drift.

**Code review (inline, 2026-09-19):** the two spawned review subagents again terminated without delivering anything, so the review ran inline over all 12 changed files. Four findings survived verification; two were comment-drift (search doc claimed a 'best match' where the query returns the latest revision; `WikiRepository.Search` doc claimed 'full-text' where it is substring LIKE) and were fixed in this change; two were micro-duplication (`limit <= 0 → 40` default, save/unsave key-validation string) and were deliberately left as-is, matching the house rule that two-site duplication of a tiny rule is fine (see `normalizeSlug`/`normalizeTags` in `modules/wiki/wiki.go:714`). No test or behavioural changes resulted from the review.

## Group A (done): search + trending + library

Implementation decisions worth keeping:

- **Op names** (registered on the v3 `wiki` module): `search` `{query, limit?} -> {revisions}`, `trending` `{limit?} -> {articles}` (articles carry latest revision + `wotScore`), `save`/`unsave` `{authorPubkey, dTag} -> {saved}`, `library` `{} -> {saved[], authored[]}`. The chunked outcaps (if any) follow the house single-op `limit` default of 40.
- **Search is LIKE, not FTS5.** FTS5 in mattn/go-sqlite3 requires the opt-in `sqlite_fts5` build tag on every build (backend, FFI c-shared, tests) — one forgotten tag makes `CREATE VIRTUAL TABLE ... USING fts5` fail at runtime, plus sqlc's sqlite parser can't parse FTS queries (`MATCH`, `bm25()`, `rank`) anyway. A node-local corpus doesn't earn that cost; the `Search` doc comment in `repository/sql/wiki.go` records the rationale if someone wants to revisit.
- **Trending scores authors, not articles**, from the raw `ratings` table aggregated once per author in a subquery before joining (a direct join multiplies each rating by the author's revision count). Unrated authors score 0, not dropped. Deliberately does NOT use ticket 09's propagated trust vector — the "which aggregate do we trust" question is ticket 18's open item; group A mirrors ticket 18's compass choice.
- **Library table** `wiki_library (author_pubkey, d_tag, saved_at)` has no REFERENCES to wiki_revisions (backfill can arrive before/without the article; same reasoning as ticket 18's `post_reposts`). Left-join in `ListLibrarySaved` tolerates saved-but-unfetched articles (revision fields nullable → `revision` omitted).
- **Article identity is `(authorPubkey, dTag)`**; each article's "current" revision for trending/library is the latest by `created_at`. `nostr.Now()` truncates to seconds, so same-second publishes tie — tests tolerate either.
- FFI roundtrip test `frontend/test/ffi_roundtrip_test.dart` covers publish → search → trending → save → library → unsave against the real engine.

## Group B (open): backlinks, revision DAG, WoT accept-version

Remaining criteria 4–6 above. None of the Group A work pre-decides these; likely needs new event kinds or tag conventions (backlinks need somewhere to live) plus ticket 09's trust propagation for accept-version weighting.
