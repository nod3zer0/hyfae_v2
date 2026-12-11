PRAGMA journal_mode=WAL;
-- WAL's standard pairing: commits stop fsync-per-transaction. The
-- durability trade is honest here — a power loss can drop the last
-- commits, never corrupt the store, and everything a dropped commit held
-- was network-delivered content the backfill can refetch. The 2026-11-24
-- ingest profile had every per-note commit paying that fsync (the store's
-- measured 2 -> 17 MB backfill burst wrote thousands of them).
PRAGMA synchronous=NORMAL;
PRAGMA foreign_keys=ON;

CREATE TABLE IF NOT EXISTS nodes (
    pubkey      TEXT PRIMARY KEY,
    description TEXT NOT NULL DEFAULT '',
    -- Profile metadata (kind-0-profiles ticket 03): what the newest
    -- kind-0 event this node ingested says about the author. updated_at
    -- is that event's created_at, the stale-replay guard.
    name        TEXT NOT NULL DEFAULT '',
    avatar_url  TEXT NOT NULL DEFAULT '',
    -- The avatar's P2P identity (identity-presentation ticket 03's
    -- parity fix): the same imeta extensions posts carry. When the
    -- Blossom upload succeeded, avatar_url names the mirror and these
    -- are the fallback; when it did not, these ARE the avatar and
    -- avatar_url is empty -- the media plane resolves the bytes.
    avatar_cid    TEXT NOT NULL DEFAULT '',
    avatar_sha256 TEXT NOT NULL DEFAULT '',
    updated_at  INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS notes (
    id            TEXT    PRIMARY KEY,
    content       TEXT    NOT NULL,
    timestamp     INTEGER NOT NULL,
    author_pubkey TEXT    NOT NULL,
    kind          INTEGER NOT NULL DEFAULT 0,
    -- Thread linkage (NIP-22 comments, ticket 11): root_id is the thing
    -- ultimately being discussed (a post, a wiki article, another
    -- comment); parent_id is the immediate reply target, equal to
    -- root_id for a top-level comment. NULL for a note that isn't a
    -- reply to anything.
    root_id       TEXT,
    parent_id     TEXT,
    parent_author TEXT,
    -- The original signed event, JSON-marshaled (ticket 13): what makes
    -- this note servable to a peer requesting it by id, verbatim and
    -- self-verifying. NULL for a note saved before this column existed.
    raw_event     BLOB,
    -- Discovery ring membership (implicit-endorsement ticket 05): 1
    -- when this note arrived through the bounded cold-start discovery
    -- sub (a stranger's post sampled for evaluation), 0 otherwise.
    -- Discovery rows are excluded from the ordinary feeds and evicted
    -- oldest-first by the ring trim, no protection rules (spec Q20);
    -- following the author clears the flag so their posts become
    -- first-class followed-author notes.
    discovered    INTEGER NOT NULL DEFAULT 0,
    -- The node's own arrival clock (moderation-standing follow-up,
    -- 2026-12-04): unix seconds stamped in saveUngated, the seam every
    -- content arrival converges on. Deliberately NOT the wire
    -- timestamp: a backfilled old post ingested today has an old
    -- timestamp and a now ingested_at. Consumers needing ARRIVAL (the
    -- standing-query gather, the discovery-ring trim) read this; 0
    -- means the row predates the column — fall back to the wire
    -- timestamp, never the epoch.
    ingested_at   INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_notes_root ON notes(root_id);
-- The discovery ring's trim rides EVERY ingest on a single-connection pool,
-- and without this index it is a full scan + sort over a table whose rows
-- carry multi-KB raw_event blobs (live-app-fixes ticket 02: measured
-- 100-150 ms per trim at 200k realistic rows, so a post-connect catchup
-- burst serialized into seconds of continuous hold and every queued ingest
-- died at "begin tx: context deadline exceeded").
-- The index is PARTIAL, deliberately: the plain composite
-- (discovered, timestamp) also perfectly served the feeds'
-- WHERE discovered = 0 ORDER BY timestamp DESC shape, and the planner
-- switching those reads off the full scan changed plan-sensitive
-- results (TestPost_FeedCarriesAuthorTrustPerTag and
-- TestPost_EditionsFeedPayloadCarriesLangAndRoot failed the moment the
-- composite existed and recovered when it went partial). Restricting
-- the index to discovered = 1 keeps the trim and the ring listing fast
-- (their WHERE discovered = 1 matches the partial condition exactly)
-- while every followed-feed read provably keeps the plan it always had.
CREATE INDEX IF NOT EXISTS idx_notes_discovered_ts ON notes(timestamp) WHERE discovered = 1;

-- Flat tags (ADR 0010): a note carries any number of tags, each an
-- independent membership - no parent/child relationship between tags, and
-- no separate tag table to own an identity beyond the string itself.
CREATE TABLE IF NOT EXISTS note_tags (
    note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    tag     TEXT NOT NULL,
    PRIMARY KEY (note_id, tag)
);

CREATE INDEX IF NOT EXISTS idx_note_tags_tag ON note_tags(tag);

-- Write-time feed projections (materialized-pools). Kind-1111 comments never
-- receive a row. The note remains canonical; these columns are fully derivable
-- and Rebuild replaces them at boot as the corruption/cutover backstop.
CREATE TABLE IF NOT EXISTS feed_pool_posts (
    note_id            TEXT PRIMARY KEY REFERENCES notes(id) ON DELETE CASCADE,
    created_at         INTEGER NOT NULL,
    rated              INTEGER NOT NULL,
    crowd_quality      REAL NOT NULL,
    projected_quality  REAL NOT NULL,
    lean               REAL NOT NULL,
    own_rated          INTEGER NOT NULL,
    own_agreement      REAL NOT NULL,
    trust              REAL NOT NULL,
    in_graph           INTEGER NOT NULL,
    followed           INTEGER NOT NULL,
    unknown            INTEGER NOT NULL,
    posting_rate_day   REAL NOT NULL,
    campaign_key       TEXT NOT NULL,
    reposts            INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_feed_pool_posts_created ON feed_pool_posts(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_feed_pool_posts_author ON feed_pool_posts(created_at DESC);

-- Asks are serveable pool items, not notes. Resolution removes the row, while
-- the composed cursor's served set prevents repetition before resolution.
CREATE TABLE IF NOT EXISTS feed_asks (
    id              TEXT PRIMARY KEY,
    kind            TEXT NOT NULL,
    reference_id    TEXT NOT NULL,
    asked_at        INTEGER NOT NULL,
    subject_pubkey  TEXT NOT NULL DEFAULT '',
    labeler_pubkey  TEXT NOT NULL DEFAULT '',
    namespace       TEXT NOT NULL DEFAULT '',
    value           TEXT NOT NULL DEFAULT '',
    reason          TEXT NOT NULL DEFAULT '',
    tag             TEXT NOT NULL DEFAULT '',
    tag_a           TEXT NOT NULL DEFAULT '',
    tag_b           TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_feed_asks_fifo ON feed_asks(asked_at, id);

-- Per-note static embeddings (tag-suggestion ticket 01): one vector
-- per note, the KNN corpus behind tag suggestions. Derived data -
-- written by the embedder (ingest path or on demand), never by the
-- network - and it dies with the note, same FK cascade as note_tags.
-- The vector is JSON ([f32]) rather than a packed blob: corpus sizes
-- are thousands of rows and the reader scans the whole table anyway,
-- so encode-time cost is not worth a bespoke binary format here.
CREATE TABLE IF NOT EXISTS note_embeddings (
    note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    vector  TEXT NOT NULL,
    PRIMARY KEY (note_id)
);

-- Trust is stored as Dirichlet evidence counts (r units positive, w
-- units negative), never as a score - ADR 0038: writers only ever add
-- testimony; the opinion ⟨b, d, u⟩ and the projected read P are derived
-- at compute time with prior weight W = 2.
-- materialized_at is the write-time stamp the ticket 08 forgetting
-- operator decays each cell from. Zero (build predating the column)
-- means the cell predates decay bookkeeping: it reads as ancient
-- testimony, pruned away on its first rewrite.
CREATE TABLE IF NOT EXISTS wot_self (
    tag            TEXT NOT NULL,
    target_id      TEXT NOT NULL,
    r              REAL NOT NULL,
    w              REAL NOT NULL,
    materialized_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (tag, target_id)
);

-- The trust cache's write counter (ticket 16): one row, bumped by every
-- repo mutation to either trust table — upserts, deletes, retractions —
-- so the cached WoT engine's staleness probe is a single scalar SELECT
-- that no mutation can bypass. The earlier probe (MAX over the two
-- stamps) missed deletes whose row carried an old stamp.
CREATE TABLE IF NOT EXISTS wot_epoch (
    id      INTEGER PRIMARY KEY CHECK (id = 1),
    counter INTEGER NOT NULL
);
INSERT OR IGNORE INTO wot_epoch (id, counter) VALUES (1, 0);

CREATE TABLE IF NOT EXISTS wot_peers (
 tag TEXT NOT NULL,
 sender_id TEXT NOT NULL,
 target_id TEXT NOT NULL,
 r REAL NOT NULL,
 w REAL NOT NULL,
 -- stamp is the SENDER's own last-write time, carried on the wire
 -- (trust-share-slices): the receiver ages the cell lazily from it,
 -- exactly like wot_self's materialized_at. Not the receive time.
 stamp INTEGER NOT NULL DEFAULT 0,
 -- last_seen is when this receiver last heard the cell in any event
 -- from its sender — the GC backstop's clock (TrustCellGCDays). A
 -- stable old-stamped opinion the sender keeps re-enumerating stays
 -- recently-heard; only silence expires it.
 last_seen INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY (tag, sender_id, target_id)
);

-- Friendship protocol retirement (2026-11): remove relationship rows from
-- upgraded databases as well as omitting the table from fresh schemas.
DROP TABLE IF EXISTS friendships;

-- One rater's two-axis judgement of one post (ADR 0008). A rater has at
-- most one rating per post; quality is what person-trust aggregates from,
-- agreement never is (ADR 0009).
CREATE TABLE IF NOT EXISTS ratings (
    -- FK-less deliberately: a missing local root is not proof that the signed
    -- rating is absent from the network. Orphans remain bounded/evictable and
    -- never make a root held/verified; own roots are protected at write time.
    post_id TEXT NOT NULL,
    rater_pubkey  TEXT    NOT NULL,
    author_pubkey TEXT    NOT NULL,
    agreement     REAL    NOT NULL,
    quality       REAL    NOT NULL,
    created_at    INTEGER NOT NULL,
    source        TEXT    NOT NULL DEFAULT 'compass',
    -- The wire event a derived row (source repost/reaction) came from:
    -- what a NIP-09 kind:5 deletion of that event must reference to
    -- retract the derived signal. NULL for compass rows.
    source_event_id TEXT,
    PRIMARY KEY (post_id, rater_pubkey)
);

-- Matches AverageQualityForAuthorTag's actual filter (rater_pubkey +
-- author_pubkey); the primary key (post_id, rater_pubkey) can't serve a
-- rater_pubkey-only or rater+author predicate.
CREATE INDEX IF NOT EXISTS idx_ratings_rater_author ON ratings(rater_pubkey, author_pubkey);

-- The accounting snapshot's protected-ness probe (the silent-pin fix):
-- loadNotes asks EXISTS(SELECT 1 FROM ratings WHERE post_id = notes.id
-- AND rater = ?) once per note row, and no other index leads with
-- post_id — every probe was a full ratings scan, which at a backfilled
-- account's scale turned interest.set (a pin) into a seconds-long
-- single-connection hold and the UI's 4s timeout into a silent
-- subscribe rollback.
CREATE INDEX IF NOT EXISTS idx_ratings_post ON ratings(post_id);

-- Ticket 09's legs table: one co-rating fact per (rater pair, post) --
-- the shared organ every dependence-weighted consumer reads, differing
-- only by which legs they plug (rater/rater -> dependence discount in
-- fusion; author/rater -> author feedback; self/rater -> display flavor
-- only, never evidence weights). Facts, not a statistic: the sign-
-- conflict flag of the pair's LATEST agreement stances on this post.
-- Refreshed on every rating save (Save rewrites the pair's rows for
-- that post, so a re-rating flips the conflict without double-counting
-- the co-rating) and fully derivable from ratings via RebuildCoRatings.
-- rater_a < rater_b lexicographically -- the pair is symmetric.
CREATE TABLE IF NOT EXISTS co_ratings (
    rater_a    TEXT    NOT NULL,
    rater_b    TEXT    NOT NULL,
    post_id    TEXT    NOT NULL,
    -- 1 when the two latest stances sit on strictly opposite sides of
    -- neutral (a.agreement * b.agreement < 0); a 0 stance conflicts
    -- with nothing.
    conflict   INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    PRIMARY KEY (rater_a, rater_b, post_id)
);

-- CoRatedStats asks "rater X vs anyone", indexed from either leg.
CREATE INDEX IF NOT EXISTS idx_co_ratings_a ON co_ratings(rater_a);
CREATE INDEX IF NOT EXISTS idx_co_ratings_b ON co_ratings(rater_b);

-- A post-to-post reference (shelf-mentions): the mentioning post names
-- the mentioned post inline (plain, no-stance). One direction per edge.
-- mentioning_id must NOT FK to notes with cascade delete: a mention
-- whose mentioning post this node no longer holds (relay backfill
-- delivered the reference before the post itself, or the post was
-- pruned) is still a live signal for the backlinks panel - the join in
-- ListPostMentions degrades such a row to the bare reference rather
-- than letting SQL vanish it. mentioned_id cascades because a mention
-- of a post that is gone is noise regardless.
CREATE TABLE IF NOT EXISTS post_mentions (
    mentioning_id TEXT NOT NULL,
    mentioned_id  TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    PRIMARY KEY (mentioning_id, mentioned_id)
);

CREATE INDEX IF NOT EXISTS idx_post_mentions_mentioned ON post_mentions(mentioned_id);

-- A language-edition edge (i18n ticket 04): the edition note names the
-- note it translates via an ["e", id, ..., "i18n"] tag. Modeled on
-- post_mentions above, including its reasoning: edition_id must NOT FK
-- to notes with cascade delete - an edge whose source note this node
-- no longer holds (relay backfill pruning) must survive rather than
-- vanish, because the group read re-derives over held notes either way.
-- original_id cascades, mirroring mentioned_id: an edition of a post
-- that is gone is noise regardless.
CREATE TABLE IF NOT EXISTS post_editions (
    edition_id  TEXT NOT NULL,
    original_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    PRIMARY KEY (edition_id, original_id)
);

CREATE INDEX IF NOT EXISTS idx_post_editions_original ON post_editions(original_id);

-- Tag-repair: a claim that tag is irrelevant to post_id (ADR 0008).
CREATE TABLE IF NOT EXISTS tag_disputes (
    -- Same bounded orphan policy as ratings, rather than incidental cascade.
    post_id TEXT NOT NULL,
    tag             TEXT    NOT NULL,
    disputer_pubkey TEXT    NOT NULL,
    status          TEXT    NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'valid', 'invalid')),
    created_at      INTEGER NOT NULL,
    PRIMARY KEY (post_id, tag, disputer_pubkey)
);

-- Tag aliases (shelf-mentions): a signed declaration that two tags name
-- the same community (#dune / #dune-herbert). The pair is stored in
-- canonical (sorted) order so a reversed declaration is the same row,
-- and there is deliberately NO status column - unlike tag_disputes a
-- declaration is a soft signal weighted by trust at read time, not a
-- claim that gets formally adjudicated.
CREATE TABLE IF NOT EXISTS tag_aliases (
    tag_a           TEXT    NOT NULL,
    tag_b           TEXT    NOT NULL,
    declarer_pubkey TEXT    NOT NULL,
    created_at      INTEGER NOT NULL,
    PRIMARY KEY (tag_a, tag_b, declarer_pubkey)
);

CREATE INDEX IF NOT EXISTS idx_tag_aliases_a ON tag_aliases(tag_a);
CREATE INDEX IF NOT EXISTS idx_tag_aliases_b ON tag_aliases(tag_b);

-- Shared tag aliasing: immutable signed declarations, same-signer withdrawals,
-- and separate viewer-local decisions. Redelivery never overwrites local state.
CREATE TABLE IF NOT EXISTS tag_alias_declarations (
    event_id           TEXT PRIMARY KEY,
    tag_a              TEXT NOT NULL,
    tag_b              TEXT NOT NULL,
    declarer_pubkey    TEXT NOT NULL,
    created_at         INTEGER NOT NULL,
    withdrawn_by       TEXT NOT NULL DEFAULT '',
    withdrawn_at       INTEGER NOT NULL DEFAULT 0,
    publication_status TEXT NOT NULL DEFAULT 'received'
);
CREATE INDEX IF NOT EXISTS idx_tag_alias_declarations_pair
    ON tag_alias_declarations(tag_a, tag_b, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_tag_alias_declarations_declarer
    ON tag_alias_declarations(declarer_pubkey, created_at DESC);

CREATE TABLE IF NOT EXISTS tag_alias_withdrawals (
    event_id          TEXT PRIMARY KEY,
    original_event_id TEXT NOT NULL,
    tag_a             TEXT NOT NULL,
    tag_b             TEXT NOT NULL,
    withdrawer_pubkey TEXT NOT NULL,
    created_at        INTEGER NOT NULL,
    publication_status TEXT NOT NULL DEFAULT 'received'
);
CREATE INDEX IF NOT EXISTS idx_tag_alias_withdrawals_original
    ON tag_alias_withdrawals(original_event_id);

CREATE TABLE IF NOT EXISTS tag_alias_local_states (
    event_id       TEXT PRIMARY KEY,
    state          TEXT NOT NULL CHECK (state IN ('pending', 'accepted', 'dismissed', 'removed')),
    previous_state TEXT NOT NULL DEFAULT '',
    updated_at     INTEGER NOT NULL
);

-- Exact membership identity, not a preferred spelling. A split or regroup gets
-- a new identity and cannot accidentally inherit a different group's display.
CREATE TABLE IF NOT EXISTS tag_alias_displays (
    group_key   TEXT PRIMARY KEY,
    replacement TEXT NOT NULL,
    updated_at  INTEGER NOT NULL
);

-- One immutable wiki article revision (ADR 0016 - a non-replaceable kind,
-- not NIP-33, so publishing a new revision never destroys an old one).
-- d_tag plus author_pubkey together identify an article's lineage; id is
-- this specific revision, never reused. fork_of is NULL for a revision
-- that isn't a fork of anyone else's article.
CREATE TABLE IF NOT EXISTS wiki_revisions (
    id            TEXT    PRIMARY KEY,
    d_tag         TEXT    NOT NULL,
    title         TEXT    NOT NULL,
    content       TEXT    NOT NULL,
    author_pubkey TEXT    NOT NULL,
    created_at    INTEGER NOT NULL,
    fork_of       TEXT,
    -- The original signed event, JSON-marshaled (ticket 13): what makes
    -- this revision servable to a peer requesting it by id, verbatim and
    -- self-verifying, rather than a reconstruction from the other columns
    -- that could never carry a valid signature. NULL for a revision saved
    -- before this column existed.
    raw_event     BLOB
);

CREATE INDEX IF NOT EXISTS idx_wiki_revisions_article ON wiki_revisions(author_pubkey, d_tag);

CREATE TABLE IF NOT EXISTS wiki_revision_tags (
    revision_id TEXT NOT NULL REFERENCES wiki_revisions(id) ON DELETE CASCADE,
    tag         TEXT NOT NULL,
    PRIMARY KEY (revision_id, tag)
);

CREATE INDEX IF NOT EXISTS idx_wiki_revision_tags_tag ON wiki_revision_tags(tag);

-- A proposal that the article identified by (target_author_pubkey,
-- target_d_tag) adopt proposed_revision_id as a new revision of its own.
CREATE TABLE IF NOT EXISTS wiki_merge_requests (
    id                   TEXT    PRIMARY KEY,
    target_author_pubkey TEXT    NOT NULL,
    target_d_tag         TEXT    NOT NULL,
    -- Proposals are signed/foreign annotations in the bounded orphan model;
    -- deleting a locally held revision must not cascade-delete them.
    base_revision_id     TEXT    NOT NULL,
    proposed_revision_id TEXT    NOT NULL,
    message              TEXT    NOT NULL,
    proposer_pubkey      TEXT    NOT NULL,
    created_at           INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_wiki_merge_requests_target ON wiki_merge_requests(target_author_pubkey, target_d_tag);

CREATE INDEX IF NOT EXISTS idx_wiki_merge_requests_proposer ON wiki_merge_requests(proposer_pubkey);

-- One target author's current accept/reject verdict on one merge request
-- (ticket 27). Latest-per-(merge request, responder): a newer response
-- replaces an older one, and a stale replay can't resurrect a retracted
-- verdict, the same guard pattern wiki_endorsements uses. Verdict is
-- 'accept' or 'reject'. Only the merge request's target author's response
-- counts as the verdict (enforced at the op level, not by SQL: the
-- subscription ingests any well-formed kind:8824 and the read side
-- ignores responders who are not the target author). Deliberately NOT
-- REFERENCES wiki_merge_requests(id): a response can arrive over the wire
-- before the merge request it responds to (relay ordering during
-- backfill, the same reasoning as post_reposts), and an orphaned row is
-- harmless since verdicts only ever render joined against a merge
-- request this node holds.
CREATE TABLE IF NOT EXISTS wiki_merge_responses (
    merge_request_id TEXT    NOT NULL,
    responder_pubkey TEXT    NOT NULL,
    verdict          TEXT    NOT NULL CHECK(verdict IN ('accept', 'reject')),
    created_at       INTEGER NOT NULL,
    PRIMARY KEY (merge_request_id, responder_pubkey)
);

CREATE INDEX IF NOT EXISTS idx_wiki_merge_responses_mr ON wiki_merge_responses(merge_request_id);

-- One reposter's NIP-18 kind:6 repost of one post (ticket 18). The pair
-- (post, reposter) is the identity - reposting twice does not create a
-- second row, so "how many reposts" is a straight row count, and the
-- repost_event_id is what an unrepost (NIP-09 kind:5 deletion) must
-- reference to be valid.
-- Deliberately NOT REFERENCES notes(id): a repost (kind:6) can arrive before
-- its target post does (a relay ordering that genuinely occurs during
-- backfill), and the embedded original inside the repost's own content is
-- already the authoritative payload - the counter row is bookkeeping, not
-- the repost itself. Orphaned rows are harmless: only posts that surface
-- in a feed ever get their count queried.
CREATE TABLE IF NOT EXISTS post_reposts (
    post_id         TEXT    NOT NULL,
    reposter_pubkey TEXT    NOT NULL,
    repost_event_id TEXT    NOT NULL,
    created_at      INTEGER NOT NULL,
    PRIMARY KEY (post_id, reposter_pubkey)
);

CREATE INDEX IF NOT EXISTS idx_post_reposts_reposter ON post_reposts(reposter_pubkey);


-- One labeler's current verdict on one wiki revision (ticket 19 group B).
-- Latest-per-(revision, labeler): an UpsertWikiEndorsement with a newer
-- created_at replaces the labeler's previous verdict, so endorse→debunk
-- flips rather than double-counts, and a stale replay can't resurrect a
-- retracted verdict - the same one-row-per-judge guard pattern the
-- pre-v3 wiki_endorsement_head table used. Deliberately NOT REFERENCES
-- wiki_revisions(id): an endorsement can arrive over the wire before the
-- revision it targets (relay ordering during backfill, the same reasoning
-- as post_reposts and wiki_library), and an orphaned row is harmless -
-- counts are only ever queried for revisions a node already holds.
CREATE TABLE IF NOT EXISTS wiki_endorsements (
    revision_id  TEXT    NOT NULL,
    labeler_pubkey TEXT  NOT NULL,
    verdict      TEXT    NOT NULL CHECK(verdict IN ('endorse', 'debunk')),
    reason       TEXT    NOT NULL DEFAULT '',
    start_line   INTEGER NOT NULL DEFAULT 0,
    end_line     INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL,
    PRIMARY KEY (revision_id, labeler_pubkey)
);

CREATE INDEX IF NOT EXISTS idx_wiki_endorsements_revision ON wiki_endorsements(revision_id);

-- One viewer's currently honored revision of one article (ADR 0034):
-- the kind 8822 resolution event's stored form. Latest per (resolver,
-- article) - a resolution naming a new revision replaces, a stale
-- replay (same revision, or older than what is stored) cannot flip it
-- back. Deliberately NOT REFERENCES wiki_revisions(id): a resolution
-- can arrive over the wire before the revision it honors (the same
-- backfill ordering as wiki_endorsements), and an orphaned row is
-- harmless - the DAG only renders resolutions against revisions this
-- node holds.
CREATE TABLE IF NOT EXISTS wiki_resolutions (
    resolver_pubkey TEXT    NOT NULL,
    author_pubkey   TEXT    NOT NULL,
    d_tag           TEXT    NOT NULL,
    revision_id     TEXT    NOT NULL,
    resolved_at     INTEGER NOT NULL,
    PRIMARY KEY (resolver_pubkey, author_pubkey, d_tag)
);

-- One viewer's last-read revision of one article (ADR 0034): the
-- post_reads precedent applied to articles (ADR 0031's shape -
-- viewer-local attention, never federated). Latest read wins, no
-- guard: a read is a read, and re-reading is what clears the
-- changed-since badge.
CREATE TABLE IF NOT EXISTS wiki_reads (
    viewer_pubkey TEXT    NOT NULL,
    author_pubkey TEXT    NOT NULL,
    d_tag         TEXT    NOT NULL,
    revision_id   TEXT    NOT NULL,
    read_at       INTEGER NOT NULL,
    PRIMARY KEY (viewer_pubkey, author_pubkey, d_tag)
);

-- Per-article mute, node-local only (ADR 0034): two INDEPENDENT
-- switches, because the two annoyances are different - mute_revisions
-- stops wiki.revised notifications for this article, hide_attachments
-- stops this node rendering the article's teaser in post context
-- lists. Like wiki_reads: attention state, never federated, never a
-- social signal. No viewer column - same single-user-node assumption
-- wiki_library makes (the saved set is also implicitly the local
-- user's).
CREATE TABLE IF NOT EXISTS wiki_mutes (
    author_pubkey     TEXT    NOT NULL,
    d_tag             TEXT    NOT NULL,
    mute_revisions    INTEGER NOT NULL DEFAULT 0,
    hide_attachments  INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (author_pubkey, d_tag)
);

-- Moderation labels (ticket 14): one flagging mechanism on kind:1985
-- (NIP-32), not a separate illegal-content track - a flag's namespace
-- (ugc warning / annotation neutral / appreciation positive) is the
-- only category distinction, per ADR 0022 as amended by the
-- tracker-reconciliation review. Flags never delete anything: this
-- table exists so a viewer's own reads can weight flags by how much
-- they trust the flagger (WoT), and so the friend-flagged surface can
-- prompt a trust decision. Latest label per (post, labeler): a
-- relabel replaces, never double-counts, and a stale replay cannot
-- flip a newer label back. Deliberately NOT REFERENCES notes(id): a
-- label can arrive over the wire before the post it targets (relay
-- ordering during backfill, the same reasoning as wiki_endorsements),
-- and an orphaned row is harmless - it only surfaces joined against a
-- post this node holds. The value is open-vocabulary: unknown values
-- under a known namespace are valid (ADR 0010's accept-and-normalise
-- posture), rendered generically by consumers, never rejected here.
CREATE TABLE IF NOT EXISTS post_labels (
    post_id      TEXT NOT NULL,
    labeler_pubkey TEXT NOT NULL,
    namespace    TEXT NOT NULL CHECK(namespace IN ('ugc', 'annotation', 'appreciation')),
    value        TEXT NOT NULL,
    reason       TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL,
    event_id     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (post_id, labeler_pubkey, namespace, value)
);

-- The community-tag feed's by-value read (feature-gap ticket 04): the
-- tag feed and the tag census union label-applied tags with literal
-- note_tags rows, and this index is that lookup.
CREATE INDEX IF NOT EXISTS idx_post_labels_value
    ON post_labels(namespace, value);

-- Retracted labels (moderation-ux ticket 13): the kind:5 deletions
-- naming held label events. The registry outlives the row it retracts -
-- a re-delivered original must not resurrect - while history stays in
-- the raw event store.
CREATE TABLE IF NOT EXISTS retracted_labels (
    event_id       TEXT PRIMARY KEY,
    labeler_pubkey TEXT NOT NULL,
    retracted_at   INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_post_labels_labeler ON post_labels(labeler_pubkey);

-- Profile labels (block-and-report ticket 02): one labeler's current
-- kind:1985 NIP-32 label on one PERSON (a p-tag target, NIP-32's own
-- profile-label form). A separate table from post_labels, whose
-- post_id is NOT NULL - reusing it would need a nullable post_id and
-- a routing rule in every read; a person target is a different thing
-- being labelled, not a post target with a missing post. The same
-- no-FK reasoning as post_labels holds here for the subject: a
-- profile label can arrive before this node has ever heard the
-- subject's notes, and the row only surfaces when a read asks about
-- the subject - an orphaned row is harmless. Open vocabulary under the
-- closed namespaces, accept-and-normalise, same as post_labels.
CREATE TABLE IF NOT EXISTS person_labels (
    subject_pubkey TEXT NOT NULL,
    labeler_pubkey TEXT NOT NULL,
    namespace      TEXT NOT NULL CHECK(namespace IN ('ugc', 'annotation', 'appreciation')),
    value          TEXT NOT NULL,
    reason         TEXT NOT NULL DEFAULT '',
    created_at     INTEGER NOT NULL,
    -- The original kind:1985 event. Person votes anchor this id; a legacy
    -- row without it stays displayable but is not vote-controllable until
    -- re-ingested (clean-schema rule, unreleased app).
    event_id       TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (subject_pubkey, labeler_pubkey, namespace, value)
);

CREATE INDEX IF NOT EXISTS idx_person_labels_labeler ON person_labels(labeler_pubkey);

-- Serves ListPersonLabelsWithValue (ADR 0041): "who claims to be me now?"
-- selects on value, which the primary key cannot reach (it leads with
-- subject_pubkey). IF NOT EXISTS, so an existing database picks it up on the
-- next boot exactly the way the table itself does.
CREATE INDEX IF NOT EXISTS idx_person_labels_value ON person_labels(value);

-- Person-flag votes (moderation-ux ticket 03): one voter's current
-- agree/disagree verdict on one original person-label event. The anchor is
-- the kind:1985 event id, never a post id; latest-per-(flag, voter) wins.
CREATE TABLE IF NOT EXISTS person_flag_votes (
    label_event_id TEXT NOT NULL,
    labeler_pubkey TEXT NOT NULL,
    namespace      TEXT NOT NULL,
    value          TEXT NOT NULL,
    voter_pubkey   TEXT NOT NULL,
    agree          INTEGER NOT NULL CHECK(agree IN (0, 1)),
    created_at     INTEGER NOT NULL,
    PRIMARY KEY (label_event_id, labeler_pubkey, namespace, value, voter_pubkey)
);

-- Media labels (media-flags ticket 01): one labeler's current kind:1985
-- label on one attachment, targeted by NIP-92 imeta's x content hash. Like
-- post_labels and person_labels there is deliberately no foreign key: a label
-- can arrive before the media or its wrapping post, and an orphan is harmless.
-- The hash identifies bytes, not a notes row or their author.
CREATE TABLE IF NOT EXISTS media_labels (
    sha256         TEXT NOT NULL,
    labeler_pubkey TEXT NOT NULL,
    namespace      TEXT NOT NULL CHECK(namespace IN ('ugc', 'annotation', 'appreciation')),
    value          TEXT NOT NULL,
    reason         TEXT NOT NULL DEFAULT '',
    created_at     INTEGER NOT NULL,
    event_id       TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (sha256, labeler_pubkey, namespace, value)
);

CREATE INDEX IF NOT EXISTS idx_media_labels_labeler ON media_labels(labeler_pubkey);

-- A post's attached wiki context (ticket 27): one attacher's current
-- article-as-context reference on one post. The article is named by the
-- pair (author_pubkey, d_tag), ADR 0016's article identity, plus the
-- revision id at attach time so the reader sees which revision the
-- attacher endorsed as context (an article's later revisions do not
-- silently change what a post's context card shows). Latest-per-
-- (post, attacher): a re-attach replaces, and a stale replay can't
-- resurrect a retracted reference (the upsert's attached_at guard).
-- Rows arrive both from the local attachContext op and from ingesting
-- the kind:30007 event the op publishes (ADR 0035), so a node holds
-- every attachment anyone made to any post it holds. Deliberately NOT
-- REFERENCES wiki_revisions(id) or notes(id): backfill ordering (same
-- reasoning as post_labels), and an orphaned row is harmless since it
-- only surfaces joined against a post and a consistently-owned revision
-- this node holds.
CREATE TABLE IF NOT EXISTS post_wiki_context (
    post_id        TEXT    NOT NULL,
    attacher_pubkey TEXT    NOT NULL,
    author_pubkey  TEXT    NOT NULL,
    d_tag          TEXT    NOT NULL,
    revision_id    TEXT    NOT NULL,
    attached_at    INTEGER NOT NULL,
    PRIMARY KEY (post_id, attacher_pubkey)
);

CREATE INDEX IF NOT EXISTS idx_post_wiki_context_post ON post_wiki_context(post_id);

-- Check votes (ADR 0034): one voter's current verdict on whether ONE
-- fact-check article belongs to ONE post (target is always
-- 'attachment' - community notes, kind 30005, were retired, ticket
-- 11). check_author is the article's author, attacher + d_tag
-- complete the coordinates. One row per (post, voter, check): a
-- re-vote replaces, guarded on created_at so a stale replay cannot
-- flip a newer verdict back. FK-less - a vote can arrive before its
-- post or check.
CREATE TABLE IF NOT EXISTS check_votes (
    post_id      TEXT NOT NULL,
    voter_pubkey TEXT NOT NULL,
    target       TEXT NOT NULL,
    check_author TEXT NOT NULL,
    attacher     TEXT NOT NULL DEFAULT '',
    d_tag        TEXT NOT NULL DEFAULT '',
    agree        INTEGER NOT NULL,
    created_at   INTEGER NOT NULL,
    PRIMARY KEY (post_id, voter_pubkey, target, check_author, attacher, d_tag)
);

-- One voter's current verdict on one kind:1985 moderation flag
-- (subjective-logic ticket 14): the flag identified by (post, labeler,
-- namespace, value). One row per (post, labeler, namespace, value,
-- voter): a re-vote replaces, guarded on created_at so a stale replay
-- cannot flip a newer verdict back - check_votes' exact shape. Persisted
-- (unlike moderation's votes before this ticket, which only ever existed
-- as a momentary WoT-evidence write) so a later viewer's own vote on the
-- same flag can retroactively score every other voter's accuracy against
-- it. FK-less - a vote can arrive before the flag it votes on.
CREATE TABLE IF NOT EXISTS flag_votes (
    post_id        TEXT NOT NULL,
    labeler_pubkey TEXT NOT NULL,
    namespace      TEXT NOT NULL,
    value          TEXT NOT NULL,
    voter_pubkey   TEXT NOT NULL,
    agree          INTEGER NOT NULL,
    created_at     INTEGER NOT NULL,
    PRIMARY KEY (post_id, labeler_pubkey, namespace, value, voter_pubkey)
);

-- A node's personal wiki library: articles the local user has saved for
-- later (ticket 19 group A). Article identity is the pair
-- (author_pubkey, d_tag), matching ADR 0016 - the article, not any single
-- revision of it. Deliberately NOT REFERENCES wiki_revisions: saving an
-- article before this node has fetched any of its revisions is legal
-- (backfill ordering, same reasoning as post_reposts), and an orphaned
-- row is harmless since a library entry only surfaces when its article is
-- also queryable.
CREATE TABLE IF NOT EXISTS wiki_library (
    author_pubkey TEXT    NOT NULL,
    d_tag         TEXT    NOT NULL,
    saved_at      INTEGER NOT NULL,
    PRIMARY KEY (author_pubkey, d_tag)
);

-- Manually pinned relays (ticket 34). Every row is a pin: auto-managed
-- convergence relays are never written here, so there is no pinned flag.
-- relay_type mirrors network.RelayType's integer values; a row surviving
-- a restart is the whole point of the table (relay.add/remove/set_type
-- write through; Provision restores).
CREATE TABLE IF NOT EXISTS relays (
    url          TEXT    NOT NULL PRIMARY KEY,
    relay_type   INTEGER NOT NULL DEFAULT 0,
    user_disabled INTEGER NOT NULL DEFAULT 0
);

-- Media blobs the media plane knows about (ticket 21). One content-
-- addressed store, one pin flag, one eviction rule: pinned = keep
-- (my uploads, precached-but-unconsumed feed media), cache = evictable
-- under pressure, least-recently-accessed first. The blob's bytes live
-- at data_path on disk; this row is the index. sha256 duplicates the
-- cid's multihash digest in plain hex because imeta's "x" tag and every
-- verification path in the media plane speak sha256, never raw CIDs.
CREATE TABLE IF NOT EXISTS media_blobs (
    cid         TEXT    NOT NULL PRIMARY KEY,
    sha256      TEXT    NOT NULL UNIQUE,
    data_path   TEXT    NOT NULL,
    size_bytes  INTEGER NOT NULL DEFAULT 0,
    pinned      INTEGER NOT NULL DEFAULT 0,
    last_access INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_media_blobs_pinned ON media_blobs(pinned, last_access);

-- Public attachment evidence outlives wrapping notes on purpose. Without these
-- rows, deleting a post would erase the author/exact-tag scopes needed to later
-- evaluate its still-held media. They are bookkeeping evidence, not an FK-owned
-- copy of the blob, and never imply pin state or authorship of the bytes.
CREATE TABLE IF NOT EXISTS media_attachments (
    reference_id TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    cid TEXT NOT NULL DEFAULT '',
    author_pubkey TEXT NOT NULL,
    tags_json TEXT NOT NULL DEFAULT '[]',
    created_at INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY(reference_id, sha256)
);
CREATE INDEX IF NOT EXISTS idx_media_attachments_sha ON media_attachments(sha256);
CREATE INDEX IF NOT EXISTS idx_media_attachments_cid ON media_attachments(cid);

-- One manifest-to-leaf membership, unique per root and chunk. Shared chunk
-- bytes are measured once globally and attributed to every applicable scope.
CREATE TABLE IF NOT EXISTS media_chunk_references (
    root_cid TEXT NOT NULL,
    chunk_cid TEXT NOT NULL,
    PRIMARY KEY(root_cid, chunk_cid)
);
CREATE INDEX IF NOT EXISTS idx_media_chunk_references_chunk ON media_chunk_references(chunk_cid);

-- Follow lists (ticket 25). A follow is a one-way public declaration
-- of interest (NIP-02 kind-3 on the wire); the whole list is the unit
-- of change there -- kind-3 is a replaceable event, so each edition
-- carries the follower's complete set. The graph table stores one row
-- per edge with the owning list's updated_at so a stale kind-3 replay
-- cannot resurrect an edge an unfollow removed: wholesale replacement
-- guarded by timestamp, the wiki_endorsements shape. The follow_lists
-- version row is the guard's anchor: the highest edition ever stored
-- for the list, kept in its own row so it survives the edge deletion of
-- an emptied list (MAX over the edges would fall back to 0 and let a
-- stale replay resurrect what the emptying edition removed).
CREATE TABLE IF NOT EXISTS follow_edges (
    follower   TEXT    NOT NULL,
    followed   TEXT    NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (follower, followed)
);

CREATE INDEX IF NOT EXISTS idx_follow_edges_followed ON follow_edges(followed);

CREATE TABLE IF NOT EXISTS follow_lists (
    follower   TEXT    NOT NULL PRIMARY KEY,
    updated_at INTEGER NOT NULL
);

-- Advertised relay lists (network-map-v2 ticket 01): a peer's NIP-65
-- kind:10002 relay list, one row per advertised relay. Kind 10002 is
-- replaceable, so each edition carries the author's complete list and
-- lands as a wholesale replacement guarded by updated_at -- the exact
-- follow_lists shape. relay_id is the URL (normalized on ingest,
-- NIP-65 tags carry URLs, not the network layer's composition-root
-- relay identities). The version row anchor lives in
-- node_relay_list_versions, the follow_lists reasoning verbatim:
-- MAX over the rows would fall back to 0 the moment an edition
-- empties a list, and a stale replay could then resurrect what the
-- emptying edition removed.
CREATE TABLE IF NOT EXISTS node_relay_lists (
    pubkey     TEXT    NOT NULL,
    relay_id   TEXT    NOT NULL,
    role       TEXT    NOT NULL CHECK (role IN ('inbox', 'outbox', 'both')),
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (pubkey, relay_id)
);

CREATE INDEX IF NOT EXISTS idx_node_relay_lists_relay ON node_relay_lists(relay_id);

-- The version anchor for a pubkey's advertised list (see above).
CREATE TABLE IF NOT EXISTS node_relay_list_versions (
    pubkey     TEXT    NOT NULL PRIMARY KEY,
    updated_at INTEGER NOT NULL
);

-- Direct messages (ticket 31 phase 2, ADR 0025): every decrypted DM
-- rumor this node has seen -- its own sends and ingested gift wraps
-- alike -- one row per message, append-only. The rumor id is the
-- primary key because it is content-derived (GiftUnwrap recomputes it
-- from the rumor's fields), so the same wrap arriving over two relays
-- or replayed after a restart stores one row, not two: idempotent by
-- construction, no dedup logic needed. "peer" is the other party from
-- this node's point of view (the recipient for a row this node
-- authored, the author for an ingested one) so both directions of a
-- conversation share one peer key and the conversations query is a
-- plain GROUP BY. A conversation is a query over these rows, never a
-- stored thread entity (ADR 0025's client-derived rule).
CREATE TABLE IF NOT EXISTS dm_messages (
    id         TEXT    PRIMARY KEY,
    author     TEXT    NOT NULL,
    peer       TEXT    NOT NULL,
    content    TEXT    NOT NULL,
    created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_dm_messages_peer ON dm_messages(peer, created_at);

-- One persisted user-facing notification (lvp-finishing ticket 01): a
-- module notification the host stored so the app can list it in the
-- notification center, mark it read, and badge on the unread count --
-- the only record that survives the app being closed when the event
-- fired. The id is content-derived (module + type + for + payload
-- digest) by the storing notifier, so the same notification computed
-- twice -- a note re-ingested over a second relay after a restart --
-- stores one row, not two. For is the local node's pubkey by the time
-- anything stores here (the sink filters to For == local first); the
-- column exists so a future multi-identity host does not need a
-- migration. read_at NULL means unread.
CREATE TABLE IF NOT EXISTS notifications (
    id         TEXT PRIMARY KEY,
    module     TEXT    NOT NULL,
    type       TEXT    NOT NULL,
    for_pubkey TEXT    NOT NULL,
    payload    TEXT    NOT NULL,
    created_at INTEGER NOT NULL,
    read_at    INTEGER
);

CREATE INDEX IF NOT EXISTS idx_notifications_unread
    ON notifications(for_pubkey, read_at);

-- The list path's covering index (the wasm-tier storm fix): List
-- queries WHERE for_pubkey = ? ORDER BY created_at DESC LIMIT ? —
-- the unread index above cannot serve the sort, so every call scanned
-- and sorted the whole table. Trivial at a fresh account's zero rows,
-- seconds at a backfilled account's thousands, and the center's
-- refresh-per-notification-event fired one such scan per ingested
-- note, serialized behind the single connection on the wasm tier.
CREATE INDEX IF NOT EXISTS idx_notifications_list
    ON notifications(for_pubkey, created_at DESC);

-- One-off flags and small host-side values keyed by string (kv). The
-- composition root uses it for one-time migrations like the firehose
-- purge marker; a dedicated column per flag on some existing table
-- would imply a per-flag migration instead of a row.
-- PRIVATE impact-digest memory (transparency-and-confidence ticket 03).
-- One local row per exact contribution, not a public counter or a wire fact.
-- Counts decrease after retractions without notifying; a later increase can
-- then be reported again against the lowered baseline.
CREATE TABLE IF NOT EXISTS impact_digest_snapshots (
    for_pubkey          TEXT NOT NULL,
    contribution_key    TEXT NOT NULL,
    last_notified_count INTEGER NOT NULL,
    PRIMARY KEY (for_pubkey, contribution_key)
);

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- Blocked tags (wayfinder ticket 03): a personal, local-only verdict --
-- "never store anything carrying this tag on this device" -- unlike a
-- moderation flag (social, WoT-weighted). A row here is the standing
-- ingest gate: sqlNoteRepo.Save/SaveDiscoveryNote reject any note whose
-- normalized tag set intersects it (one tag is enough, the user's
-- decision: "if it contains blocked tag its blocked"), except content
-- authored by this device's own identity. The blockTag op also purges
-- every non-own held note carrying the tag, so the verdict applies to
-- what is already stored, not just what arrives later.
CREATE TABLE IF NOT EXISTS blocked_tags (
    tag        TEXT PRIMARY KEY,
    blocked_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Personal mutes (block-and-report ticket 01): the local-authoritative
-- hide-this-person set. Mirrors blocked_tags' shape deliberately - the
-- two gates run side by side in the notes Save path. No purge rows,
-- no tombstones: a mute is a person verdict, not a topic verdict (no
-- rescue-dialog flow applies), and it is deliberately forward-looking
-- only - held notes stay stored, feeds exclude by join. Moderation-ux
-- ticket 08 removed the kind:10000 wire mirror and its version anchor
-- (the owner's "we should not publish mutes"): the table is the whole
-- truth, and a restored device starts unmuted.
CREATE TABLE IF NOT EXISTS blocked_people (
    pubkey     TEXT PRIMARY KEY,
    blocked_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Flagger exclusions (moderation-ux ticket 05): the local-only,
-- per-tag disable switch for a flagger's moderation influence. An
-- excluded labeler's labels contribute zero evidence in every weighing
-- path (post tallies and their feed effects, the person-label trusted
-- split, the media-label trusted split); nothing else about the person
-- changes - their posts still rank, their own content is untouched,
-- their labels still render, they just stop acting. tag '' is the
-- everywhere scope; any other value is one topical domain, the same
-- string the flag:tag/<tag> judgment axis keys on (the moderated
-- post's primary tag). Protected local state, deliberately never
-- published: discounting someone's verdicts is this device's private
-- reading choice, the mute publication reversal's sibling (ticket 08).
CREATE TABLE IF NOT EXISTS flagger_exclusions (
    labeler_pubkey TEXT NOT NULL,
    tag            TEXT NOT NULL,
    excluded_at    INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (labeler_pubkey, tag)
);

-- Tombstones for notes the gate rejected (wayfinder ticket 03): the
-- "this post is under the blocked tag #x" fact a dead reference needs.
-- Without a row here, a referenced-but-rejected post is
-- indistinguishable from one this node simply never saw, so a
-- notification or mention tap would show a generic not-found instead
-- of the rescue dialog (fetch anyway / unblock and fetch). Written by
-- the gate on every rejection and by the purge on every deleted note;
-- cleared for a note once a fetch-anyway stores it (its tags carry it
-- from then on). NOT REFERENCES notes(id): a tombstone exists precisely
-- because the note is NOT held.
CREATE TABLE IF NOT EXISTS note_tombstones (
    note_id     TEXT PRIMARY KEY,
    blocked_tag TEXT NOT NULL,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Author blocks (block-and-report ticket 03): the standing verdict that
-- never stores anything authored by this pubkey on this device -- unlike
-- a mute (social, local hide) it is "nothing from this author is kept
-- here". A row here is a standing ingest gate: sqlNoteRepo.Save and
-- SaveDiscoveryNote reject any note whose author is the pubkey, except
-- content authored by this device's own identity. The blockAuthor op
-- also purges every non-own held note by the author (comment trees
-- included), so the verdict applies to what is already stored, not just
-- what arrives later. Same tier as blocked_tags: a store verdict, not a
-- reading preference.
CREATE TABLE IF NOT EXISTS blocked_authors (
    pubkey     TEXT PRIMARY KEY,
    blocked_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Tag mutes (block-and-report ticket 03): the local reading-choice hide
-- list for tags. The read-side counterpart of a mute: held notes stay
-- stored, feeds exclude by tag join (excludeMutedObserved), nothing is
-- purged, no ingest gate, no tombstones -- "I do not want to read this
-- topic" rather than "this device must not hold it". Same tier as
-- blocked_people: a forward-looking reading choice, deliberately never
-- published.
CREATE TABLE IF NOT EXISTS muted_tags (
    tag      TEXT PRIMARY KEY,
    muted_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Per-author tag verdicts (block-and-report ticket 03): the narrow
-- cross of the two verdict tiers, one row per (author, tag, verdict).
-- verdict 'block' is the store tier scoped to the cross: the ingest
-- gate refuses that author's notes carrying that tag, and the
-- blockTagFrom op purges the author's held notes carrying it. verdict
-- 'mute' is the reading tier scoped to the cross: held rows stay
-- stored, reads exclude the join, nothing is refused at the gate.
-- Distinct rows per verdict because the two tiers can legitimately
-- coexist (a mute the user later upgraded to a block keeps the mute
-- row; the read pass only consults the mute row, the gate only the
-- block row).
CREATE TABLE IF NOT EXISTS author_tag_verdicts (
    author_pubkey TEXT NOT NULL,
    tag           TEXT NOT NULL,
    verdict       TEXT NOT NULL CHECK (verdict IN ('block', 'mute')),
    created_at    INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (author_pubkey, tag, verdict)
);

-- Tombstones for the verdicts that REMOVE held content and refuse
-- arrivals but are not a plain blocked tag: an author block, or an
-- author+tag block. The rescue dialog's fact for a dead reference
-- ("this post is gone because its author is blocked" / "... because a
-- blocked author carried tag #x"). The plain tag verdict keeps writing
-- the original note_tombstones; a note is tombstoned in exactly one of
-- the two tables -- the gate's first firing verdict wins, and the
-- TombstonesFor read consults both. NOT REFERENCES notes(id): the
-- tombstone exists precisely because the note is NOT held.
CREATE TABLE IF NOT EXISTS note_verdict_tombstones (
    note_id     TEXT PRIMARY KEY,
    verdict     TEXT NOT NULL CHECK (verdict IN ('author', 'author_tag')),
    author      TEXT NOT NULL DEFAULT '',
    tag         TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Contribution ledger (main-functions ticket 05, the fn:contribution
-- axis's own-experience anchor): one row per matched-to-want serving
-- this node OBSERVED -- either this node served a peer's fetch (the
-- Fulfiller's delivery path records it), or a peer's marker answered
-- one of this node's outstanding fetch handles (the requester side
-- attributes the delivery). Serving volume only counts toward wants
-- that were actually expressed (anti-gaming rule a); old serving
-- fades exponentially (rule c) -- the read side's decay, not a
-- deletion job.
CREATE TABLE IF NOT EXISTS contribution_ledger (
    peer      TEXT NOT NULL, -- whose serving this row records
    note_ids  TEXT NOT NULL, -- JSON array of the served ids (event) or the served sha256 (blob)
    weight    REAL NOT NULL DEFAULT 1.0, -- attestation weight (1.0 = own observation)
    served_at INTEGER NOT NULL DEFAULT (unixepoch()),
    kind      TEXT NOT NULL DEFAULT 'event', -- event (relay want-list fetch) | blob (WebRTC media fetch, ticket 09)
    requester TEXT NOT NULL DEFAULT '' -- responder-side rows: the peer who asked
);
CREATE INDEX IF NOT EXISTS idx_contribution_peer ON contribution_ledger(peer);

-- Participation ledger (relays-as-trackers ticket 05): per-day aggregate
-- buckets per (peer, direction, plane), upsert-added on every verified
-- serving or coordination event. Aggregate rows, never a raw traffic log:
-- no note ids, no bodies, no paths, no per-event timeline. The windowed
-- reads (24h/7d/30d) sum whole day buckets; retention drops buckets older
-- than the widest window, and the peer cap evicts the
-- least-recently-active peers beyond it (both applied inside the write).
CREATE TABLE IF NOT EXISTS participation_daily (
    peer       TEXT NOT NULL, -- the counterparty: requester (out) or server (in)
    direction  TEXT NOT NULL, -- in (they served us) | out (we served them)
    plane      TEXT NOT NULL, -- event | blob | relay (verified coordination help)
    day        TEXT NOT NULL, -- UTC day bucket, YYYY-MM-DD
    items      INTEGER NOT NULL DEFAULT 0,
    bytes      INTEGER NOT NULL DEFAULT 0,
    requests   INTEGER NOT NULL DEFAULT 0,
    answered   INTEGER NOT NULL DEFAULT 0,
    declined   INTEGER NOT NULL DEFAULT 0,
    updated_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (peer, direction, plane, day)
);
CREATE INDEX IF NOT EXISTS idx_participation_updated ON participation_daily(peer, updated_at);

-- Completed standing requests (relays-as-trackers ticket 23). One row per
-- successful local satisfaction, never per cancellation or timeout. The
-- target is an opaque id, pubkey, or saved-article d-tag; kind carries both
-- the readout type and whether the request was user-created or automatic.
-- No content FK is intentional: this diagnostic history outlives pruning of
-- the content that satisfied it. RequestHistoryRetention bounds row count.
CREATE TABLE IF NOT EXISTS request_history (
    target_id    TEXT NOT NULL,
    kind         TEXT NOT NULL,
    requested_at INTEGER NOT NULL,
    satisfied_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_request_history_satisfied
    ON request_history(satisfied_at DESC);

-- Durable topic-activity atlas (network-resilience ticket 02): which
-- relays -- and, for the people-discovery follow-up, which peers -- each
-- tag is observed on, with raw observation counts and a last-seen stamp.
-- One table for both subject namespaces, discriminated by kind, because
-- they are one mechanism (observed evidence, decayed by pruning) read by
-- two consumers (relay routing at boot, people discovery later). Rows
-- are upserted: observations increment, last_seen refreshes. Retention
-- is by age (TagActivityRetention, 30 days), a size bound like every
-- other evidence table.
CREATE TABLE IF NOT EXISTS tag_activity (
    tag          TEXT NOT NULL,
    subject      TEXT NOT NULL, -- relay ID (kind=relay) or peer pubkey (kind=peer)
    kind         TEXT NOT NULL, -- 'relay' | 'peer'
    observations INTEGER NOT NULL DEFAULT 1,
    last_seen    INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (tag, subject, kind)
);
CREATE INDEX IF NOT EXISTS idx_tag_activity_last_seen ON tag_activity(last_seen);

-- Relay provenance for notes (i18n ticket 08): one row per (note,
-- relay) this node observed serving that note. The note's content is
-- stored whole in notes.raw_event, but WHICH relay served it is local
-- observation metadata that previously died at the event pump - this
-- table is what survives it, so post.editions' sibling fetch can
-- prefer the relays where the original was actually seen (ticket 05
-- scope 3's recorded refinement). Both FK directions are deliberate
-- no-FKs, mirroring post_editions' own reasoning: relay_id carries no
-- cascade because a relay row leaving must not erase the observation
-- (GetHistoricalRelays reconstructs unknown-hint relays from the bare
-- ID), and note_id carries no FK at all because relay backfill
-- pruning must not erase the record of where a pruned note was seen -
-- a later re-fetch can still ask there. Rows are append-only and
-- idempotent: seen is seen.
CREATE TABLE IF NOT EXISTS note_origins (
    note_id  TEXT NOT NULL,
    relay_id TEXT NOT NULL,
    seen_at  INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (note_id, relay_id)
);

CREATE INDEX IF NOT EXISTS idx_note_origins_note ON note_origins(note_id);

-- Per-viewer read state (ADR 0031): one row per note this user has
-- actually read, written only by an explicit post.markRead impression
-- report - never by feed delivery (the FFI boot warm-up reads a feed
-- no human ever saw). The note_id carries no FK for the same reason
-- note_origins' does: attention history outlives the note, and relay
-- backfill pruning must not erase the record that a pruned post was
-- once read. Rows are append-only and idempotent (first impression
-- wins), and lookups are by PK so no secondary index exists.
CREATE TABLE IF NOT EXISTS post_reads (
    note_id TEXT PRIMARY KEY,
    read_at INTEGER NOT NULL DEFAULT (unixepoch())
);

-- -----------------------------------------------------------------------------
-- The libp2p swarm plane (v2-retirement ticket 03). Ported verbatim from
-- pkg/store's schema so a node's blocks, routes, peers and - most
-- importantly - its swarm identity survive the database swap: p2p_identity
-- holds the libp2p and Yggdrasil private keys, and rotating them on
-- upgrade would re-address the node out of the swarm. Two deliberate
-- non-merges with neighbours above: p2p_block is per-block (PutFileChunked's
-- DAG leaves are each a row), media_blobs is per-file - unification is its
-- own ticket; p2p_reputation is peer-attested accounting on the
-- swarm plane, contribution_ledger is fetch serving on the relay and
-- WebRTC planes (event rows and blob rows, media-webrtc ticket 09) - same
-- honour-the-tally instinct, different wires.
-- Two legacy tables are deliberately not here, having no live reader
-- anywhere (census in the ticket): p2p_upload (cooperative upload, flow
-- deleted with the legacy engine) and wantlist_cache (sole reader was
-- pkg/rendezvous, deleted in ticket 02).
-- -----------------------------------------------------------------------------

CREATE TABLE IF NOT EXISTS p2p_block (
    cid         TEXT PRIMARY KEY,
    sha256_hash TEXT NOT NULL,
    data_path   TEXT NOT NULL,
    size_bytes  INTEGER NOT NULL DEFAULT 0,
    pinned      INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_p2p_block_sha256 ON p2p_block(sha256_hash);

-- Persistent libp2p peer identity (singleton)
CREATE TABLE IF NOT EXISTS p2p_identity (
    id              INTEGER PRIMARY KEY CHECK (id = 1),
    peer_id         TEXT NOT NULL,
    private_key     BLOB NOT NULL,
    ygg_private_key BLOB,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);

-- Known peers in the Hyfae swarm (discovered via Nostr)
CREATE TABLE IF NOT EXISTS p2p_peer (
    peer_id      TEXT PRIMARY KEY,
    nostr_pub    TEXT NOT NULL,
    multiaddr    TEXT NOT NULL DEFAULT '',
    http_gateway TEXT NOT NULL DEFAULT '',
    role         TEXT NOT NULL DEFAULT 'desktop',
    last_seen    INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL DEFAULT (unixepoch())
);

CREATE INDEX IF NOT EXISTS idx_p2p_peer_nostr ON p2p_peer(nostr_pub);

-- Which peers are seeding which CIDs (from ephemeral Nostr events)
CREATE TABLE IF NOT EXISTS p2p_seeder (
    cid          TEXT NOT NULL,
    peer_id      TEXT NOT NULL,
    http_gateway TEXT NOT NULL DEFAULT '',
    announced_at INTEGER NOT NULL DEFAULT 0,
    expires_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (cid, peer_id)
);

CREATE INDEX IF NOT EXISTS idx_p2p_seeder_cid ON p2p_seeder(cid);

-- Local Bitswap ledger (bytes sent/received per peer): retired. Bitswap
-- accounting was never wired into the v2 exchange (v2-retirement ticket
-- 03's census), so no producer ever wrote it and the zombie ledger reads
-- are gone with it. No CREATE TABLE anymore: fresh databases do not
-- carry a table nothing writes, and old databases keep their dead rows
-- harmlessly — MigrateLegacyP2P deliberately carries none across.
-- Building ledger accounting back is ticket 05's ADR's call.

-- Peer attestations: "I (attester) received X from pubkey Y (subject)"
CREATE TABLE IF NOT EXISTS p2p_reputation (
    subject_pub     TEXT NOT NULL,
    attester_pub    TEXT NOT NULL,
    bytes_received  INTEGER NOT NULL DEFAULT 0,
    blocks_received INTEGER NOT NULL DEFAULT 0,
    event_id        TEXT NOT NULL DEFAULT '',
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (subject_pub, attester_pub)
);

-- Content routing table: who has which blocks (learned from downloads, gossip, redirects)
CREATE TABLE IF NOT EXISTS p2p_route (
    sha256_hash  TEXT    NOT NULL,
    peer_pub     TEXT    NOT NULL,
    source       TEXT    NOT NULL DEFAULT 'download'
                 CHECK(source IN ('download', 'gossip', 'redirect')),
    confidence   REAL    NOT NULL DEFAULT 1.0,
    learned_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    expires_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (sha256_hash, peer_pub)
);

CREATE INDEX IF NOT EXISTS idx_p2p_route_sha256 ON p2p_route(sha256_hash);
CREATE INDEX IF NOT EXISTS idx_p2p_route_expires ON p2p_route(expires_at);

-- Friend network addresses (from Nostr Kind 10094 replaceable events)
CREATE TABLE IF NOT EXISTS p2p_peer_addr (
    nostr_pub    TEXT    PRIMARY KEY,
    peer_id      TEXT    NOT NULL DEFAULT '',
    multiaddrs   TEXT    NOT NULL DEFAULT '',
    http_gateway TEXT    NOT NULL DEFAULT '',
    ygg_addr     TEXT    NOT NULL DEFAULT '',
    updated_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    expires_at   INTEGER NOT NULL DEFAULT 0
);

-- Backend-owned active-interest signals. These are local cache-priority facts,
-- not moderation verdicts or accepted-tag groups. The notice scopes added by
-- the notification-forwarding ticket (person-notice, exact-tag-notice, thread)
-- additionally project to persistent relay wants — tracked beside them in
-- retention_subscription_wants below — while the original exact-tag/person
-- kinds stay purely local cache policy.
CREATE TABLE IF NOT EXISTS retention_active_interests (
scope TEXT PRIMARY KEY,
kind TEXT NOT NULL CHECK(kind IN ('exact-tag', 'person', 'url', 'sha256', 'person-notice', 'exact-tag-notice', 'thread', 'thread-content')),
value TEXT NOT NULL,
subscribed INTEGER NOT NULL DEFAULT 1,
updated_at INTEGER NOT NULL,
last_activity INTEGER NOT NULL
);
-- Notice-subscription want ledger (notification-forwarding ticket 03): the
-- handle each subscribed notice scope's want was last published under, so
-- Backfill's sweep re-publishes only when a scope was never recorded (never
-- every tick — each re-publication burns EmissionBudgetDiscovery at every
-- responder), and can still publish the Retracted edition at the right
-- handle after a restart. A row whose scope is no longer a subscribed notice
-- interest is an orphan: Backfill supersedes the recorded handle with a
-- Retracted edition, then deletes the row.
CREATE TABLE IF NOT EXISTS retention_subscription_wants (
scope TEXT PRIMARY KEY,
handle TEXT NOT NULL,
updated_at INTEGER NOT NULL
);
-- Witness that a concrete relay accepted a request. The handle payload is not
-- proof of fulfillment; it lets a restarted node reattach response listeners.
CREATE TABLE IF NOT EXISTS request_response_leases (
handle TEXT NOT NULL,
relay_id TEXT NOT NULL,
kind INTEGER NOT NULL,
content TEXT NOT NULL,
accepted_at INTEGER NOT NULL,
PRIMARY KEY(handle, relay_id)
);
CREATE INDEX IF NOT EXISTS idx_request_response_leases_relay ON request_response_leases(relay_id);

CREATE TABLE IF NOT EXISTS retention_diagnostics (
id INTEGER PRIMARY KEY AUTOINCREMENT,
kind TEXT NOT NULL,
object_id TEXT NOT NULL,
scope TEXT NOT NULL DEFAULT '',
reason TEXT NOT NULL,
detail TEXT NOT NULL DEFAULT '',
created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_retention_diagnostics_time
ON retention_diagnostics(created_at DESC, id DESC);

-- Label suppressions (moderation-ux ticket 12): the viewer's local
-- "this applied verdict stops acting on my feeds" verdict, the show-anyaway
-- flow's disagree consequence. Protected local state, never published;
-- re-enabling is deleting the row. The tally itself is untouched - a
-- suppressed (post, value) row still renders; only its acting effects
-- are gated off for this viewer.
CREATE TABLE IF NOT EXISTS label_suppressions (
    post_id      TEXT NOT NULL,
    namespace    TEXT NOT NULL,
    value        TEXT NOT NULL,
    suppressed_at INTEGER NOT NULL,
    PRIMARY KEY (post_id, namespace, value)
);

-- Pinned notes (pins-and-saves ticket 01): local custodianship the
-- author's own deletion cannot silently undo. Two scopes share one
-- table: "save" is the user's bookmark (owner = self, value empty),
-- "evidence" is a person-flag fan-out item (owner + value record WHICH
-- flag owns the pin, the retraction lookup's key). status tracks the
-- deletion-ask lifecycle: "active" serves normally; "kept" records the
-- author's deletion attempt the user declined; "deleted" is the
-- tombstone stamp left when the user honored the deletion.
CREATE TABLE IF NOT EXISTS pinned_notes (
    note_id    TEXT NOT NULL,
    pinned_at  INTEGER NOT NULL,
    scope      TEXT NOT NULL,
    owner      TEXT NOT NULL,
    value      TEXT NOT NULL DEFAULT '',
    status     TEXT NOT NULL DEFAULT 'active',
    deleted_at INTEGER,
    PRIMARY KEY (note_id, scope)
);

-- The pending deletion asks the notification centre renders: one row
-- per (note, deletion event) the pin protection held. answer starts
-- "pending" and becomes "keep" or "delete" on the user's action.
CREATE TABLE IF NOT EXISTS pinned_deletion_asks (
    note_id           TEXT NOT NULL,
    deletion_event_id TEXT NOT NULL,
    author            TEXT NOT NULL,
    asked_at          INTEGER NOT NULL,
    answer            TEXT NOT NULL DEFAULT 'pending',
    PRIMARY KEY (note_id, deletion_event_id)
);
CREATE INDEX IF NOT EXISTS idx_pinned_notes_scope
ON pinned_notes(scope, pinned_at DESC);

-- URL objects (the objects feature, .scratch/objects/spec.md): one row
-- per normalized link a held note declares via its r tags. Written at
-- save from the note's URL list -- the same r tags reads re-derive from
-- raw_event -- so the census and the object feed slices query this
-- junction the way the tag census queries note_tags. Membership
-- evidence, not a copy of anything: the FK cascade mirrors note_tags,
-- and a note's URLs always live in its wire form first.
-- NOTE: keep comments ASCII only - sqlc's SQLite lexer mis-parses
-- non-ASCII and emits a truncated query.
CREATE TABLE IF NOT EXISTS note_urls (
    note_id TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    url     TEXT NOT NULL,
    PRIMARY KEY (note_id, url)
);
CREATE INDEX IF NOT EXISTS idx_note_urls_url ON note_urls(url);

-- Device-local blocked objects (the objects feature, grilling Q10): the
-- block verdict on one link or media hash. Deliberately NOT the
-- blocked_tags tier - no purge, no ingest gate, no tombstones - because
-- a blocked object is a reference verdict, not a topic verdict: the
-- rows it strikes are the object's census row and its object feed
-- slice, while posts carrying it stay governed by their own post-level
-- verdicts. One's own posts keep rendering everywhere regardless.
CREATE TABLE IF NOT EXISTS blocked_objects (
    kind       TEXT NOT NULL CHECK (kind IN ('url', 'sha256')),
    value      TEXT NOT NULL,
    blocked_at INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (kind, value)
);

-- URL labels (the objects feature, grilling Q10): one labeler's current
-- kind:1985 label on one link object, targeted by the note's own "r"
-- tag. Mirrors media_labels deliberately: no foreign key (a label can
-- arrive before the post carrying the link), the hash-identifies-bytes
-- rule becomes the URL-identifies-the-resource rule, and the same
-- closed namespaces gate the vocabulary.
CREATE TABLE IF NOT EXISTS url_labels (
    url            TEXT NOT NULL,
    labeler_pubkey TEXT NOT NULL,
    namespace      TEXT NOT NULL CHECK(namespace IN ('ugc', 'annotation', 'appreciation')),
    value          TEXT NOT NULL,
    reason         TEXT NOT NULL DEFAULT '',
    created_at     INTEGER NOT NULL,
    event_id       TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (url, labeler_pubkey, namespace, value)
);
CREATE INDEX IF NOT EXISTS idx_url_labels_labeler ON url_labels(labeler_pubkey);

-- Link previews (the objects feature, grilling Q11/Q12): one cached
-- OpenGraph read per normalized URL, fetched by this node's own preview
-- module at render time. The row is cache policy, never content of the
-- network: failed is the negative cache (a hostile or dead origin must
-- not cost a fetch per render), and the table is LRU-capped at insert.
CREATE TABLE IF NOT EXISTS url_previews (
    url          TEXT PRIMARY KEY,
    title        TEXT NOT NULL DEFAULT '',
    description  TEXT NOT NULL DEFAULT '',
    image_url    TEXT NOT NULL DEFAULT '',
    failed       INTEGER NOT NULL DEFAULT 0,
    fetched_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE INDEX IF NOT EXISTS idx_url_previews_fetched ON url_previews(fetched_at);

-- First-seen record (moderation-standing ticket 01, ADR 0055 section 1):
-- one row per observed pubkey, the local structural facts the structure
-- axis derives from. Monotonic merge on every accepted ingest: first_seen
-- keeps the earliest observation, last_seen advances, the kind set unions.
-- Opinion paths never write here and note deletions never touch it (it is
-- keyed by pubkey) -- the row is recomputable fact, never opinion.
CREATE TABLE IF NOT EXISTS first_seen_nodes (
    pubkey     TEXT PRIMARY KEY,
    first_seen INTEGER NOT NULL, -- earliest observation, unix seconds
    last_seen  INTEGER NOT NULL, -- latest observation, unix seconds
    kinds      TEXT NOT NULL    -- sorted comma-joined unique observed kinds
);

-- Vouch lists (moderation-standing tickets 04/05): the author's own
-- replaceable vouch set, one row per author whose new edition replaces
-- the old one wholesale. The SELF row is this viewer's vouch policy;
-- foreign rows are stored but gate nothing for this viewer. Content is
-- a JSON array of hex pubkeys.
CREATE TABLE IF NOT EXISTS vouch_lists (
    author     TEXT PRIMARY KEY,
    pubkeys    TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);

-- The upload outbox (wasm-e2e ticket 02's store->respond reorder): every
-- put's mirror fan-out is a row HERE, not a block on the put. The identity
-- (cid/sha256) is the composer's immediately; the mirror URL arrives when
-- the background upload lands, or the state says failed/canceled for the
-- outbox UI to retry or drop. One row per put; the cid is the key.
CREATE TABLE IF NOT EXISTS media_outbox (
    cid         TEXT    NOT NULL PRIMARY KEY,
    sha256      TEXT    NOT NULL,
    state       TEXT    NOT NULL, -- pending | uploaded | failed | canceled
    url         TEXT    NOT NULL DEFAULT '',
    attempts    INTEGER NOT NULL DEFAULT 0,
    last_error  TEXT    NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_media_outbox_state ON media_outbox(state, updated_at);
