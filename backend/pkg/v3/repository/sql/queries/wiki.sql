-- name: SaveWikiRevision :exec
INSERT INTO wiki_revisions (id, d_tag, title, content, author_pubkey, created_at, fork_of, raw_event)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO NOTHING;

-- name: GetWikiRevision :one
SELECT id, d_tag, title, content, author_pubkey, created_at, fork_of, raw_event
FROM wiki_revisions WHERE id = ?;

-- name: ListWikiRevisionsByArticle :many
SELECT id, d_tag, title, content, author_pubkey, created_at, fork_of, raw_event
FROM wiki_revisions WHERE author_pubkey = ? AND d_tag = ?
ORDER BY created_at ASC;

-- One row per article published under this d-tag, any author - the
-- wikilink resolution read. A wikilink names only the target's d-tag
-- (no author), so the reader needs every locally-held article under
-- the tag to pick from. Newest revision per article, newest article
-- first - the same dedup rule SearchWikiRevisions uses, without its
-- LIKE over title/content: a link slug ("mycology-101") almost never
-- appears verbatim in the target's title or body, so the text search
-- cannot answer a link tap.
-- The newest-revision pick is BY CONSTRUCTION, not SQLite's bare-column
-- MAX() quirk: the correlated subquery names the winning row's id
-- outright, so the row's other columns can never come from an
-- arbitrary member of the group (the old GROUP BY form was correct on
-- SQLite only through its documented min/max special case, and would
-- hard-error on any engine that enforces full GROUP BY). A created_at
-- tie (two revisions in the same second) breaks on id DESC - one
-- deterministic row per article, which the old form only achieved by
-- accident of the quirk.
-- name: ListWikiRevisionsByDTag :many
SELECT r.id, r.d_tag, r.title, r.content, r.author_pubkey, r.created_at, r.fork_of, r.raw_event
FROM wiki_revisions r
WHERE r.d_tag = ?
  AND r.id = (
      SELECT r2.id FROM wiki_revisions r2
      WHERE r2.author_pubkey = r.author_pubkey AND r2.d_tag = r.d_tag
      ORDER BY r2.created_at DESC, r2.id DESC
      LIMIT 1
  )
ORDER BY r.created_at DESC;

-- name: ListWikiRevisionsByTag :many
SELECT r.id, r.d_tag, r.title, r.content, r.author_pubkey, r.created_at, r.fork_of, r.raw_event
FROM wiki_revisions r
JOIN wiki_revision_tags t ON t.revision_id = r.id
WHERE t.tag = ?
ORDER BY r.created_at DESC;

-- name: AddWikiRevisionTag :exec
INSERT INTO wiki_revision_tags (revision_id, tag) VALUES (?, ?)
ON CONFLICT(revision_id, tag) DO NOTHING;

-- name: DeleteWikiRevisionTags :exec
DELETE FROM wiki_revision_tags WHERE revision_id = ?;

-- name: ListTagsForWikiRevision :many
SELECT tag FROM wiki_revision_tags WHERE revision_id = ? ORDER BY tag ASC;

