-- name: GetNote :one
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, discovered, ingested_at
FROM notes WHERE id = ?;

-- name: ListNotes :many
-- Discovery rows excluded - unlike the author-scoped ListNotesByAuthor
-- below, which deliberately includes them. The unfiltered list backs
-- the repobridge snapshot (content this node offers peers and
-- gap-detects against) and the retention readout: strangers' sampled
-- posts are neither, and Fulfiller advertising them would break the
-- "never silently mixed" rule at the network layer.
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, discovered, ingested_at
FROM notes WHERE discovered = 0 ORDER BY timestamp DESC;

-- name: ListNotesByAuthor :many
-- Discovery rows are INCLUDED here (unlike the timeline reads above):
-- the author-scoped reads are the profile page and the shelf, which a
-- viewer reached by deliberately opening one author - the one place a
-- sampled stranger's posts must actually show, or clicking a Discovery
-- card's author lands on an empty profile (user report, trust-surfacing
-- follow-up). The timeline-style reads (ListNotes, ByKind, ByTag) keep
-- the exclusion, and the feed's authors branch never sees a flagged
-- row either: discovery only samples strangers, and following one
-- unflags their rows wholesale.
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, discovered, ingested_at
FROM notes WHERE author_pubkey = ? ORDER BY timestamp DESC;

-- The feed's per-author read (perf-hardening ticket 01, the audit's H2
-- stage 1): the author-scoped read with the kind scope and the page
-- bound pushed into SQL - the old read pulled every kind the node held
-- by the author and truncated in Go. Discovery rows are included for
-- the same reason as ListNotesByAuthor above. The page bound is the
-- feed's own limit: an author's newest `limit` kind-scoped notes
-- suffice for any page that size.
-- name: ListNotesByAuthorKindLimited :many
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, discovered, ingested_at
FROM notes WHERE author_pubkey = ? AND kind = ? ORDER BY timestamp DESC LIMIT ?;

-- The feed's per-author tagged read (perf-hardening ticket 01): one
-- author's newest `limit` kind-scoped notes carrying one tag - the tag
-- filter rides the same join as the shelf's tagged path, so the page
-- bound cannot be starved by rows the tag filter would drop. Discovery
-- rows included, same rationale as ListNotesByAuthor.
-- name: ListNotesByAuthorTagLimited :many
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered, n.ingested_at
FROM notes n
JOIN note_tags t ON t.note_id = n.id
WHERE n.author_pubkey = ? AND t.tag = ? AND n.kind = ?
ORDER BY n.timestamp DESC, n.id DESC LIMIT ?;

-- The same reads with an older-page boundary (perf-hardening ticket 01):
-- the Before cursor rides the timestamp/event-id tuple the feed's
-- pagination uses, so an older page fetches only rows past the boundary
-- instead of re-reading everything and filtering in Go.
-- name: ListNotesByAuthorKindLimitedBefore :many
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, discovered, ingested_at
FROM notes WHERE author_pubkey = ? AND kind = ?
  AND (timestamp < ? OR (timestamp = ? AND id < ?))
ORDER BY timestamp DESC, id DESC LIMIT ?;

-- name: ListNotesByAuthorTagLimitedBefore :many
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered, n.ingested_at
FROM notes n
JOIN note_tags t ON t.note_id = n.id
WHERE n.author_pubkey = ? AND t.tag = ? AND n.kind = ?
  AND (n.timestamp < ? OR (n.timestamp = ? AND n.id < ?))
ORDER BY n.timestamp DESC, n.id DESC LIMIT ?;

-- name: ListNotesByKind :many
-- Discovery rows excluded - see ListNotesByAuthor.
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, discovered, ingested_at
FROM notes WHERE kind = ? AND discovered = 0 ORDER BY timestamp DESC;