-- name: SaveWikiMergeRequest :exec
INSERT INTO wiki_merge_requests (id, target_author_pubkey, target_d_tag, base_revision_id, proposed_revision_id, message, proposer_pubkey, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO NOTHING;

-- name: ListWikiMergeRequestsByTarget :many
SELECT id, target_author_pubkey, target_d_tag, base_revision_id, proposed_revision_id, message, proposer_pubkey, created_at
FROM wiki_merge_requests WHERE target_author_pubkey = ? AND target_d_tag = ?
ORDER BY created_at DESC;

-- Keyword search over revision titles and bodies (ticket 19 group A). One
-- bound LIKE pattern, case-insensitive on SQLite's default collation;
-- the caller wraps the bare term in %-wildcards before passing it, so the
-- parameter is never interpolated into the statement. Dedupes to one row
-- per article - the newest revision matching, newest-first across
-- articles, the same 'latest revision is the one to render' rule trending
-- and the library use.
-- name: SearchWikiRevisions :many
-- The newest-revision pick is BY CONSTRUCTION (the ListByDTag rule
-- this query's own sibling documents at length), not the GROUP BY +
-- bare-columns shape: on a created_at tie (two revisions of one
-- article inside one second) the served row was whichever SQLite
-- encountered first, not a chosen one, and any engine enforcing full
-- GROUP BY would hard-error. The correlated subquery names the
-- winning row's id outright; a tie breaks on id DESC - one
-- deterministic row per article.
SELECT r.id, r.d_tag, r.title, r.content, r.author_pubkey, r.created_at, r.fork_of, r.raw_event
FROM wiki_revisions r
WHERE (r.title LIKE ? OR r.content LIKE ?)
  AND r.id = (
      SELECT r2.id FROM wiki_revisions r2
      WHERE r2.author_pubkey = r.author_pubkey AND r2.d_tag = r.d_tag
      ORDER BY r2.created_at DESC, r2.id DESC
      LIMIT 1
  )
ORDER BY r.created_at DESC
LIMIT ?;

-- Trending: one row per article ever revised locally, carrying the summed
-- quality every rating this node has seen on any note by that article's
-- author (ticket 19 group A: a WoT-aware activity signal, not just tag or
-- author; read-side raw ratings, never trust-propagated - the same
-- raw-table rule ticket 18's compass feed applies). Author ratings are
-- aggregated once per author in the subquery BEFORE the join (one row per
-- author), so a many-revision / many-rating author doesn't multiply rows
-- across the join and re-sum the same rating once per revision. An
-- article nobody has rated scores 0 (COALESCE) rather than dropping out,
-- so a quiet network still lists its articles, ordered most-recent
-- revision first within tied scores.
-- name: ListWikiArticleTrending :many
SELECT w.author_pubkey, w.d_tag,
       MAX(w.created_at) AS latest_at,
       COALESCE(a.q, 0) AS wot_score
FROM wiki_revisions w
LEFT JOIN (SELECT author_pubkey, SUM(quality) AS q FROM ratings GROUP BY author_pubkey) a
       ON a.author_pubkey = w.author_pubkey
GROUP BY w.author_pubkey, w.d_tag
ORDER BY wot_score DESC, latest_at DESC
LIMIT ?;

-- name: SaveWikiLibraryEntry :exec
INSERT INTO wiki_library (author_pubkey, d_tag, saved_at) VALUES (?, ?, ?)
ON CONFLICT(author_pubkey, d_tag) DO NOTHING;

-- name: DeleteWikiLibraryEntry :exec
DELETE FROM wiki_library WHERE author_pubkey = ? AND d_tag = ?;

-- Each saved article, carrying the revision to render (latest by
-- created_at - the caller-facing rule ticket 12's ListRevisions doc
-- leaves open, resolved here to a concrete most-recent for the library
-- row. A saved article this node has no revision for yet still appears,
-- with zero revision fields the caller treats as 'unknown locally'; a
-- LEFT JOIN keeps the row present rather than dropping it.
-- name: ListWikiLibrarySaved :many
SELECT l.author_pubkey, l.d_tag, l.saved_at,
       r.id, r.title, r.content, r.created_at, r.fork_of, r.raw_event
FROM wiki_library l
LEFT JOIN wiki_revisions r ON r.id = (
    SELECT id FROM wiki_revisions w
    WHERE w.author_pubkey = l.author_pubkey AND w.d_tag = l.d_tag
    ORDER BY w.created_at DESC
    LIMIT 1
)
ORDER BY l.saved_at DESC;

-- name: GetWikiLatestRevisionForArticle :one
SELECT id, d_tag, title, content, author_pubkey, created_at, fork_of, raw_event
FROM wiki_revisions WHERE author_pubkey = ? AND d_tag = ?
ORDER BY created_at DESC
LIMIT 1;

-- Articles the local user authored (at least one revision under their
-- pubkey) - the 'authored' half of the library, grouped to one row per
-- article. The revision rendered for each is resolved by the caller with
-- GetWikiLatestRevisionForArticle (no IN-list / no sqlc.slice: house
-- idiom of looping per article, documented in ListWikiLibrarySaved).
-- name: ListWikiArticlesAuthored :many
SELECT author_pubkey, d_tag,
       MAX(created_at) AS latest_at
FROM wiki_revisions
WHERE author_pubkey = ?
GROUP BY author_pubkey, d_tag
ORDER BY latest_at DESC;

-- name: UpsertWikiEndorsement :exec
INSERT INTO wiki_endorsements (revision_id, labeler_pubkey, verdict, reason, created_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(revision_id, labeler_pubkey) DO UPDATE SET
    verdict = excluded.verdict,
    reason = excluded.reason,
    created_at = excluded.created_at
WHERE excluded.created_at > wiki_endorsements.created_at;

-- Current endorsement verdicts for every revision of one article -
-- resolveCurrent's read (ADR 0034): the resolver needs WHO endorsed,
-- not just how many, to weigh each labeler in the viewer's trust
-- graph. UpsertWikiEndorsement's guard keeps the table at one current
-- verdict per (revision, labeler), so no latest-per-labeler reduction
-- is needed here.
-- name: ListWikiEndorsementsByArticle :many
SELECT e.revision_id, e.labeler_pubkey, e.verdict, e.reason, e.created_at
FROM wiki_endorsements e
JOIN wiki_revisions r ON r.id = e.revision_id
WHERE r.author_pubkey = ? AND r.d_tag = ?
ORDER BY e.created_at ASC;

-- name: CountWikiEndorsements :one
-- Per-revision counts, one query per revision: the house no-IN-list idiom
-- (see CountForPosts in queries/notes.sql). A DAG page is bounded, so
-- per-id calls are fine and the query stays a plain bound-parameter one.
SELECT
    COALESCE(SUM(CASE WHEN verdict = 'endorse' THEN 1 ELSE 0 END), 0) AS endorse_count,
    COALESCE(SUM(CASE WHEN verdict = 'debunk' THEN 1 ELSE 0 END), 0) AS debunk_count
FROM wiki_endorsements
WHERE revision_id = ?;

-- One viewer's current resolution of one article (ADR 0034). The
-- upsert only fires when the honored revision CHANGES (and the event
-- is newer), so a stale replay of the current or an older resolution
-- is a no-op - the publish-on-change rule lives in the write path.
-- name: UpsertWikiResolution :exec
INSERT INTO wiki_resolutions (resolver_pubkey, author_pubkey, d_tag, revision_id, resolved_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(resolver_pubkey, author_pubkey, d_tag) DO UPDATE SET
    revision_id = excluded.revision_id,
    resolved_at = excluded.resolved_at
WHERE excluded.revision_id != wiki_resolutions.revision_id
  AND excluded.resolved_at > wiki_resolutions.resolved_at;

-- name: GetWikiResolution :one
SELECT revision_id, resolved_at FROM wiki_resolutions
WHERE resolver_pubkey = ? AND author_pubkey = ? AND d_tag = ?;

-- name: ListWikiResolutionsByArticle :many
SELECT resolver_pubkey, revision_id, resolved_at FROM wiki_resolutions
WHERE author_pubkey = ? AND d_tag = ?
ORDER BY resolved_at DESC;

-- The viewer's last read of an article (ADR 0034, the post_reads
-- precedent). Latest wins unconditionally: re-reading is what clears
-- the changed-since-last-read badge, so there is nothing to guard.
-- name: UpsertWikiRead :exec
INSERT INTO wiki_reads (viewer_pubkey, author_pubkey, d_tag, revision_id, read_at)
VALUES (?, ?, ?, ?, ?)
ON CONFLICT(viewer_pubkey, author_pubkey, d_tag) DO UPDATE SET
    revision_id = excluded.revision_id,
    read_at = excluded.read_at;

-- name: GetWikiRead :one
SELECT revision_id, read_at FROM wiki_reads
WHERE viewer_pubkey = ? AND author_pubkey = ? AND d_tag = ?;

-- Does the local user (selfPubkey) hold a stake in the article
-- (authorPubkey, dTag)? ADR 0034's wiki.revised trigger: saved it
-- (wiki_library), is its author or proposed a merge into it
-- (wiki_merge_requests), commented on any of its revisions (a kind
-- 1111 note rooted at one), or attached it to a post
-- (post_wiki_context). Endorsement is deliberately NOT a stake - an
-- upvote is not a subscription. One query, no per-role loops.
-- name: HasWikiArticleStake :one
SELECT (
    EXISTS(SELECT 1 FROM wiki_library WHERE wiki_library.author_pubkey = ?2 AND wiki_library.d_tag = ?3)
    OR EXISTS(SELECT 1 FROM wiki_revisions
              WHERE wiki_revisions.author_pubkey = ?1 AND wiki_revisions.author_pubkey = ?2
                AND wiki_revisions.d_tag = ?3)
    OR EXISTS(SELECT 1 FROM wiki_merge_requests
              WHERE wiki_merge_requests.proposer_pubkey = ?1
                AND wiki_merge_requests.target_author_pubkey = ?2
                AND wiki_merge_requests.target_d_tag = ?3)
    OR EXISTS(SELECT 1 FROM post_wiki_context
              WHERE post_wiki_context.attacher_pubkey = ?1
                AND post_wiki_context.author_pubkey = ?2
                AND post_wiki_context.d_tag = ?3)
    OR EXISTS(SELECT 1 FROM notes n
              JOIN wiki_revisions r ON r.id = n.root_id
              WHERE n.author_pubkey = ?1 AND n.kind = 1111
                AND r.author_pubkey = ?2 AND r.d_tag = ?3)
) AS has_stake;

-- Per-article mute, two independent switches (ADR 0034). Latest
-- write wins unconditionally: a preference toggle has no ordering
-- semantics worth guarding, and the row IS the current preference.
-- name: UpsertWikiMute :exec
INSERT INTO wiki_mutes (author_pubkey, d_tag, mute_revisions, hide_attachments)
VALUES (?, ?, ?, ?)
ON CONFLICT(author_pubkey, d_tag) DO UPDATE SET
    mute_revisions = excluded.mute_revisions,
    hide_attachments = excluded.hide_attachments;

-- name: DeleteWikiMute :exec
DELETE FROM wiki_mutes WHERE author_pubkey = ? AND d_tag = ?;

-- name: GetWikiMute :one
SELECT mute_revisions, hide_attachments FROM wiki_mutes
WHERE author_pubkey = ? AND d_tag = ?;

-- name: ListWikiMutes :many
SELECT author_pubkey, d_tag, mute_revisions, hide_attachments FROM wiki_mutes
ORDER BY d_tag ASC, author_pubkey ASC;

-- The hide-attachments half of the mute, as a coordinate list: the
-- post module's getContext loads these into a set and drops the
-- matching teasers before any ordering or trust work runs. Only the
-- hidden rows - the notification half is checked per-article by
-- GetWikiMute, so this list stays the read side's one shape.
-- name: ListWikiHiddenAttachmentMutes :many
SELECT author_pubkey, d_tag FROM wiki_mutes
WHERE hide_attachments = 1
ORDER BY d_tag ASC, author_pubkey ASC;

-- name: ListForkBacklinks :many
-- Revisions whose fork_of points at any revision of the target article
-- (ticket 19 group B). v3 fork lineage is a bare revision ID, not a
-- coordinate, so "who built on this article" is a join against every
-- revision the article has. One row per forking article (author, d_tag).
SELECT DISTINCT wa.d_tag, wa.author_pubkey, wa.title
FROM wiki_revisions wa
JOIN wiki_revisions target ON wa.fork_of = target.id
WHERE target.author_pubkey = ? AND target.d_tag = ?
ORDER BY wa.d_tag, wa.author_pubkey;

-- name: ListWikilinkBacklinks :many
-- Other articles (any author, different d_tag) whose content contains an
-- Obsidian-style [[wikilink]] naming the target article by its d_tag
-- (title links are not matched in v3: title is mutable per revision and
-- the d_tag is the stable identity, ADR 0016). LIKE over the bracketed
-- d_tag rather than FTS, the same substring-not-ranked rule Search uses.
-- Deduped to one row per (author, d_tag). NOTE: keep this comment free of
-- non-ASCII characters - sqlc's SQLite lexer mis-parses them and emits a
-- truncated query.
SELECT DISTINCT wa.d_tag, wa.author_pubkey, wa.title
FROM wiki_revisions wa
WHERE wa.d_tag != ?1
  AND wa.content LIKE '%[[' || ?1 || ']]%'
ORDER BY wa.d_tag, wa.author_pubkey;

-- Revisions of other articles whose fork_of points at any revision of
-- the target article (ticket 19 group B): the fork descendants a DAG
-- page renders past the article's own revisions. Same join shape as
-- ListForkBacklinks, but returning full revision rows instead of one
-- row per forking article. NOTE: keep this comment ASCII only - sqlc's
-- SQLite lexer mis-parses non-ASCII and emits a truncated query.
-- name: ListWikiForkDescendants :many
SELECT child.id, child.d_tag, child.title, child.content, child.author_pubkey, child.created_at, child.fork_of, child.raw_event
FROM wiki_revisions child
JOIN wiki_revisions target ON child.fork_of = target.id
WHERE target.author_pubkey = ? AND target.d_tag = ?
ORDER BY child.created_at ASC;

-- One target author's response to a merge request (ticket 27).
-- Latest-per-(merge request, responder): a newer response replaces, so
-- accept-then-reject flips rather than double-counts. Only the merge
-- request's target author's response counts as the verdict (the read
-- side ignores other responders).
-- name: UpsertWikiMergeResponse :exec
INSERT INTO wiki_merge_responses (merge_request_id, responder_pubkey, verdict, created_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(merge_request_id, responder_pubkey) DO UPDATE SET
    verdict = excluded.verdict,
    created_at = excluded.created_at
WHERE excluded.created_at > wiki_merge_responses.created_at;

-- name: GetWikiMergeResponse :one
SELECT verdict, created_at FROM wiki_merge_responses
WHERE merge_request_id = ? AND responder_pubkey = ?;

-- Merge requests targeting me (the inbox's incoming half, ticket 27):
-- every proposal against any article of mine, most recent first.
-- name: ListWikiMergeRequestsTargetingAuthor :many
SELECT id, target_author_pubkey, target_d_tag, base_revision_id, proposed_revision_id, message, proposer_pubkey, created_at
FROM wiki_merge_requests
WHERE target_author_pubkey = ?
ORDER BY created_at DESC;

-- Merge requests I proposed (the inbox's outgoing half, ticket 27),
-- most recent first.
-- name: ListWikiMergeRequestsByProposer :many
SELECT id, target_author_pubkey, target_d_tag, base_revision_id, proposed_revision_id, message, proposer_pubkey, created_at
FROM wiki_merge_requests
WHERE proposer_pubkey = ?
ORDER BY created_at DESC;

-- name: GetWikiMergeRequest :one
SELECT id, target_author_pubkey, target_d_tag, base_revision_id, proposed_revision_id, message, proposer_pubkey, created_at
FROM wiki_merge_requests WHERE id = ?;