-- name: ListNotesByRoot :many
-- Every note in a thread (a comment, at any nesting depth, whose root_id
-- is this thread's root), oldest first: the natural reading order for a
-- discussion, unlike every other List* here which orders newest first.
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, discovered, ingested_at
FROM notes WHERE root_id = ? ORDER BY timestamp ASC;

-- name: SaveNote :exec
-- ingested_at rides the insert as the node's arrival stamp (see the
-- schema comment and TrimDiscoveryRing's): the wire timestamp is the
-- event's claim, this is the node's observation.
--
-- The conflict arm clears `discovered`: the ordinary path's acceptance
-- IS the promotion (the mirror of SaveDiscoveryNote's re-affirmation).
-- A note the ring sampled as a stranger's post becomes a first-class
-- held row the moment an ordinary ingest path accepts it — the follow
-- flip's rule (ClearDiscoveryForAuthor), generalized to every path
-- that promotes: the tags-sub's subscribed-tag deliveries, the widen's
-- explicitly fetched rows, a followed author's re-ingest after the
-- dedup map's wipe. Without this, a ring row re-saved by the widen
-- stayed invisible to every tag feed forever (the "most active tag is
-- now empty" report: the pinned tag's notes ring-ed as strangers'
-- posts, and the pin's own fetch could not promote them).
INSERT INTO notes (id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, ingested_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
    content       = excluded.content,
    timestamp     = excluded.timestamp,
    author_pubkey = excluded.author_pubkey,
    kind          = excluded.kind,
    root_id       = excluded.root_id,
    parent_id     = excluded.parent_id,
    parent_author = excluded.parent_author,
    raw_event     = excluded.raw_event,
    ingested_at   = excluded.ingested_at,
    discovered    = 0;

-- name: DeleteNote :exec
DELETE FROM notes WHERE id = ?;

-- name: AddNoteTag :exec
INSERT INTO note_tags (note_id, tag) VALUES (?, ?)
ON CONFLICT(note_id, tag) DO NOTHING;

-- name: DeleteNoteTags :exec
DELETE FROM note_tags WHERE note_id = ?;

-- name: ListTagsForNote :many
SELECT tag FROM note_tags WHERE note_id = ? ORDER BY tag ASC;

-- name: ListNotesByTag :many
-- Filtered to a single kind, not just a tag: a comment (ticket 11) copies
-- its root's tags for rating credit, so a plain tag-only query would mix
-- comments in with whatever kind the caller actually wants back.
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered, n.ingested_at
FROM notes n
JOIN note_tags t ON t.note_id = n.id
WHERE t.tag = ? AND n.kind = ? AND n.discovered = 0
ORDER BY n.timestamp DESC;

-- name: ListNotesByAuthorAndTag :many
-- The shelf's tagged path (shelf-mentions): one author's notes carrying
-- one tag, kind-scoped exactly like ListNotesByTag - same join, same
-- ordering, with the author filter added. Tags are flat (ADR 0010):
-- the literal tag only, alias expansion is a module-layer decision.
-- Discovery rows are included for the same reason as ListNotesByAuthor
-- above: the shelf is one deliberately-opened author's page.
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered, n.ingested_at
FROM notes n
JOIN note_tags t ON t.note_id = n.id
WHERE n.author_pubkey = ? AND t.tag = ? AND n.kind = ?
ORDER BY n.timestamp DESC;

-- Latest label per (post, labeler, namespace, value): a labeler can
-- carry several labels on one post at once (a CW set plus a spam flag,
-- wayfinder ticket 02's multiplicity fix), and each label's row is
-- individually replaceable - a stale replay cannot flip a newer
-- edition of the same label back (the wiki_endorsements guard shape).
-- name: UpsertPostLabel :exec
INSERT INTO post_labels (post_id, labeler_pubkey, namespace, value, reason, created_at, event_id)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(post_id, labeler_pubkey, namespace, value) DO UPDATE SET
    reason = excluded.reason,
    created_at = excluded.created_at,
    event_id = excluded.event_id
WHERE excluded.created_at > post_labels.created_at;

-- The retraction registry (moderation-ux ticket 13): a kind:5 deletion
-- naming one held label event marks the row retracted and the row is
-- deleted; the registry outlives it so a re-delivered original cannot
-- resurrect, and a NEW label event re-asserts freely.
-- name: SaveRetractedLabel :exec
INSERT INTO retracted_labels (event_id, labeler_pubkey, retracted_at)
VALUES (?, ?, ?)
ON CONFLICT(event_id) DO NOTHING;

-- name: IsLabelRetracted :one
SELECT COUNT(*) AS retracted
FROM retracted_labels
WHERE event_id = ?;

-- name: DeletePostLabelByEvent :execrows
DELETE FROM post_labels
WHERE event_id = ? AND labeler_pubkey = ?;

-- Every labeler's current label on one post, oldest first - the raw
-- material a read path weights by its own trust in each labeler.
-- Per-post lookup, one query per post: the house no-IN-list idiom (see
-- CountForPosts above).
-- name: ListPostLabels :many
SELECT post_id, labeler_pubkey, namespace, value, reason, created_at, event_id
FROM post_labels
WHERE post_id = ?
ORDER BY created_at ASC;

-- The friend-flagged surface (ticket 14): labels whose target post was
-- authored by one specific author. Per-author lookup (the no-IN-list
-- idiom): the caller iterates the friend set, trust-weights each label
-- in Go - WoT is a local read-side computation, not a database
-- aggregate. NOTE: keep this comment ASCII only - sqlc's SQLite lexer
-- mis-parses non-ASCII and emits a truncated query.
-- Feed-page batch (transparency ticket 02). Executed raw in notes.go:
-- sqlc cannot resolve a bind parameter inside json_each(). One query
-- returns every post label needed to assemble all cards on the page:
-- SELECT post_id, labeler_pubkey, namespace, value, reason, created_at, event_id
-- FROM post_labels
-- WHERE post_id IN (SELECT value FROM json_each(?))
-- ORDER BY created_at ASC, post_id ASC, labeler_pubkey ASC;

-- name: ListLabelsByPostAuthor :many
SELECT pl.post_id, pl.labeler_pubkey, pl.namespace, pl.value, pl.reason, pl.created_at, pl.event_id
FROM post_labels pl
JOIN notes n ON n.id = pl.post_id
WHERE n.author_pubkey = ?
ORDER BY pl.created_at ASC;

-- A post's attached wiki context (ticket 27). Latest-per-(post,
-- attacher): a re-attach replaces, never double-counts. The
-- attached_at guard (ADR 0035, the community note's shape) stops a
-- stale wire replay from resurrecting a replaced attachment. It is
-- >= and not the community note's strict > because the attacher's own
-- handler save and the echo of the very event that saved it carry the
-- same second: a strict guard would make the local row depend on
-- whether the echo arrived at all, and a same-second re-attach would
-- silently not replace locally while replacing everywhere else. Only
-- the attacher's own signed events can ever touch their own row (the
-- PK includes the attacher), so last-arrival-wins on ties gives a
-- self-inflicted rewind at worst.
-- A NIP-09 deletion of the attacher's kind:30007 address. Keep this
-- scoped to the attacher: every person has one independent slot on a post.
-- An older deletion must not remove a newer replacement. No tombstone is
-- retained for a row this node has not held, matching note deletions.
-- name: DeletePostWikiContext :execrows
DELETE FROM post_wiki_context
WHERE post_id = ? AND attacher_pubkey = ? AND attached_at <= ?;

-- name: SavePostWikiContext :exec
INSERT INTO post_wiki_context (post_id, attacher_pubkey, author_pubkey, d_tag, revision_id, attached_at)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(post_id, attacher_pubkey) DO UPDATE SET
    author_pubkey = excluded.author_pubkey,
    d_tag = excluded.d_tag,
    revision_id = excluded.revision_id,
    attached_at = excluded.attached_at
WHERE excluded.attached_at >= post_wiki_context.attached_at;

-- The join demands the pinned revision actually belong to the article
-- the attacher named (author and d-tag agreeing): a card never renders
-- one article's title beside another article's identity. A forged
-- triple from the wire is usually dropped at ingestion; this is the
-- read-side half, holding the line for triples that arrived before the
-- revision did (backfill ordering stored them unchecked).
-- name: ListPostWikiContext :many
SELECT c.attacher_pubkey, c.author_pubkey, c.d_tag, c.revision_id, c.attached_at,
       r.title, r.content, r.created_at AS revision_created_at, r.raw_event
FROM post_wiki_context c
LEFT JOIN wiki_revisions r ON r.id = c.revision_id
    AND r.author_pubkey = c.author_pubkey AND r.d_tag = c.d_tag
WHERE c.post_id = ?
ORDER BY c.attached_at DESC;

-- Tag census (ui-rework ticket 10): which flat tags exist on kind-1
-- posts this node holds and how many posts carry each. Kind-scoped for
-- the same reason ListNotesByTag is: comments copy their root's tags,
-- so an unscoped count would double every tag a discussion touches.
-- The LIKE filter feeds the tag browser's search box (prefix match,
-- case-insensitive per SQLite's ASCII LIKE). NOTE: keep this comment
-- ASCII only - sqlc's SQLite lexer mis-parses non-ASCII and emits a
-- truncated query.
-- name: CountPostsPerTag :many
SELECT t.tag AS tag, COUNT(*) AS n
FROM note_tags t
JOIN notes n ON n.id = t.note_id
WHERE n.kind = ? AND n.discovered = 0 AND t.tag LIKE ?
GROUP BY t.tag
ORDER BY n DESC, t.tag ASC;

-- Trending tags (feed tailoring): the census's recency-windowed
-- sibling. Same kind scoping and ring exclusion as CountPostsPerTag
-- (a comment's copied tags must not double a tag a discussion
-- touches, and a stranger's discovery sample is not held activity),
-- plus a unix-seconds floor so the count answers "what is being
-- talked about NOW" over the posts this node holds - a local truth,
-- never a global one (the node has no global view, and the UI must
-- not claim one). NOTE: keep this comment ASCII only - sqlc's SQLite
-- lexer mis-parses non-ASCII and emits a truncated query.
-- name: CountPostsPerTagSince :many
-- Author-diverse ranking (the xvd-stat fix): the count is DISTINCT
-- voices, not posts. One account flooding ninety blobs under one tag
-- made that tag the entire trending list; a tag is only as trending as
-- the number of different people talking in it. A flood of N posts by
-- one author counts 1.
SELECT t.tag AS tag, COUNT(DISTINCT n.author_pubkey) AS n
FROM note_tags t
JOIN notes n ON n.id = t.note_id
WHERE n.kind = ? AND n.discovered = 0 AND n.timestamp >= ?
GROUP BY t.tag
ORDER BY n DESC, t.tag ASC
LIMIT ?;

-- Check votes (ADR 0034): one voter's current verdict on one check
-- of one post. Latest-per-(post, voter, check), the community-notes
-- guard shape: a newer vote replaces, a stale replay cannot flip a
-- newer verdict back.
-- name: UpsertCheckVote :exec
INSERT INTO check_votes (post_id, voter_pubkey, target, check_author, attacher, d_tag, agree, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(post_id, voter_pubkey, target, check_author, attacher, d_tag) DO UPDATE SET
    agree = excluded.agree,
    created_at = excluded.created_at
WHERE excluded.created_at > check_votes.created_at;

-- Every voter's current verdict on every check of one post, oldest
-- first - the tally read. Grouping and weighting happen in the
-- module; this stays one plain keyed list.
-- name: ListCheckVotesForPost :many
SELECT post_id, voter_pubkey, target, check_author, attacher, d_tag, agree, created_at
FROM check_votes
WHERE post_id = ?
ORDER BY created_at ASC;

-- name: UpsertFlagVote :exec
INSERT INTO flag_votes (post_id, labeler_pubkey, namespace, value, voter_pubkey, agree, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(post_id, labeler_pubkey, namespace, value, voter_pubkey) DO UPDATE SET
    agree = excluded.agree,
    created_at = excluded.created_at
WHERE excluded.created_at > flag_votes.created_at;

-- Every voter's current verdict on one flag of one post, oldest first -
-- subjective-logic ticket 14's retroactive voter-accuracy scoring reads
-- this once the viewer's own vote is among the rows.
-- name: ListFlagVotesForFlag :many
SELECT post_id, labeler_pubkey, namespace, value, voter_pubkey, agree, created_at
FROM flag_votes
WHERE post_id = ? AND labeler_pubkey = ? AND namespace = ? AND value = ?
ORDER BY created_at ASC;
-- Every vote on one post across all flags, oldest first. Ticket 09's
-- read-time vote-to-row join reads this once per tally, never per flag:
-- the (post, value) rows fuse votes beside labels, deduping voters per
-- (namespace, value) in the module (the same voter may have rows under
-- several flaggers' flags of the same value).
-- name: ListFlagVotesForPost :many
SELECT post_id, labeler_pubkey, namespace, value, voter_pubkey, agree, created_at
FROM flag_votes
WHERE post_id = ?
ORDER BY created_at ASC;

-- Discovery ring (implicit-endorsement ticket 05): stranger posts
-- sampled by the bounded cold-start sub, flagged so the ordinary feeds
-- exclude them. Same upsert shape as SaveNote, with one guard: the
-- DO UPDATE only touches rows that are already ring rows. A stranger's
-- post can already exist as an ordinary row - a followed friend's
-- kind:6 repost materializes the embedded original through Save - and
-- flagging it here would pull the friend's reposted target out of the
-- ordinary feeds and under the ring trim. An ordinary row stays
-- ordinary; the pump's dedup map can't catch this because the embedded
-- original enters storage through the engine, never a sub reader.
-- name: SaveDiscoveryNote :exec
INSERT INTO notes (id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, discovered, ingested_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?)
ON CONFLICT(id) DO UPDATE SET
    content       = excluded.content,
    timestamp     = excluded.timestamp,
    author_pubkey = excluded.author_pubkey,
    kind          = excluded.kind,
    root_id       = excluded.root_id,
    parent_id     = excluded.parent_id,
    parent_author = excluded.parent_author,
    raw_event     = excluded.raw_event,
    discovered    = 1
WHERE notes.discovered = 1;

-- The discovery feed's storage: the ring, newest first.
-- name: ListDiscoveryNotes :many
SELECT id, content, timestamp, author_pubkey, kind, root_id, parent_id, parent_author, raw_event, discovered, ingested_at
FROM notes
WHERE discovered = 1 AND kind = 1
ORDER BY timestamp DESC;

-- Ring trim (spec Q20): keep the newest N discovery rows, delete the
-- rest oldest-first. The subquery names the surviving boundary row by
-- offset, so no bound parameter rides inside a window function (the
-- analyzer resolves a plain ? in an OFFSET just fine).
-- name: TrimDiscoveryRing :execrows
-- Arrival-ordered (moderation-standing follow-up, 2026-12-04): the ring
-- keeps the newest N by the node's own arrival clock, never the wire
-- timestamp. The wire-claimed timestamp sorted a backfilled old post
-- ingested today to the oldest end, and the very next stranger ingest
-- evicted a card the user had just rendered - the "look up repost
-- target: not found" report. ingested_at 0 (rows predating the column)
-- falls back to the wire timestamp through COALESCE, so pre-column rows
-- trim by claim rather than by epoch.
DELETE FROM notes
WHERE discovered = 1 AND id NOT IN (
    SELECT id FROM notes WHERE discovered = 1
    ORDER BY COALESCE(NULLIF(ingested_at, 0), timestamp) DESC
    LIMIT ?
);

-- The follow flip: a followed author's sampled posts become
-- first-class. Unflags, never deletes - the notes stay, the ring
-- simply stops owning their lifetime.
-- name: ClearDiscoveryForAuthor :execrows
UPDATE notes SET discovered = 0 WHERE author_pubkey = ? AND discovered = 1;

-- name: HotCommentedPosts :many
-- ADR 0032's hot list, comments axis: kind:1 posts that gathered at
-- least minCount comments since the window opened, hottest first,
-- bounded. The join back to the root note keeps wiki-revision and
-- wiki-merge-request threads out (their roots are not kind:1 posts,
-- so they never enter a post feed). One grouped query per feed call,
-- never a per-id loop.
SELECT p.id AS post_id, COUNT(*) AS n
FROM notes c
JOIN notes p ON p.id = c.root_id
WHERE c.kind = 1111 AND c.timestamp >= ? AND p.kind = 1
GROUP BY p.id
HAVING COUNT(*) >= ?
ORDER BY n DESC
LIMIT ?;

-- name: CountCommentsByRootAuthor :one
-- The resurfacing interaction check (ADR 0032): has THIS viewer ever
-- commented on the post? A point lookup run only on the resurfacing
-- shortlist, never as a sweep.
SELECT COUNT(*) AS n
FROM notes
WHERE root_id = ? AND author_pubkey = ? AND kind = 1111;

-- Label suppressions (moderation-ux ticket 12): the viewer's local
-- "this applied verdict stops acting on my feeds" verdict. One row per
-- (post, namespace, value); setting and clearing are separate ops, so
-- the write path needs no created_at race guard.
-- name: SaveLabelSuppression :exec
INSERT INTO label_suppressions (post_id, namespace, value, suppressed_at)
VALUES (?, ?, ?, ?)
ON CONFLICT(post_id, namespace, value) DO UPDATE SET
    suppressed_at = excluded.suppressed_at;

-- name: DeleteLabelSuppression :exec
DELETE FROM label_suppressions
WHERE post_id = ? AND namespace = ? AND value = ?;

-- name: ListLabelSuppressionsForPost :many
SELECT post_id, namespace, value, suppressed_at
FROM label_suppressions
WHERE post_id = ?;

-- The log's standing suppressions, newest first, bounded - a decision
-- surface, not an archive.
-- name: ListLabelSuppressions :many
SELECT post_id, namespace, value, suppressed_at
FROM label_suppressions
ORDER BY suppressed_at DESC
LIMIT ?;


-- name: CountDiscoveryRingByAuthor :one
-- The per-author ring budget's counter (the xvd-stat fix): how many of
-- this node's live discovery-ring rows one author already holds. The
-- save path skips an author at the cap, so a flooding account cannot
-- dominate the sample the interest picker and the Discovery tab read.
SELECT COUNT(*) AS n
FROM notes
WHERE author_pubkey = ? AND discovered = 1;
