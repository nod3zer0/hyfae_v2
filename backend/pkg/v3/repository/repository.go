// Package repository defines the storage interfaces for the v3 domain.
//
// Usage pattern:
//
//	store, err := sql.NewStore("path/to/app.db")
//	defer store.Close()
//
//	node, err := store.Nodes().Get(ctx, pubkey)
//
// Transactions:
//
//	err = store.WithTx(ctx, func(tx repository.Store) error {
//	    if err := tx.Nodes().Save(ctx, node); err != nil { return err }
//	    return tx.Notes().Save(ctx, note)
//	})
package repository

import (
	"context"
	"errors"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// ErrNotFound is returned by Get operations when the entity does not exist.
var ErrNotFound = errors.New("not found")

// ErrBlockedTag is returned by Notes().Save and Notes().SaveDiscoveryNote
// when the note carries a tag this device's user has blocked (wayfinder
// ticket 03): the note is not stored — its id is recorded as a
// tombstone instead, so a later reference can explain why it is absent.
// The note's author being the local user is the standing exception (own
// content survives one's own verdict); those saves never return this.
var ErrBlockedTag = errors.New("note carries a blocked tag")

// ErrMutedAuthor is returned by Notes().Save and DMs().Save when the
// item's author is a pubkey this device's user has muted
// (block-and-report ticket 01): the item is not stored and no
// tombstone is recorded — a mute is a person verdict, not a topic
// verdict, and the blocked-tag rescue-dialog flow (tombstone -> fetch
// anyway) must not apply to it. Callers gate on
// errors.Is(err, ErrMutedAuthor) the same way they gate on
// ErrBlockedTag: the absence is the user's own doing, not a failure.
// The author being the local user is the standing exception.
var ErrMutedAuthor = errors.New("note is from a muted author")

// IsStandingVerdict reports whether err is one of the user's standing
// verdicts refusing a save — a blocked tag, a muted author, a blocked
// author, or a muted tag (either kind of ErrBlockedTag/ErrMutedAuthor/
// ErrBlockedAuthor/ErrMutedTag wrapped form). Ingest sites
// gate on this instead of enumerating the sentinels: the absence is
// the user's own doing, not a failure, and the next verdict kind
// extends one function instead of six swallow sites.
func IsStandingVerdict(err error) bool {
	return errors.Is(err, ErrBlockedTag) || errors.Is(err, ErrMutedAuthor) ||
		errors.Is(err, ErrBlockedAuthor) || errors.Is(err, ErrMutedTag)
}

// ErrAlreadyResolved is returned by DisputeRepository.Resolve when the
// dispute is not currently pending — resolution is a one-way, terminal
// transition, so resolving twice (which would compound a trust penalty)
// or flipping an already-resolved verdict (without reversing its effect)
// are both rejected rather than silently applied.
var ErrAlreadyResolved = errors.New("dispute already resolved")

// NodeRepository persists social nodes (user profiles).
type NodeRepository interface {
	// Save inserts or updates a node (upsert by pubkey).
	Save(ctx context.Context, node social.Node) error
	// Get returns a node by pubkey. Returns ErrNotFound if absent.
	Get(ctx context.Context, pubkey string) (social.Node, error)
	// Delete removes a node by pubkey. No-ops if absent.
	Delete(ctx context.Context, pubkey string) error
	// List returns all stored nodes.
	List(ctx context.Context) ([]social.Node, error)
	// Search returns up to limit nodes whose name matches query as a
	// case-insensitive substring, or whose pubkey starts with query
	// (hex-prefix matching -- a full npub's hex form lands here too).
	// Name matches rank ahead of key matches, then by name for a
	// stable order. Backs the unified search's people scope.
	Search(ctx context.Context, query string, limit int) ([]social.Node, error)
	// SearchEventIDs runs the same name/key matcher as Search but
	// returns, for each matching author, the id of the newest kind-0
	// event this node persisted -- the ids a peer answers a
	// name-search want with, so the originator can fetch the events
	// verbatim through the normal Have->fetch handshake. Authors whose
	// metadata predates the event persistence are skipped, not an
	// error: there is simply no servable event yet.
	SearchEventIDs(ctx context.Context, query string, limit int) ([]string, error)
	// SearchArrivedSince runs the same name/key matcher as Search but
	// counts only rows whose first observation (first_seen_nodes, the
	// node's own arrival clock) is at or after since. Backs the
	// standing-query ledger's people half: a name-shaped want's gather
	// count is what the ask CAUSED to be held, and a profile fetched
	// today for a years-old identity must count under its arrival,
	// not under the profile's own wire timestamp.
	SearchArrivedSince(ctx context.Context, query string, since time.Time, limit int) ([]social.Node, error)
}

// MutedAuthor is one standing person verdict in the hidden-content log.
// MutedAt is unix seconds; the row names only the existing undo operation.
type MutedAuthor struct {
	Pubkey  string
	MutedAt int64
}

// BlockedTagVerdict is one standing tag verdict and the number of notes its
// surviving tombstones account for. A tombstone is evidence about a refused
// or purged held note id, not a claim about everything on the network.
type BlockedTagVerdict struct {
	Tag        string
	BlockedAt  int64
	Tombstones int
}

// ObservedNotes is one filtered note-list snapshot plus the rows its mute
// pass removed. Keeping the removed rows lets a multi-tag feed apply its
// match-all and exclusion predicates before counting distinct hidden notes.
type ObservedNotes struct {
	Notes      []network.Note
	MutedNotes []network.Note
	// MutedReasons names the verdict that removed each MutedNotes row
	// (block-and-report ticket 03's placeholder contract): the feed's
	// hidden section renders the reason and its undo, which only the
	// read pass that applied the exclusion knows. Kind is 'person',
	// 'tag', or 'cross'; Tag is empty for the person kind. Nil when the
	// read predates the contract or removed nothing.
	MutedReasons map[string]HiddenReason
}

// HiddenReason is one muted row's removal explanation: which verdict
// tier hid it and the tag the topic-scoped ones named.
type HiddenReason struct {
	Kind string
	Tag  string
}

// ObservedNoteRepository is the optional feed-read half implemented by the
// SQL store. NoteRepository stays source-compatible with module fakes; feeds
// use this richer snapshot when available and otherwise keep their old
// unreported-filter behavior rather than inventing a count.
type ObservedNoteRepository interface {
	ListByKindObserved(ctx context.Context, kind int) (ObservedNotes, error)
	ListByTagObserved(ctx context.Context, tag string, kind int) (ObservedNotes, error)
	ListDiscoveryNotesObserved(ctx context.Context) (ObservedNotes, error)
}

// HiddenVerdictRepository is the SQL-backed hidden-log read. It is optional
// for the same reason as ObservedNoteRepository: lightweight module fakes do
// not have to manufacture timestamps and tombstone aggregates they never had.
type HiddenVerdictRepository interface {
	ListBlockedTagVerdicts(ctx context.Context) ([]BlockedTagVerdict, error)
}

// VerdictTombstoneRepository is the rescue dialog's read across both
// tombstone tables (block-and-report ticket 03). Optional like
// ObservedNoteRepository: a fake that never writes a tombstone has no
// read to answer.
type VerdictTombstoneRepository interface {
	VerdictTombstonesFor(ctx context.Context, noteID string) (NoteTombstone, bool)
}

// ErrBlockedAuthor is returned by Notes().Save and Notes().SaveDiscoveryNote
// when the note's author is a pubkey this device's user has blocked
// (block-and-report ticket 03): the note is not stored — its id is recorded
// as a verdict tombstone (naming the author), the same rescue-dialog fact a
// blocked tag writes. Own content is the standing exception. Gate on it with
// errors.Is the same way ErrBlockedTag is gated.
var ErrBlockedAuthor = errors.New("note is from a blocked author")

// ErrMutedTag is returned by Notes().Save and Notes().SaveDiscoveryNote
// when the note carries a tag this device's user has muted
// (block-and-report ticket 03): the note is not stored and no tombstone is
// recorded — a mute is a reading choice, not a topic verdict, so the
// rescue-dialog flow must not apply. Already-held rows stay stored and are
// excluded at read time instead (the mute's forward-looking-only promise,
// the same one the person mute keeps). The own-content exception holds.
var ErrMutedTag = errors.New("note carries a muted tag")

// AuthorBlockVerdict is one standing author verdict and the number of notes
// its surviving verdict tombstones account for (the author block's shape of
// BlockedTagVerdict).
type AuthorBlockVerdict struct {
	Pubkey     string
	BlockedAt  int64
	Tombstones int
}

// MutedTagVerdict is one standing tag mute with the timestamp the hidden
// log renders.
type MutedTagVerdict struct {
	Tag     string
	MutedAt int64
}

// AuthorTagVerdictRow is one standing (author, tag) verdict, either
// tier. Verdict is 'block' (store tier) or 'mute' (reading tier).
type AuthorTagVerdictRow struct {
	AuthorPubkey string
	Tag          string
	Verdict      string
	CreatedAt    int64
}

// NoteTombstone is one note's verdict shadow, the rescue dialog's fact
// about why a referenced note id is absent from this store. Kind is
// 'tag' (the plain blocked-tag verdict, Tag names it), 'author' (the
// author block, Author names it), or 'author_tag' (the cross, both
// name it). StillBlocked reports whether the verdict stands right now.
type NoteTombstone struct {
	Kind         string
	Author       string
	Tag          string
	StillBlocked bool
}

// VerdictRepository is the block-and-report ticket 03 verdict set: the
// author block (store tier for a person), the tag mute (reading tier for a
// topic), and the per-author tag cross of both tiers. The SQL store
// implements it on the note repository — the ingest gates and the purge
// walks are note-store concerns — and it is optional the way
// ObservedNoteRepository is: module fakes that never hold a verdict are
// honest not to claim one.
type VerdictRepository interface {
	// BlockAuthor records the verdict and purges the author's held notes
	// (comment trees included, own content excepted), tombstoning each
	// deleted note. Returns how many notes the purge deleted.
	BlockAuthor(ctx context.Context, pubkey string) (int, error)
	// UnblockAuthor removes the verdict and its tombstones. Lossy by the
	// same decision as UnblockTag: nothing arrived or stayed during the
	// block, so the author starts cold.
	UnblockAuthor(ctx context.Context, pubkey string) error
	// BlockedAuthors lists the standing verdicts, newest first.
	BlockedAuthors(ctx context.Context) ([]string, error)
	// BlockedAuthorVerdicts joins each standing author verdict to the
	// tombstones it still owns, the hidden log's shape.
	BlockedAuthorVerdicts(ctx context.Context) ([]AuthorBlockVerdict, error)

	// MuteTag records the reading verdict: arrivals refused, held rows
	// read-excluded, nothing purged, no tombstone.
	MuteTag(ctx context.Context, tag string) error
	// UnmuteTag removes the verdict. Not lossy: held rows never left, so
	// they re-appear with the unmute.
	UnmuteTag(ctx context.Context, tag string) error
	// MutedTags lists the standing tag mutes, newest first.
	MutedTags(ctx context.Context) ([]string, error)
	// MutedTagDetails is MutedTags with timestamps, the hidden log's shape.
	MutedTagDetails(ctx context.Context) ([]MutedTagVerdict, error)

	// BlockTagFrom records the (author, tag) block and purges the author's
	// held notes carrying the tag (trees included, own content excepted),
	// tombstoning each deleted note under the author-tag verdict.
	BlockTagFrom(ctx context.Context, author, tag string) (int, error)
	// UnblockTagFrom removes the (author, tag) block verdict and its
	// tombstones. A standing mute row for the same cross is untouched.
	UnblockTagFrom(ctx context.Context, author, tag string) error
	// MuteTagFrom records the (author, tag) reading verdict.
	MuteTagFrom(ctx context.Context, author, tag string) error
	// UnmuteTagFrom removes the (author, tag) mute verdict. A standing
	// block row for the same cross is untouched.
	UnmuteTagFrom(ctx context.Context, author, tag string) error
	// AuthorTagVerdicts lists every standing (author, tag) verdict, both
	// tiers, newest first.
	AuthorTagVerdicts(ctx context.Context) ([]AuthorTagVerdictRow, error)
}

// MuteDetailRepository adds the timestamps needed by the transparency log.
type MuteDetailRepository interface {
	ListMutedDetails(ctx context.Context) ([]MutedAuthor, error)
}

// NoteRepository persists network notes (posts/events).
type NoteRepository interface {
	// Save inserts or updates a note (upsert by ID), replacing its tag set
	// atomically with note.Tags. Returns ErrBlockedTag when the note
	// carries a blocked tag (see the error's own doc comment).
	Save(ctx context.Context, note network.Note) error
	// SaveIgnoringBlock is Save without the blocked-tag gate: the
	// fetch-anyway path (wayfinder ticket 03), where an explicit user
	// request for one named note outranks the standing verdict. Only
	// post.fetchById calls this; every ingest path keeps Save.
	SaveIgnoringBlock(ctx context.Context, note network.Note) error
	// Get returns a note by ID, tags included. Returns ErrNotFound if absent.
	Get(ctx context.Context, id string) (network.Note, error)
	// Delete removes a note by ID (and its tags). No-ops if absent.
	Delete(ctx context.Context, id string) error
	// DeleteForAuthor is the author-initiated delete (post-lifecycle
	// ticket 02): removes the note, its held comment-tree descendants
	// (comments authored by ownPubkey survive — the user's own words
	// are theirs even under a deleted root), and its edition-direction
	// edges (post_editions rows whose edition_id it is; the
	// original_id direction cascades in SQL). Tags and other derived
	// note-FK rows cascade with the note. Ratings and comparable signed
	// annotations instead stay in the bounded orphan model. post_reposts
	// rows deliberately survive: no FK exists there, and a repost
	// counter over a gone post is read-join noise, not data (the
	// caller passes ownPubkey = the local user, spec D3 — NOT the
	// wire deletion's author, whose keying would invert the rule on
	// the ingest side). Returns how many notes were removed.
	DeleteForAuthor(ctx context.Context, id, ownPubkey string) (int, error)
	// TreeIDs lists the note and its held comment-tree descendants —
	// the ids a DeleteForAuthor would remove — as a read-only walk the
	// caller can consult before deleting (pins-and-saves ticket 01's
	// pin-protection pre-check runs it outside the delete transaction).
	TreeIDs(ctx context.Context, id string) ([]string, error)
	// DeleteForAuthorExcept is DeleteForAuthor with a skip set: pinned
	// note ids survive the author's deletion (the pin protection), the
	// rest of the tree goes. Same own-comment exception, same edge
	// cleanup; a skipped node's subtree is NOT pruned past it.
	DeleteForAuthorExcept(ctx context.Context, id, ownPubkey string, skip map[string]struct{}) (int, error)
	// List returns all stored notes ordered by timestamp descending.
	List(context.Context) ([]network.Note, error)
	// ListByAuthor returns notes by a specific author pubkey.
	ListByAuthor(ctx context.Context, pubkey string) ([]network.Note, error)
	// ListByAuthorKindLimited is the feed's per-author read
	// (perf-hardening ticket 01): one author's newest `limit` notes of
	// one kind, the bound and scope pushed into SQL — the old read
	// pulled every held row of every kind and truncated in Go.
	ListByAuthorKindLimited(ctx context.Context, pubkey string, kind, limit int) ([]network.Note, error)
	// CountNotesByTags is the census's grouped read (the sweep's
	// performance M2, ticket 12): DISTINCT held notes carrying any of
	// the tags, kind-scoped and mute-excluded — the same answer the
	// per-member ListByTag scan produced, in one grouped query.
	CountNotesByTags(ctx context.Context, tags []string, kind int) (int, error)
	// NewestPostPerTag is the subscription home's new-state read: the
	// newest held post's timestamp per tag, one grouped query. The
	// Tags screen compares it against each tag's last visit for the
	// qualitative "new posts since <date>" line.
	NewestPostPerTag(ctx context.Context) (map[string]int64, error)
	// ListByAuthorTagLimited is the feed's tagged per-author read
	// (perf-hardening ticket 01): the tag filter rides the note_tags
	// join in SQL, so the page bound cannot be starved by rows the tag
	// filter would drop.
	ListByAuthorTagLimited(ctx context.Context, pubkey, tag string, kind, limit int) ([]network.Note, error)
	// ListByAuthorKindLimitedBefore / ListByAuthorTagLimitedBefore are
	// the older-page halves of the same reads: rows strictly past the
	// (timestamp, event-id) boundary, newest first, bounded.
	ListByAuthorKindLimitedBefore(ctx context.Context, pubkey string, kind, limit int, beforeTS int64, beforeID string) ([]network.Note, error)
	ListByAuthorTagLimitedBefore(ctx context.Context, pubkey, tag string, kind, limit int, beforeTS int64, beforeID string) ([]network.Note, error)
	// ListByKind returns notes of a specific kind.
	ListByKind(ctx context.Context, kind int) ([]network.Note, error)
	// ListByTag returns every note of the given kind carrying tag, most
	// recently updated first — the storage behind a tag feed. Tags are
	// flat (ADR 0010): this is a plain membership lookup, never a
	// hierarchy walk. Scoped to kind (ticket 11): a comment copies its
	// root's tags for rating credit, so a tag-only lookup would otherwise
	// mix comments in with whatever kind the caller actually wants.
	ListByTag(ctx context.Context, tag string, kind int) ([]network.Note, error)
	// ListByAuthorAndTag is ListByTag with one more conjunct — one
	// author's notes of the given kind carrying the literal tag, newest
	// first (shelf-mentions): the storage behind post.shelf's tagged
	// path. Alias expansion is deliberately not this layer's job.
	ListByAuthorAndTag(ctx context.Context, author, tag string, kind int) ([]network.Note, error)
	// SearchPosts returns kind:1 posts whose full text contains every
	// whitespace-separated term in query, ordered by SQLite bm25 relevance.
	// Comments and other note kinds are never indexed. Empty queries return
	// an empty slice; limit caps the result count.
	SearchPosts(ctx context.Context, query string, limit int) ([]network.Note, error)
	// SearchPostsSince is SearchPosts bounded by the node's own arrival
	// clock (the notes.ingested_at column, stamped in saveUngated) rather
	// than the event's claimed wire timestamp: the standing-query gather
	// asks "what did this want cause to be HELD since it was published",
	// and a backfilled two-year-old post fetched today is exactly the
	// hit the wire timestamp would wrongly exclude. Posts predating the
	// column (arrival 0) fall back to their wire timestamp.
	SearchPostsSince(ctx context.Context, query string, since time.Time, limit int) ([]network.Note, error)
	// SearchPostsByURL is the objects feature's search leg (grilling
	// Q7): kind:1 posts whose r-tagged links carry the fragment
	// anywhere in the normalized URL — host, path, whatever the
	// searcher typed. Image hashes are deliberately unreachable this
	// way; the "more in network" sheet is their entry point.
	SearchPostsByURL(ctx context.Context, fragment string, limit int) ([]network.Note, error)

	// --- Blocked tags (wayfinder ticket 03) ---

	// BlockTag records the personal, local-only verdict "never store
	// anything carrying tag" and purges what it already covers: every
	// held note carrying tag is deleted (its comment trees included —
	// comments carry their root's tags, coherent totality), except
	// content authored by this device's own identity. Each deleted note
	// leaves a tombstone naming the tag, so a dead reference can offer
	// the rescue dialog. Returns the number of notes deleted.
	BlockTag(ctx context.Context, tag string) (int, error)
	// UnblockTag removes the verdict and every tombstone naming the
	// tag: the tag starts cold (nothing carrying it was stored during
	// the block) and past tombstones must not masquerade as blocked
	// references once the verdict is gone. Lossy by decision — no
	// retroactive catch-up.
	UnblockTag(ctx context.Context, tag string) error
	// ListBlockedTags returns every blocked tag, most recently blocked
	// first — the tag browser's blocked list.
	ListBlockedTags(ctx context.Context) ([]string, error)
	// --- Blocked objects (the objects feature, grilling Q10) ---

	// BlockObject records the device-local verdict "strike this object
	// from the census and from its feed slice". Deliberately NOT the
	// BlockTag tier: no purge, no ingest gate, no tombstones — a
	// blocked object is a reference verdict, not a topic verdict, and
	// posts carrying it stay governed by their own post-level
	// verdicts.
	BlockObject(ctx context.Context, obj ObjectRef) error
	// UnblockObject removes the verdict. Lossy like UnblockTag by the
	// same reasoning: nothing was deleted, so nothing needs
	// restoring — the census row simply counts again.
	UnblockObject(ctx context.Context, obj ObjectRef) error
	// ListBlockedObjects returns every blocked object, most recently
	// blocked first — the census's strike list and the Objects
	// screen's blocked rows.
	ListBlockedObjects(ctx context.Context) ([]BlockedObject, error)
	// PurgeBlockedTag re-runs the delete half of BlockTag (purge plus
	// tombstones, own content excepted) without touching the verdict
	// rows — the re-block after unblock, and the shared body the block
	// op itself calls. Returns the number of notes deleted.
	PurgeBlockedTag(ctx context.Context, tag string) (int, error)

	// TombstonesFor reports the blocked tag that kept noteID out of
	// this store, and whether it is still blocked (an unblock clears
	// the rows; the second return is the live verdict, not a cached
	// one). Ok false means no tombstone — the id was never gated out.
	TombstonesFor(ctx context.Context, noteID string) (tag string, stillBlocked bool, ok bool)
	// TombstoneBlockedTag records that noteID was rejected for tag —
	// the gate's own write, exposed so the fetch-anyway path can clean
	// up (a stored note's tombstone stops being true).
	TombstoneBlockedTag(ctx context.Context, noteID, tag string) error
	// ClearTombstone drops noteID's tombstone — called when a note is
	// stored under the user's explicit fetch-anyway request.
	ClearTombstone(ctx context.Context, noteID string) error
	// CountPostsPerTag is the tag census (ui-rework ticket 10): every
	// flat tag on notes of the given kind, with how many such notes
	// carry it, most-used first. Prefix filters the tag (empty = all)
	// for the tag browser's search. A count is a count of held notes,
	// never a moderation statement — the rail renders it as entry into
	// the idea space and nothing more.
	CountPostsPerTag(ctx context.Context, kind int, prefix string) ([]TagCount, error)
	// TrendingPostsPerTag is the census's recency-windowed sibling
	// (feed tailoring): notes of the given kind created at or after
	// sinceUnix (unix seconds), counted per tag, busiest first, capped
	// at limit rows. The count answers "what is being talked about
	// NOW" over the posts this node holds — a local truth that widens
	// with relay convergence and backfill, never a global claim.
	TrendingPostsPerTag(ctx context.Context, kind int, sinceUnix int64, limit int) ([]TagCount, error)
	// TrendingObjects is the objects feature's census (objects spec,
	// grilling Q1-Q3): the recency-windowed count of link objects (r
	// tags over the note_urls junction) and media objects (imeta
	// SHA256s over the media module's attachment evidence) on held
	// notes of the given kind, busiest first across BOTH kinds, capped
	// at limit rows. Same local-truth contract as TrendingPostsPerTag:
	// what this node holds, never a global claim.
	TrendingObjects(ctx context.Context, kind int, sinceUnix int64, limit int) ([]ObjectCount, error)
	// ListByObjectObserved is the object feed slice: every held note of
	// the given kind carrying the object (an r-tagged URL or an imeta
	// sha256), newest first, with the mute-filter evidence attached —
	// the ObservedNotes contract ListByTagObserved keeps, so the object
	// slice rides the same feed predicates as every tag slice.
	ListByObjectObserved(ctx context.Context, kind int, obj ObjectRef) (ObservedNotes, error)
	// ListByRoot returns every note in a thread (a comment at any nesting
	// depth whose ReplyTo.Root is rootID), oldest first — the storage
	// behind reading a discussion (ticket 11).
	ListByRoot(ctx context.Context, rootID string) ([]network.Note, error)
	// DeleteByKindOutsideAuthors is the one-time firehose purge: every
	// note of kind whose author is not in the authors set (which callers
	// guarantee non-empty). FK cascades clear note_tags and post_mentions
	// rows referencing a deleted note. Returns the number of rows removed.
	DeleteByKindOutsideAuthors(ctx context.Context, kind int, authors []string) (int64, error)

	// --- Feed traction (ADR 0032) ---

	// HotCommented returns kind:1 posts that gathered at least minCount
	// comments since (unix seconds), hottest first, bounded by limit —
	// the comments axis of the hot list the default feed weaves in.
	// One grouped query per feed call, never a per-id loop.
	HotCommented(ctx context.Context, since int64, minCount, limit int) ([]EngagementCount, error)
	// CommentCounts returns how many comments each root carries, for
	// the feed's per-card counts. Roots with no comments are absent from
	// the map, not zero-valued (the CountForPosts convention). Feed-path
	// only: the batched read runs raw json_each over the pool, so it is
	// not transaction-safe (the ReadSet discipline).
	CommentCounts(ctx context.Context, rootIDs []string) (map[string]int, error)
	// CountCommentsByRootAuthor answers how many comments authorPubkey
	// wrote on rootID — the resurfacing interaction check, a point
	// lookup run on the shortlist only, never as a sweep.
	CountCommentsByRootAuthor(ctx context.Context, rootID, authorPubkey string) (int, error)

	// --- Discovery ring (implicit-endorsement ticket 05) ---

	// SaveDiscoveryNote upserts a note into the discovery ring: like
	// Save, but flags the row discovered so the ordinary feeds exclude
	// it and the ring trim owns its lifetime (no protection rules,
	// spec Q20).
	SaveDiscoveryNote(ctx context.Context, note network.Note) error
	// ListDiscoveryNotes returns the discovery ring, newest first.
	ListDiscoveryNotes(ctx context.Context) ([]network.Note, error)
	// TrimDiscoveryRing keeps the newest keep of the discovery ring and
	// deletes the rest, oldest first. Returns the number of rows removed.
	TrimDiscoveryRing(ctx context.Context, keep int) (int64, error)
	// ClearDiscoveryForAuthor unflags every discovery row authored by
	// pubkey — the follow flip: their sampled posts become first-class
	// followed-author notes. Returns the number of rows unflagged.
	ClearDiscoveryForAuthor(ctx context.Context, pubkey string) (int64, error)

	// --- Moderation labels (ticket 14) ---

	// SaveLabel records labeler's current label on one post. Latest per
	// (post, labeler): a newer label replaces an older one, and a stale
	// replay of an older one is ignored.
	SaveLabel(ctx context.Context, l PostLabel) error
	// ListLabels returns every labeler's current label on one post,
	// oldest first — the raw material a read path weights by its own
	// trust in each labeler (WoT is the caller's computation, never
	// SQL's).
	ListLabels(ctx context.Context, postID string) ([]PostLabel, error)
	// ListLabelsForPosts is the feed page's batched variant. Trust remains
	// the caller's computation; SQL returns every raw label once for the page.
	ListLabelsForPosts(ctx context.Context, postIDs []string) ([]PostLabel, error)
	// ListPostLabelsByNamespaceValue reads every standing label of one
	// namespace carrying one value (the community-tag feed's by-value
	// lookup, feature-gap ticket 04).
	ListPostLabelsByNamespaceValue(ctx context.Context, namespace, value string) ([]PostLabel, error)
	// CountAnnotationTagPosts is the tag census's label-side half: one
	// row per annotation:tag/<name> value with the count of distinct
	// held posts carrying it.
	CountAnnotationTagPosts(ctx context.Context) ([]AnnotationTagCount, error)
	// ListLabelsByPostAuthor returns every label whose target post was
	// authored by authorPubkey, oldest first — the friend-flagged
	// surface's storage: the caller iterates the friend set (one call
	// per friend, the no-IN-list idiom) and trust-weights each label
	// in Go, never in SQL.
	ListLabelsByPostAuthor(ctx context.Context, authorPubkey string) ([]PostLabel, error)

	// --- Person labels (block-and-report ticket 02) ---

	// SavePersonLabel records labeler's current label on one person
	// (a profile label, NIP-32's p-tag form). Same latest-per-key and
	// stale-replay guard as SaveLabel.
	SavePersonLabel(ctx context.Context, l PersonLabel) error
	// ListPersonLabels returns every labeler's current label on one
	// person, oldest first — personFlags' raw material, weighted by
	// the caller's own trust in each labeler (WoT is the caller's
	// computation, never SQL's).
	ListPersonLabels(ctx context.Context, subjectPubkey string) ([]PersonLabel, error)
	// ListPersonLabelsWithValue returns every person label carrying exactly
	// this value, across all subjects, oldest first — the one read that goes
	// the other way round. Every other label read starts from a subject, and
	// a person's *successors* are by definition not subjects they hold: a
	// migration claim targets the new key, so asking "who claims to be me
	// now?" is a question about a value, not about a row the viewer already
	// has (ADR 0041, docs/nips/compromise-and-migration.md).
	//
	// Exact match, not a prefix: the compound values
	// ("migration-from:<pubkey>") are built so that one whole statement is
	// one exact string.
	ListPersonLabelsWithValue(ctx context.Context, value string) ([]PersonLabel, error)

	// --- Media labels (media-flags ticket 01) ---

	// SaveMediaLabel records labeler's current label on one attachment hash,
	// with the same latest-per-key upsert and stale-replay guard as SaveLabel.
	SaveMediaLabel(ctx context.Context, l MediaLabel) error
	// SaveURLLabel records one labeler's current label on one link object
	// (the objects feature), the media label's upsert semantics keyed by
	// the normalized URL.
	SaveURLLabel(ctx context.Context, l URLLabel) error
	// ListURLLabels returns every labeler's current label on one URL,
	// oldest first. Trust weighting belongs to the caller, not SQL.
	ListURLLabels(ctx context.Context, url string) ([]URLLabel, error)
	// ListMediaLabels returns every labeler's current label on one hash, oldest
	// first. Trust weighting belongs to the caller, not SQL.
	ListMediaLabels(ctx context.Context, sha256 string) ([]MediaLabel, error)
	// ListMediaLabelsForHashes is the tag-feed's batched lookup: one query for
	// every distinct hash on a page, rather than one read per attachment.
	ListMediaLabelsForHashes(ctx context.Context, hashes []string) ([]MediaLabel, error)
	// ListAllMediaLabels returns every held media label, newest first,
	// unbounded — the flagger roster's media half (moderation-ux
	// ticket 06), grouped by labeler in the module.
	ListAllMediaLabels(ctx context.Context) ([]MediaLabel, error)
	// ListContributionAdoptions returns current post/person/media labels in
	// exact contribution groups containing contributor. Trust is evaluated
	// by the impact digest, never joined into this raw-label read.
	ListContributionAdoptions(ctx context.Context, contributor string) ([]ContributionAdoption, error)
	// --- Post wiki context (ticket 27) ---

	// SavePostContext records attacher's current wiki-context reference
	// on one post. Latest-per-(post, attacher): a re-attach replaces, and
	// a stale replay of an older reference is ignored.
	SavePostContext(ctx context.Context, c PostWikiContext) error
	// DeletePostContext removes one attacher's attachment as of deletedAt,
	// leaving other attendees and newer replacements untouched. Like the
	// existing NIP-09 note deletion, an unheld target is a best-effort no-op.
	DeletePostContext(ctx context.Context, postID, attacherPubkey string, deletedAt int64) (bool, error)
	// ListPostContext returns every current wiki-context reference on
	// one post, most recently attached first, each carrying the joined
	// revision when this node has it (Revision nil otherwise).
	ListPostContext(ctx context.Context, postID string) ([]PostWikiContext, error)
	// PostContextsForPosts returns every current wiki-context reference
	// on any of the posts, keyed by post id — the feed-card marker's
	// one grouped read (ADR 0034). No joined revision: the marker wants
	// the article's LATEST revision, not the attach-time pin, so it
	// consults the wiki repo itself. Feed-path only like CommentCounts
	// (raw json_each over the pool, not transaction-safe); a post with
	// no attachments is absent from the map.
	PostContextsForPosts(ctx context.Context, postIDs []string) (map[string][]PostWikiContext, error)

	// --- Mentions (shelf-mentions) ---

	// SaveMention records that the note mentioningID references the note
	// mentionedID. Idempotent: a re-ingested mention collapses to one
	// row, matching Save's discipline.
	SaveMention(ctx context.Context, mentioningID, mentionedID string) error
	// ListMentionsOf returns every locally held note that mentions
	// postID, most recently mentioned first, tags included. Backfill
	// ordering means a mention can arrive before the mentioning note
	// itself; such a row stays invisible to this list (and to any count
	// the caller derives from it) until the note is ingested — the
	// backlinks panel renders held notes, never bare references.
	ListMentionsOf(ctx context.Context, postID string) ([]network.Note, error)

	// --- Language editions (i18n ticket 04) ---

	// SaveEdition records that the note editionID translates the note
	// originalID. Idempotent: a re-ingested edge collapses to one row,
	// matching Save's discipline. The edge is only meaningful when this
	// node holds both ends; callers gate on that (the same rule
	// SaveMention's callers apply), so a note whose target we never
	// ingest simply never grows an edge.
	SaveEdition(ctx context.Context, editionID, originalID string) error
	// EditionGroup returns the connected component of edition edges
	// containing id, over held notes only: the original plus every
	// edition of it, and editions-of-editions reached transitively (an
	// author who translates a translation is normal, not an edge case).
	// Ordered oldest first, so the caller does not have to sort. An
	// unknown id yields an empty slice, not an error — every absence is
	// empty, the module op contract.
	EditionGroup(ctx context.Context, id string) ([]network.Note, error)
	// QueryByTagValues is the LOCAL half of network.Filter's TagValues
	// (i18n ticket 05): the tag-value queries a relay answers by index,
	// answered from what this node holds, so a caller can write one
	// code path for "what I hold" and "what the network has". The
	// letters, and what each one means here:
	//
	//   - "l": notes whose declared language (ticket 03's NIP-32 label)
	//     is one of the values, lowercased - Lang is derived from Raw,
	//     never stored as a column, so the match runs after the read.
	//   - "e": notes with an edge (post_editions OR post_mentions) to
	//     any of the value ids, single hop - the literal value match a
	//     relay's #e index performs, NOT EditionGroup's transitive
	//     walk.
	//   - "d": notes whose parameterized-replaceable DTag matches.
	//
	// Any other letter is an explicit error, never a silent empty list:
	// "unsupported locally" and "nothing matched" look identical to
	// the caller and only one of them is an honest answer. The
	// network.Filter's other fields (Kinds, Authors, Since, Until,
	// Limit, and the discovery-row exclusion every other corpus read
	// applies) constrain the result the same way they constrain the
	// wire query; an empty tag-values map answers empty.
	QueryByTagValues(ctx context.Context, tagValues map[string][]string, filter network.Filter) ([]network.Note, error)

	// --- Note origins (i18n ticket 08) ---

	// SaveOrigins records the relays a note was observed on, one
	// idempotent row per (note, relay): the event pump's delivery loop
	// calls it with Note.SeenOn, so relay provenance survives into
	// storage — the refinement ticket 05 recorded ("prefer where the
	// original was seen"), which needed exactly this to exist. No gate,
	// no delete: seen is seen, and both sides of a row outlive their
	// referents by design (relay backfill pruning must not erase the
	// record of where a pruned note was seen).
	SaveOrigins(ctx context.Context, noteID string, relayIDs []string) error
	// OriginsFor answers the relays a note was observed on, most
	// recent first — the RelayHints seed for the edition sibling fetch.
	// An unknown note answers empty, never an error: no origins is the
	// pre-ticket state and every caller degrades to its existing plan.
	OriginsFor(ctx context.Context, noteID string) ([]string, error)

	// --- Check votes (ADR 0034) ---

	// SaveCheckVote upserts one voter's current verdict on one check
	// of one post. Latest-per-(post, voter, check): a re-vote replaces,
	// a stale replay of an older one is ignored.
	SaveCheckVote(ctx context.Context, v CheckVote) error
	// ListCheckVotes returns every voter's current verdict on every
	// check of one post, oldest first. Grouping, per-viewer weighting,
	// and tiering happen in the module — this is the plain keyed list.
	ListCheckVotes(ctx context.Context, postID string) ([]CheckVote, error)

	// --- Flag votes (subjective-logic ticket 14) ---

	// SaveFlagVote upserts one voter's current verdict on one flag
	// (post, labeler, namespace, value). Latest-per-(flag, voter): a
	// re-vote replaces, a stale replay of an older one is ignored. The
	// vote itself is persisted here (moderation's votes previously only
	// ever existed as a momentary WoT-evidence write) so a later
	// viewer's own vote on the same flag can retroactively score every
	// other voter's accuracy against it.
	SaveFlagVote(ctx context.Context, v FlagVote) error
	// ListFlagVotes returns every voter's current verdict on one flag,
	// oldest first — the raw material retroactive voter-accuracy scoring
	// reads once the viewer's own vote is among the rows.
	ListFlagVotes(ctx context.Context, postID, labeler, namespace, value string) ([]FlagVote, error)
	// ListFlagVotesForPost returns every vote on one post across all
	// flags, oldest first — ticket 09's read-time vote-to-row join reads
	// this once per tally and dedupes voters per (namespace, value) in
	// the module.
	ListFlagVotesForPost(ctx context.Context, postID string) ([]FlagVote, error)

	// --- Label suppressions (moderation-ux ticket 12) ---

	// SaveLabelSuppression records the viewer's local "this applied
	// verdict stops acting on my feeds" verdict; DeleteLabelSuppression
	// re-enables (deleting an absent row is not an error). Protected
	// local state, never published.
	SaveLabelSuppression(ctx context.Context, s LabelSuppression) error
	DeleteLabelSuppression(ctx context.Context, postID, namespace, value string) error
	// ListLabelSuppressionsForPost returns one post's standing
	// suppressions; the feed-effect gate reads it per FeedEffects call.
	ListLabelSuppressionsForPost(ctx context.Context, postID string) ([]LabelSuppression, error)
	// ListLabelSuppressions returns the standing suppressions, newest
	// first, bounded by the caller — the hidden log's decision surface.
	ListLabelSuppressions(ctx context.Context, limit int64) ([]LabelSuppression, error)

	// --- Label retraction (moderation-ux ticket 13) ---

	// SaveRetractedLabel records one kind:5 retraction by the label
	// event it names; IsLabelRetracted answers whether a delivered
	// event id was already retracted (the resurrect guard); the
	// Delete*ByEvent ops remove the retracted row from its store while
	// the raw event stays. Clearing an absent row is not an error.
	SaveRetractedLabel(ctx context.Context, eventID, labeler string, retractedAt int64) error
	IsLabelRetracted(ctx context.Context, eventID string) (bool, error)
	DeletePostLabelByEvent(ctx context.Context, eventID, labeler string) (int64, error)
	DeleteMediaLabelByEvent(ctx context.Context, eventID, labeler string) (int64, error)
	DeletePersonLabelByEvent(ctx context.Context, eventID, labeler string) (int64, error)

	// CoFlagStats returns one labeler pair's co-flagging history: the
	// posts both flagged and the posts where their values conflicted —
	// the independence discount's raw material (moderation-ux ticket
	// 15).
	CoFlagStats(ctx context.Context, labelerA, labelerB string) (coRated, conflicts int, err error)

	// --- Person-flag votes (moderation-ux ticket 03) ---

	// SavePersonFlagVote upserts one voter's current verdict on one original
	// kind:1985 person-label event. Latest-per-(flag, voter) with the same
	// stale-replay guard as every other replaceable verdict.
	SavePersonFlagVote(ctx context.Context, v PersonFlagVote) error
	// ListPersonFlagVotes returns one voter's current verdict on one
	// person-label event, oldest first. The inbox uses it for this viewer's
	// own standing; voter-accuracy scoring is a post-flag concept.
	ListPersonFlagVotes(ctx context.Context, labelEventID, labeler, namespace, value string) ([]PersonFlagVote, error)

	// ListAllPersonLabels returns every held person label, newest first,
	// bounded by limit. The flag inbox's one cross-subject read; trust
	// weighting and vote state are module concerns.
	ListAllPersonLabels(ctx context.Context, limit int64) ([]PersonLabel, error)

	// --- By-flagger label reads (moderation-ux ticket 06) ---

	// ListAllPostLabels returns every held post label, newest first,
	// unbounded — the flagger roster's one whole-corpus read. The roster
	// groups it by labeler and per-post tallies a bounded prefix; the
	// cost class is postLabelsBatch's, not the per-post rehydration the
	// fame6 report taught to never repeat.
	ListAllPostLabels(ctx context.Context) ([]PostLabel, error)
	// ListPostLabelsByLabeler returns every held post label by one
	// labeler, newest first — the flagger detail view's post half. The
	// labeler index exists (idx_post_labels_labeler).
	ListPostLabelsByLabeler(ctx context.Context, labelerPubkey string) ([]PostLabel, error)
	// ListPersonLabelsByLabeler returns every held person label by one
	// labeler, newest first — the flagger detail view's person half.
	ListPersonLabelsByLabeler(ctx context.Context, labelerPubkey string) ([]PersonLabel, error)
	// ListMediaLabelsByLabeler returns every held media label by one
	// labeler, newest first — the flagger detail view's media half.
	ListMediaLabelsByLabeler(ctx context.Context, labelerPubkey string) ([]MediaLabel, error)
	// ListOwnFlagVotesByLabeler returns this viewer's current verdicts on
	// every held post flag by one labeler, oldest first — the detail
	// view's "did I accept their flagging" column, one query instead of
	// one per flag. Rows are latest-per-(flag, voter) upserts, so one
	// row per flag is the norm; a legacy double row reads oldest-first
	// and the caller takes the last.
	ListOwnFlagVotesByLabeler(ctx context.Context, voterPubkey, labelerPubkey string) ([]FlagVote, error)
	// ListOwnPersonFlagVotesByLabeler is ListOwnFlagVotesByLabeler's
	// person-targeted sibling, anchored on the original label event id.
	ListOwnPersonFlagVotesByLabeler(ctx context.Context, voterPubkey, labelerPubkey string) ([]PersonFlagVote, error)

	// --- Static embeddings (tag-suggestion ticket 01) ---

	// SaveEmbedding records noteID's embedding vector, replacing any
	// earlier one (a re-embedded note must not accumulate rows).
	// Derived data, local-only: written by the embedder, never by the
	// network, and dead with the note. Fails when the note is absent
	// (the FK): an embedding for a ghost is a corrupt corpus.
	SaveEmbedding(ctx context.Context, noteID string, vector []float32) error
	// EmbeddingsForSuggest returns the KNN corpus: every held note of
	// the corpus kind with an embedding, newest first, tags included —
	// the raw material the suggest op similarity-weights. Same scope
	// as every other corpus read: kind-filtered, discovery excluded.
	// Limit bounds the scan; the ranker's K is the caller's business.
	EmbeddingsForSuggest(ctx context.Context, kind int, limit int) ([]NoteEmbedding, error)
	// NotesNeedingEmbedding returns held notes of the corpus kind with
	// no embedding row yet, newest first, content included so the
	// backfiller computes without a second read per row — the on-
	// demand half of ticket 01 §3: a corpus stored before the model
	// artifact arrived joins incrementally rather than never.
	NotesNeedingEmbedding(ctx context.Context, kind int, limit int) ([]NoteToEmbed, error)
}

// NoteToEmbed is one row of the backfill read (tag-suggestion ticket
// 01): a held note with no embedding yet and its content — enough to
// compute and store the vector without another read.
type NoteToEmbed struct {
	NoteID  string
	Content string
}

// NoteEmbedding is one row of the KNN corpus (tag-suggestion ticket
// 01): a note, its embedding vector, and its tags — enough for the
// suggest op to similarity-rank and frequency-count without another
// read.
type NoteEmbedding struct {
	NoteID string
	Vector []float32
	Tags   []string
}

// TagCount is one row of the tag census (ui-rework ticket 10): a flat
// tag and how many notes of the queried kind carry it. Blocked marks
// the personal tag-block verdict (wayfinder ticket 03) so the census's
// consumers (the rail, the tag browser, search) can exclude or
// strike through the row — the verdict itself lives in the blocked
// list, this is only its read-side shadow.
type TagCount struct {
	Tag     string `json:"tag"`
	Count   int    `json:"count"`
	Blocked bool   `json:"blocked"`
	// Members is present on accepted-group aggregate rows. Tag remains the
	// exact row key (lexical first member, not preferred display spelling).
	Members    []string `json:"members,omitempty"`
	DisplayTag string   `json:"displayTag,omitempty"`
}

// ObjectRef names one object: a link object ("url", the normalized URL)
// or a media object ("sha256", the attachment's hex SHA256). The kinds
// are the census's wire vocabulary and the blocked-objects table's check
// constraint; nothing else may join them.
type ObjectRef struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// Valid reports whether the ref names a known object kind with a
// non-empty value.
func (o ObjectRef) Valid() bool {
	return (o.Kind == "url" || o.Kind == "sha256") && o.Value != ""
}

// ObjectCount is one census row: the object, its kind, and how many
// held posts carry it inside the read's window. Blocked marks the row
// the user's own object-block verdict shadows — the same read-side
// shadow TagCount.Blocked carries, so every consumer strikes from one
// read.
type ObjectCount struct {
	Ref     ObjectRef `json:"ref"`
	Count   int       `json:"count"`
	Blocked bool      `json:"blocked"`
}

// BlockedObject is one device-local object verdict, most recently
// blocked first in list reads.
type BlockedObject struct {
	Ref       ObjectRef `json:"ref"`
	BlockedAt int64     `json:"blockedAt"`
}

// URLLabel is one labeler's current kind:1985 label on one link object
// (the objects feature) — the media label's shape with the normalized
// URL standing where the attachment hash stands.
type URLLabel struct {
	URL           string `json:"url"`
	LabelerPubkey string `json:"labelerPubkey"`
	Namespace     string `json:"namespace"`
	Value         string `json:"value"`
	Reason        string `json:"reason"`
	CreatedAt     int64  `json:"createdAt"`
	EventID       string `json:"eventId,omitempty"`
}

// URLPreview is one cached OpenGraph read for a link object (the
// objects feature): the preview module's cache row, cache policy never
// network content — Failed is the negative cache so a hostile or dead
// origin costs one fetch per TTL window, not one per render.
type URLPreview struct {
	URL         string `json:"url"`
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	ImageURL    string `json:"imageUrl,omitempty"`
	Failed      bool   `json:"failed"`
	FetchedAt   int64  `json:"fetchedAt"`
}

// PreviewRepository is the preview module's cache seam. Optional on
// lightweight stores: an engine without it renders link objects as the
// bare URL, never an error.
type PreviewRepository interface {
	// GetURLPreviews returns the cached rows for the requested URLs.
	// Missing URLs are absent from the result, not zero-valued.
	GetURLPreviews(ctx context.Context, urls []string) ([]URLPreview, error)
	// SaveURLPreview upserts one row; the store applies the LRU cap.
	SaveURLPreview(ctx context.Context, p URLPreview) error
}

// CheckVote is one voter's current verdict on whether one attached
// wiki article belongs to one post (ADR 0034; community notes, the
// other original check target, were retired — ticket 11). CheckAuthor
// is the article's author, Attacher and DTag complete the
// coordinates. The vote answers exactly one question — does this
// check belong here? — and never has any post-level effect: flags
// stay the one post-moderation concept.
// PersonFlagVote is one voter's current agree/disagree verdict on one
// original person-label event. Anchored by that event id — never a post id.
type PersonFlagVote struct {
	LabelEventID  string `json:"labelEventId"`
	LabelerPubkey string `json:"labelerPubkey"`
	Namespace     string `json:"namespace"`
	Value         string `json:"value"`
	VoterPubkey   string `json:"voterPubkey"`
	Agree         bool   `json:"agree"`
	CreatedAt     int64  `json:"createdAt"`
}

// FlagVote is one voter's current verdict (kind:8825) on one flag one
// post — flag identified by (post, labeler, namespace, value)
// (subjective-logic ticket 14). Latest-per-(flag, voter): re-vote
// replaces, a stale replay of an older one is ignored.
// LabelSuppression is one suppressed (post, namespace, value) verdict:
// the show-anyaway disagree's local consequence (moderation-ux ticket
// 12). Never published; the tally still renders, only the acting
// effects are gated off for this viewer.
type LabelSuppression struct {
	PostID       string `json:"postId"`
	Namespace    string `json:"namespace"`
	Value        string `json:"value"`
	SuppressedAt int64  `json:"suppressedAt"`
}

type FlagVote struct {
	PostID        string `json:"postId"`
	LabelerPubkey string `json:"labelerPubkey"`
	Namespace     string `json:"namespace"`
	Value         string `json:"value"`
	VoterPubkey   string `json:"voterPubkey"`
	Agree         bool   `json:"agree"`
	CreatedAt     int64  `json:"createdAt"`
}

type CheckVote struct {
	PostID      string `json:"postId"`
	VoterPubkey string `json:"voterPubkey"`
	// Target is always "attachment" (kept rather than collapsed — see
	// community.checkTargetAttachment's doc comment).
	Target      string `json:"target"`
	CheckAuthor string `json:"checkAuthor"`
	// Attacher and DTag carry the attachment coordinates; empty on a
	// note vote.
	Attacher  string `json:"attacher"`
	DTag      string `json:"dTag"`
	Agree     bool   `json:"agree"`
	CreatedAt int64  `json:"createdAt"`
}

// PostLabel is one labeler's current kind:1985 NIP-32 label on one post
// (ticket 14): a namespace (ugc warning / annotation neutral /
// appreciation positive — the severity, per ADR 0022 as amended) plus an
// open-vocabulary value (unknown values under a known namespace are
// valid, ADR 0010's accept-and-normalise posture). Filter-only by
// design: a label never deletes or removes anything, anywhere.
type PostLabel struct {
	PostID        string `json:"postId"`
	LabelerPubkey string `json:"labelerPubkey"`
	// Namespace is "ugc", "annotation", or "appreciation".
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	Reason    string `json:"reason"`
	// CreatedAt is unix seconds.
	CreatedAt int64 `json:"createdAt"`
	// EventID is the source kind:1985 event — the anchor a kind:5
	// retraction names (moderation-ux ticket 13). Empty only for rows
	// stored before the column existed; the app has never shipped.
	EventID string `json:"eventId"`
}

// AnnotationTagCount is one applied tag's census row: the tag name
// behind an annotation:tag/<name> label and the number of distinct
// held posts carrying it.
type AnnotationTagCount struct {
	Tag   string
	Count int
}

// PersonLabel is one labeler's current kind:1985 NIP-32 label on one
// person (block-and-report ticket 02): a profile label, the p-tag
// target form. Same namespace/value semantics as PostLabel — the
// labelled thing differs, not the judgement vocabulary. Filter-only by
// design, like every label: a person label surfaces, it never gates.
type PersonLabel struct {
	// SubjectPubkey is the labelled person.
	SubjectPubkey string `json:"subjectPubkey"`
	LabelerPubkey string `json:"labelerPubkey"`
	// Namespace is "ugc", "annotation", or "appreciation".
	Namespace string `json:"namespace"`
	Value     string `json:"value"`
	Reason    string `json:"reason"`
	// CreatedAt is unix seconds.
	CreatedAt int64 `json:"createdAt"`
	// EventID is the original kind:1985 event. Person votes anchor it.
	// Empty only for a legacy row not yet re-ingested.
	EventID string `json:"eventId"`
}

// MediaLabel is one labeler's current kind:1985 label on one content-addressed
// attachment. The target is NIP-92 imeta's x hash, independent of note or author.
type MediaLabel struct {
	SHA256        string `json:"sha256"`
	LabelerPubkey string `json:"labelerPubkey"`
	Namespace     string `json:"namespace"`
	Value         string `json:"value"`
	Reason        string `json:"reason"`
	CreatedAt     int64  `json:"createdAt"`
	// EventID is the source kind:1985 event — the kind:5 retraction
	// anchor (moderation-ux ticket 13).
	EventID string `json:"eventId"`
}

// ContributionAdoption is one current judgment in a group where the local
// contributor has made the same judgment. Kind is post, person, or media.
// The daily impact digest groups exact kind/target/namespace/value matches;
// WikiRepository uses the same shape with Kind wiki and Value endorse.
type ContributionAdoption struct {
	Kind          string
	TargetID      string
	Namespace     string
	Value         string
	LabelerPubkey string
}

// WoTRepository persists Web-of-Trust evidence.
//
// Separation of concerns:
//   - Self vector  (t): the local user's own direct testimony.
//   - Peer matrix (M): gossip testimony received from the network.
//   - Computed scores are never stored; the opinion is derived at
//     runtime (ADR 0039: evidence counts (r, w) are the unit of
//     storage, the projected probability is a read).
type WoTRepository interface {
	// --- Self vector ---

	// SaveSelfRating upserts the local user's evidence for targetID under
	// tag, stamped at `at` — the moment ticket 08's forgetting decays the
	// cell from. The caller's clock is the authority, never SQL-server
	// time: fake-clock tests and the hyfsim keep stamps and decayed reads
	// in one timeline only because both read the module clock.
	SaveSelfRating(ctx context.Context, tag, targetID string, ev wot.Evidence, at time.Time) error
	// DeleteSelfRating removes the local user's evidence for targetID under tag.
	DeleteSelfRating(ctx context.Context, tag, targetID string) error
	// LoadSelfVector loads the full self vector: tag → targetID → evidence
	// (raw, as last written — the display paths and snapshots that show
	// what was stored, not a decayed view).
	LoadSelfVector(ctx context.Context) (map[string]map[string]wot.Evidence, error)
	// LoadSelfVectorStamped loads the same cells with their write stamps —
	// wot.Rehydrate cannot rebuild an engine without them, or every
	// restart would reset ticket 08's aging to zero.
	LoadSelfVectorStamped(ctx context.Context) ([]wot.StampedEvidence, error)

	// --- Peer matrix ---

	// SavePeerCells upserts one sender's gossip cells atomically
	// (trust-share-slices): last_seen is adopted unconditionally, r/w/
	// stamp move only on the arbitration rule the SQL upsert encodes —
	// the same rule wot.MergePeerCells applies in memory.
	SavePeerCells(ctx context.Context, senderID string, cells []wot.PeerCell) error
	// DeletePeerRating removes a single peer rating.
	DeletePeerRating(ctx context.Context, senderID, tag, targetID string) error
	// LoadPeerCells loads every stored gossip cell — sender, stamps and
	// last-seen intact — the cold path's exact input.
	LoadPeerCells(ctx context.Context) ([]wot.PeerCell, error)
	// LoadPeerRoster is the stale sweep's one-row-per-sender view: the
	// newest stamp each sender ever reported. Roster-sized, never a
	// whole-matrix read per sweep.
	LoadPeerRoster(ctx context.Context) (map[string]time.Time, error)
	// TrustEpoch is the shared-trust-cache's staleness probe: the
	// newest materialization stamp across wot_self and wot_peers. One
	// scalar read; a value different from the cache's epoch means a
	// trust write landed since the engine was rehydrated, and the next
	// read must rebuild it.
	TrustEpoch(ctx context.Context) (int64, error)
}

// RelayConfig is one stored relay row. Ticket 34 made every row a pin;
// lvp-finishing ticket 02 adds the user_disabled flag so a fallback or
// discovered relay the user turned off is itself a row — otherwise a
// disable could not survive a restart (the store is the only state that
// does). A row with UserDisabled set and no live pin is a disabled
// relay, not a pin.
type RelayConfig struct {
	URL string
	// RelayType is the user's classification (inbox/outbox/general),
	// mirroring network.RelayType's integer values on the wire.
	RelayType network.RelayType
	// UserDisabled is the persisted "off" switch (lvp-finishing ticket
	// 02): a disabled relay is excluded from the pump's fallback union,
	// from discovered-set adoption, and from every publish plan.
	UserDisabled bool
}

// RelayRepository persists pinned relays so manual configuration survives
// a restart. Write-through target for the relay module's add/remove/set_type.
type RelayRepository interface {
	// Upsert saves or updates the pinned relay for relay.URL (set_type is
	// the same upsert with a new RelayType).
	Upsert(ctx context.Context, relay RelayConfig) error
	// Delete removes the pin for url. A no-op if absent — removing a relay
	// the engine never pinned is not an error.
	Delete(ctx context.Context, url string) error
	// List returns every pinned relay, URL-ordered for determinism.
	List(ctx context.Context) ([]RelayConfig, error)
	// SetDisabled persists the user's enable/disable verdict for url.
	// Disabling an unpinned relay inserts a row (that is the whole
	// point: the verdict must outlive the process); enabling removes
	// the flag, leaving any pin intact.
	SetDisabled(ctx context.Context, url string, disabled bool) error
	// ListAll returns every stored relay row, pins and disabled
	// verdicts both, URL-ordered — the relay module's three-source
	// provenance list reads this plus the view's pinned set plus the
	// bootstrap defaults.
	ListAll(ctx context.Context) ([]RelayConfig, error)
}

// FollowRepository persists follow edges (ticket 25): one-way public
// declarations of interest, the sole relationship concept in the client. The unit of change is a follower's whole list —
// kind-3 is replaceable, so each edition carries the complete set — with
// a per-list version so a stale replay cannot resurrect removed edges.
type FollowRepository interface {
	// ReplaceAll installs followed as follower's complete follow list as
	// of updatedAt, discarding any edge the new edition drops. A stale
	// edition (updatedAt older than the stored one) is rejected, not
	// silently applied.
	ReplaceAll(ctx context.Context, follower string, followed []string, updatedAt int64) error
	// List returns who follower follows, sorted for determinism.
	List(ctx context.Context, follower string) ([]string, error)
	// KnownFollowers returns every follower with at least one stored
	// edge — the boot-time seed set for the live graph.
	KnownFollowers(ctx context.Context) ([]string, error)
	// ListFollowers returns the pubkeys that follow the given node,
	// sorted for determinism — the consented audience for trust-share
	// gossip (ADR 0028): a follower opted into the node's judgment the
	// same way it opted into the node's posts.
	ListFollowers(ctx context.Context, followed string) ([]string, error)
	// Version is the highest updated_at ever stored for follower's list
	// (0 when none). The "have I seen this kind-3 edition before" check.
	Version(ctx context.Context, follower string) (int64, error)
}

// RelayListRole is one advertised relay's role in a pubkey's NIP-65
// list: read=inbox, write=outbox, no marker=both.
type RelayListRole string

const (
	RelayListRoleInbox  RelayListRole = "inbox"
	RelayListRoleOutbox RelayListRole = "outbox"
	RelayListRoleBoth   RelayListRole = "both"
)

// AdvertisedRelay is one row of a pubkey's advertised relay list.
type AdvertisedRelay struct {
	// RelayID is the normalized relay URL (NIP-65 tags carry URLs).
	RelayID string
	// Role is the advertised role (inbox/outbox/both per NIP-65).
	Role RelayListRole
}

// RelayListHoldersRow is the network map's relay-side read: one
// pubkey and the role that pubkey gave the relay.
type RelayListHoldersRow struct {
	Pubkey string
	Role   RelayListRole
}

// NodeRelayListRepository persists peers' advertised NIP-65 relay
// lists (network-map-v2 ticket 01). The unit of change is a pubkey's
// whole list — kind 10002 is replaceable, so each edition carries
// the complete set — with the follow_lists version-anchor shape so a
// stale replay cannot resurrect a relay an emptying edition removed.
type NodeRelayListRepository interface {
	// ReplaceAll installs relays as pubkey's complete advertised list
	// as of updatedAt, discarding any relay the new edition drops. A
	// stale edition (updatedAt older than the stored one) is rejected.
	ReplaceAll(ctx context.Context, pubkey string, relays []AdvertisedRelay, updatedAt int64) error
	// List returns pubkey's advertised relays, sorted by relay id.
	List(ctx context.Context, pubkey string) ([]AdvertisedRelay, error)
	// ListAll returns every stored row (pubkey, relay, role) — the
	// Provision seed set for the live view, sorted for determinism.
	ListAll(ctx context.Context) ([]struct {
		Pubkey string
		Relay  AdvertisedRelay
	}, error)
	// Holders returns every pubkey advertising relayID, with the role
	// each gave it — the network map's relay-node membership.
	Holders(ctx context.Context, relayID string) ([]RelayListHoldersRow, error)
	// ListVersion returns the edition stamp, in unix seconds, of the
	// newest list ever stored for pubkey — the version anchor, so an
	// emptied list reports when it was emptied rather than 0. It is how
	// a caller measures the AGE of what it knows: List says which relays,
	// this says how long ago we were told. 0 means nothing was ever
	// stored, which is a different answer from "stored at the epoch".
	ListVersion(ctx context.Context, pubkey string) (int64, error)
}

// DM is one stored direct message (ticket 31 phase 2, ADR 0025):
// append-only, idempotent by the rumor's content-derived id. Author is
// the sending identity; Peer is the other party from this node's point
// of view, so both directions of a conversation share one Peer value.
type DM struct {
	ID string `json:"id"`
	// Author is the message's authenticated sender (the seal's pubkey).
	Author string `json:"author"`
	// Peer is the conversation partner: the recipient for a row this
	// node authored, the author for an ingested one.
	Peer string `json:"peer"`
	// Content is the decrypted rumor content.
	Content string `json:"content"`
	// CreatedAt is unix seconds, from the rumor.
	CreatedAt int64 `json:"createdAt"`
}

// DMRepository persists direct messages. One table, no thread/conversation
// entity — a conversation is derived (latest-per-peer), per ADR 0025's
// client-derived rule. This is deliberately append-only: no update, no
// delete.
type DMRepository interface {
	// Save appends one message. Idempotent by the rumor's content-derived
	// id — the same message arriving twice stores one row, never an error.
	Save(ctx context.Context, m DM) error
	// History returns every message with one peer, oldest first.
	History(ctx context.Context, peer string) ([]DM, error)
	// Conversations returns the latest message of every conversation,
	// most recent first — the derived thread list.
	Conversations(ctx context.Context) ([]DM, error)
}

// MuteRepository is the personal mute set (block-and-report ticket
// 01): the local-authoritative hide-this-person list. A mute is this
// device's reading choice — nothing is published about the muted
// person to them (moderation-ux ticket 08 removed the kind:10000 wire
// mirror entirely: the owner's "we should not publish mutes"), held
// notes are never deleted, and the shared feed reads exclude the
// muted author in Go (save-gate in notes/dm, filter after list in the
// feed queries; ListByAuthor stays unfiltered — the profile of a
// deliberately-opened author must render, the unmute lives there).
// Mirror of the blocked-tags verdict shape, deliberately a separate
// table: a person verdict and a topic verdict are different acts with
// different rescue flows (a blocked tag has tombstones and a
// fetch-anyway exception; a mute has neither).
type MuteRepository interface {
	// Mute records the verdict. Idempotent. The caller (moderation's
	// mute op) refuses self-mute before ever reaching here.
	Mute(ctx context.Context, pubkey string) error
	// Unmute removes the verdict.
	Unmute(ctx context.Context, pubkey string) error
	// ListMuted returns every muted pubkey, most recently muted first.
	ListMuted(ctx context.Context) ([]string, error)
	// IsMuted reports whether pubkey is muted.
	IsMuted(ctx context.Context, pubkey string) (bool, error)
}

// FlaggerExclusion is one scope of the local-only "this flagger's
// moderation influence stops here" verdict (moderation-ux ticket 05).
// Tag is the scope: ” is everywhere, any other value is one topical
// domain — the same string the domain leg's flag:tag/<tag> axis keys
// on. Never published: the mute-list kind:10000 reversal's sibling.
type FlaggerExclusion struct {
	LabelerPubkey string `json:"labelerPubkey"`
	Tag           string `json:"tag"`
	ExcludedAt    int64  `json:"excludedAt"`
}

// FlaggerExclusionRepository is the flagger-influence gate's storage
// (moderation-ux ticket 05): the local-authoritative set of scopes
// where a labeler's labels weigh zero. Local-only by decision —
// nothing is published about an exclusion, and a restored device
// starts re-enabled (the owner's trade, recorded in the ticket).
type FlaggerExclusionRepository interface {
	// Exclude records the scope. Idempotent.
	Exclude(ctx context.Context, labeler, tag string) error
	// Unexclude removes one scope; removing an absent scope is a no-op —
	// the resulting set is the set the user asked for either way.
	Unexclude(ctx context.Context, labeler, tag string) error
	// ListExclusions returns every held scope, ordered by labeler then
	// tag — one read per weighting pass (the gate loads the set once,
	// like the WoT engine's rehydration).
	ListExclusions(ctx context.Context) ([]FlaggerExclusion, error)
	// ListExclusionsForLabeler returns one labeler's scopes, tag-ordered.
	ListExclusionsForLabeler(ctx context.Context, labeler string) ([]FlaggerExclusion, error)
}

// VouchList is one author's replaceable vouch edition
// (moderation-standing tickets 04/05): the pubkeys they vouch for.
type VouchList struct {
	Author    string `json:"author"`
	Pubkeys   string `json:"pubkeys"` // JSON array of hex pubkeys
	UpdatedAt int64  `json:"updatedAt"`
}

// VouchListRepository is the vouch layer's storage: one row per author,
// the new edition replacing the old one wholesale. Only the SELF row
// feeds this viewer's policy read; foreign rows are stored for wire
// completeness but gate nothing.
type VouchListRepository interface {
	// UpsertVouchList stores one edition, replaceable semantics.
	UpsertVouchList(ctx context.Context, author string, pubkeys []string, updatedAt int64) error
	// GetVouchList returns one author's edition; ErrNotFound when absent.
	GetVouchList(ctx context.Context, author string) (VouchList, error)
}

// SettingsRepository is the kv store for one-time flags and small
// host-side values (composition-root concerns, not module state).
type SettingsRepository interface {
	// Get returns the value stored at key. ErrNotFound when absent.
	Get(ctx context.Context, key string) (string, error)
	// Save upserts key = value.
	Save(ctx context.Context, key, value string) error
}

// StoredNotification is one persisted user-facing notification
// (lvp-finishing ticket 01): what the notification center lists. Payload
// is the module's JSON-encoded notification payload, kept verbatim so
// the center renders whatever the emitting module chose to send.
type StoredNotification struct {
	ID        string `json:"id"`
	Module    string `json:"module"`
	Type      string `json:"type"`
	ForPubkey string `json:"forPubkey"`
	Payload   string `json:"payload"`
	CreatedAt int64  `json:"createdAt"`
	// ReadAt is unix seconds, zero when unread.
	ReadAt int64 `json:"readAt"`
}

// NotificationRepository persists the notification center's list. The
// storing happens in the host's notifier wrapper (one place, every
// module covered); this is the read/mark side the notification module
// and the badge count sit on.
type NotificationRepository interface {
	// Save appends one notification. Idempotent by content-derived id —
	// the same notification computed twice stores one row — and reports
	// whether THIS call stored it fresh, so a storing-notifier wrapper
	// can forward only first sightings onto a live push stream.
	Save(ctx context.Context, n StoredNotification) (bool, error)
	// List returns notifications for one recipient, newest first.
	// UnreadOnly narrows to the badge's denominator source.
	List(ctx context.Context, forPubkey string, unreadOnly bool, limit int) ([]StoredNotification, error)
	// UnreadCount is the badge count.
	UnreadCount(ctx context.Context, forPubkey string) (int, error)
	// MarkRead stamps read_at on the given ids (or every unread row for
	// the recipient when ids is nil).
	MarkRead(ctx context.Context, forPubkey string, ids []string) error
	// ImpactDigestSnapshot returns contribution key -> last-notified trusted
	// adopter count for one local identity. It is private node-local state.
	ImpactDigestSnapshot(ctx context.Context, forPubkey string) (map[string]int, error)
	// SaveImpactDigestSnapshot upserts the last-notified count for one
	// contribution, so an unchanged daily recount stays silent.
	SaveImpactDigestSnapshot(ctx context.Context, forPubkey, contributionKey string, count int) error
}

// PostReadRepository is the per-viewer read state the post feed filters
// on (ADR 0031): one idempotent row per note this user has actually
// read, written only by an explicit post.markRead impression report —
// never by feed delivery, which would poison the state on the FFI
// boot warm-up's own Limit:1 feed read. The table deliberately carries
// no FK to notes: attention history outlives the note, and relay
// backfill pruning must not erase the record that a pruned post was
// once read.
type PostReadRepository interface {
	// MarkRead records impressions, returning how many were new —
	// re-reporting an already-read note is an idempotent no-op, not a
	// second read. Unknown ids are accepted (no FK, by design).
	MarkRead(ctx context.Context, noteIDs []string) (int, error)
	// ReadSet answers which of the given note ids this user has already
	// read, the feed's pre-cap partition input. Empty in, empty out.
	ReadSet(ctx context.Context, noteIDs []string) (map[string]bool, error)
	// ActivitySinceRead is the resurfacing signal (ADR 0032): for every
	// read post that has comments newer than its read_at, how many and
	// when the newest landed. Runs as one join query — post_reads is
	// viewer-local (one user per store), so the join is legitimate;
	// returns only read posts with new comments, the shortlist input.
	// Do NOT "optimize" this into a per-id loop: the per-post since
	// thresholds differ, which is exactly why it is a join.
	ActivitySinceRead(ctx context.Context) ([]ReadActivity, error)
}

// ReadActivity is one read post's new discussion: how many comments
// arrived after the viewer last attended it, and the newest one's
// unix-seconds timestamp — the resurfacing rule's two inputs.
type ReadActivity struct {
	PostID        string `json:"postId"`
	NewComments   int    `json:"newComments"`
	LastCommentAt int64  `json:"lastCommentAt"`
}

// EngagementCount is one post's engagement tally on a single axis
// (comments, ratings, or reposts) — the raw material of ADR 0032's
// hot list, summed per post by the caller.
type EngagementCount struct {
	PostID string `json:"postId"`
	Count  int    `json:"count"`
}

// MediaBlob is one content-addressed media file this node holds (ticket
// 21): CIDv1/SHA2-256 identity, on-disk bytes at DataPath, and the one
// flag the whole eviction rule turns on — Pinned means keep (my uploads,
// precached-but-unconsumed feed media), cache means evictable under
// pressure, least-recently-accessed first.
type MediaBlob struct {
	CID      string
	SHA256   string
	DataPath string
	Size     int64
	Pinned   bool
	// LastAccess is unix seconds, bumped by every successful read: the
	// LRU clock behind ListEvictable's ordering.
	LastAccess int64
}

// MediaUploadState is the upload outbox row's lifecycle: pending (the
// background fan-out is running or queued), uploaded (the mirror took
// the bytes; URL carries the descriptor), failed (attempts exhausted or
// errored; LastError says why), canceled (the reader dropped it from
// the outbox UI — the local blob stays, only the mirror copy is
// abandoned).
type MediaUploadState string

const (
	MediaUploadPending  MediaUploadState = "pending"
	MediaUploadUploaded MediaUploadState = "uploaded"
	MediaUploadFailed   MediaUploadState = "failed"
	MediaUploadCanceled MediaUploadState = "canceled"
)

// MediaOutboxRow is one put's mirror fan-out, as the outbox UI reads it.
// The tags are the wire contract: the row crosses the engine's response
// JSON verbatim (no re-naming layer between repository and op payload),
// and the outbox screen and the e2e flows read these lowercase names.
type MediaOutboxRow struct {
	CID       string           `json:"cid"`
	SHA256    string           `json:"sha256"`
	State     MediaUploadState `json:"state"`
	URL       string           `json:"url,omitempty"`
	Attempts  int              `json:"attempts"`
	LastError string           `json:"lastError,omitempty"`
	CreatedAt int64            `json:"createdAt"`
	UpdatedAt int64            `json:"updatedAt"`
}

// MediaSizeStats is the store's footprint: everything held, and the
// pinned subset no budget may ever claim.
type MediaSizeStats struct {
	Total  int64
	Pinned int64
}

// MediaRepository is the media plane's index: one content-addressed
// store behind the media module. The blob's bytes live at DataPath on
// disk; rows here are the catalog the module resolves sources against
// and the bookkeeping its policy caps enforce.
type MediaRepository interface {
	// Put records a blob (or refreshes an existing row — a fetch racing
	// a background precache of the same attachment is a refresh, not a
	// conflict). Pin state is deliberately not overwritten: pinning
	// belongs to SetPinned and the precache lifecycle, never to whichever
	// put landed last.
	Put(ctx context.Context, b MediaBlob) error
	// Get resolves a blob by CID; ErrNotFound means this node does not
	// hold it (the module's cue to try its other sources).
	Get(ctx context.Context, cid string) (MediaBlob, error)
	// GetBySHA256 resolves by the imeta "x" tag's hash — the read path
	// holds the attachment, and attachments carry sha256, never a CID.
	GetBySHA256(ctx context.Context, sha256 string) (MediaBlob, error)
	// SetPinned flips a blob's pin flag. Pinning an unknown CID is a
	// no-op, not an error — the fetch paths re-put the row.
	SetPinned(ctx context.Context, cid string, pinned bool) error
	// Touch records an access for LRU purposes.
	Touch(ctx context.Context, cid string, at int64) error
	// ListPinned returns every pinned blob, least-recently-accessed first.
	ListPinned(ctx context.Context) ([]MediaBlob, error)
	// ListEvictable returns every cache (unpinned) blob, least-recently-
	// accessed first — the order the eviction walk follows.
	ListEvictable(ctx context.Context) ([]MediaBlob, error)
	// SizeStats reports total and pinned bytes held.
	SizeStats(ctx context.Context) (MediaSizeStats, error)
	// Delete drops a blob's row (the module removes the file too; the
	// row alone going away is what eviction reduces to here).
	Delete(ctx context.Context, cid string) error

	// --- Upload outbox (wasm-e2e ticket 02's store->respond reorder) ---

	// OutboxPut records a pending mirror upload for cid. The row is the
	// outbox UI's contract: created the moment the put's identity is
	// known, updated by the background fan-out.
	OutboxPut(ctx context.Context, cid, sha256 string, at int64) error
	// OutboxSetUploaded marks the upload landed; url is the descriptor's.
	OutboxSetUploaded(ctx context.Context, cid, url string, at int64) error
	// OutboxSetFailed records the attempt's failure; a later OutboxRetry
	// re-queues it.
	OutboxSetFailed(ctx context.Context, cid, lastError string, at int64) error
	// OutboxSetCanceled marks the row dropped by the reader. The local
	// blob is untouched — only the mirror copy is abandoned.
	OutboxSetCanceled(ctx context.Context, cid string, at int64) error
	// OutboxGet reads one row; ErrNotFound when the cid has no row (a
	// put whose mirror was never configured writes no row).
	OutboxGet(ctx context.Context, cid string) (MediaOutboxRow, error)
	// OutboxList returns rows newest-first, every state — the outbox
	// UI's listing (pending and failed rows are the actionable ones;
	// uploaded rows are history the UI may filter).
	OutboxList(ctx context.Context, limit int) ([]MediaOutboxRow, error)
	// OutboxCountPending reports how many uploads are in flight or
	// waiting — the badge the outbox UI shows without a full list.
	OutboxCountPending(ctx context.Context) (int, error)
}

// Rating is one rater's two-axis judgement of one post (ADR 0008): quality
// (unsigned — how well-made) is what person-trust derives from; agreement
// (signed — do I agree) is stored and shown but never aggregated into
// trust (ADR 0009 — agreement is never derived or propagated, not even
// one hop, not even locally).

// Rating sources (implicit-endorsement spec Q7). Every rating row carries
// one of these; the empty string means compass at the store boundary so
// pre-spec callers need no migration of their own call sites.
const (
	RatingSourceCompass  = "compass"
	RatingSourceRepost   = "repost"
	RatingSourceReaction = "reaction"
)

type Rating struct {
	PostID       string  `json:"postId"`
	RaterPubkey  string  `json:"raterPubkey"`
	AuthorPubkey string  `json:"authorPubkey"`
	Agreement    float64 `json:"agreement"` // signed, e.g. -1..+1
	Quality      float64 `json:"quality"`   // unsigned, e.g. 0..1
	// CreatedAt is unix seconds.
	CreatedAt int64 `json:"createdAt"`
	// Source is the signal's provenance (implicit-endorsement spec Q7):
	// "compass" (first-person rating), "repost" or "reaction" (derived
	// from kind:6/7 events). Empty is treated as compass by the store,
	// so pre-spec callers are unaffected.
	Source string `json:"source"`
	// SourceEventID is the wire event a derived row came from — what a
	// NIP-09 kind:5 deletion must reference to retract the signal
	// (spec Q6). Empty for compass rows.
	SourceEventID string `json:"sourceEventId"`
}

// RatingRepository persists individual ratings — the raw material
// person-trust is aggregated from. Computed trust itself is never stored
// here; that lives in WoTRepository's self vector.
type RatingRepository interface {
	// Save upserts rater's rating of a post (upsert by PostID+RaterPubkey
	// — a rater has at most one rating per post, revisable).
	Save(ctx context.Context, r Rating) error
	// Get returns rater's rating of a post. Returns ErrNotFound if absent.
	Get(ctx context.Context, postID, raterPubkey string) (Rating, error)
	// QualityHistoryForAuthorTag returns self's quality ratings of the
	// author's posts under tag, per row with commit times — ticket 08's
	// recompute sites decay each rating's mass from its own timestamp,
	// so the pooled average is no longer enough. Ordered oldest first.
	QualityHistoryForAuthorTag(ctx context.Context, rater, author, tag string) ([]QualityPoint, error)
	// MergedQualityHistoryForAuthor pools raw ratings across accepted tag
	// members with DISTINCT post ids, before (never after) trust calculation.
	MergedQualityHistoryForAuthor(ctx context.Context, rater, author string, tags []string) ([]QualityPoint, error)
	// SummaryForPosts returns the batched per-post compass aggregates the
	// feed needs (ticket 18): how many raters interacted, and the averages
	// over whatever ratings this node has actually seen. A post nobody has
	// rated is simply absent from the map — the caller treats a missing
	// key as "no ratings yet", not as a zero-valued post.
	SummaryForPosts(ctx context.Context, postIDs []string) (map[string]RatingSummary, error)
	// RatingsForPost returns the per-rater quality rows behind the
	// crowd summary — the inputs the viewer-specific
	// confidence-weighted projection folds in Go (subjective-logic
	// ticket 15). The post author's pubkey rides each row so the
	// fold can exclude self-ratings without a second lookup.
	RatingsForPost(ctx context.Context, postID string) ([]QualityRating, error)
	// RatingsForPosts is the page-batched half of RatingsForPost (the
	// sweep's performance M1, ticket 12): one grouped read for every
	// rated post on a page, keyed by post id. A post with no ratings
	// maps to no entry, the same "no ratings yet" reading
	// SummaryForPosts gives an absent summary.
	RatingsForPosts(ctx context.Context, postIDs []string) (map[string][]QualityRating, error)
	// ListByRater returns rater's own rating history, newest first
	// (lvp-finishing ticket 03): the reputation tab's and WoT history
	// screen's data source. person filters to one ratee; empty means all.
	ListByRater(ctx context.Context, rater, person string, limit int) ([]RatingHistoryItem, error)
	// AvgAgreementByAuthor averages rater's own explicit (compass)
	// agreement per rated author (network-map-v2 ticket 01): the
	// agreement axis the network map displays. ADR 0009's rule holds —
	// rater's own stated values only, never peers', and a display datum,
	// never an input to trust. Derived rows are excluded: a repost or
	// reaction carries the wire's implicit lean, not the rater's own
	// stated agreement.
	AvgAgreementByAuthor(ctx context.Context, rater string) (map[string]float64, error)
	// AvgAgreementByTagAuthor is the stance model's per-tag tier (ADR
	// 0033): rater's own average stated agreement per (tag, rated
	// author). Same privacy stance as AvgAgreementByAuthor — rater's
	// own stated values only — with one addition the ADR 0009
	// amendment carries: its only consumer is a private sort key for
	// the rater's own feed, so it is never rendered either.
	AvgAgreementByTagAuthor(ctx context.Context, rater string) (map[string]map[string]float64, error)

	// --- Implicit endorsement (spec Q6-Q9) ---

	// GetBySourceEvent returns the derived rating row whose wire event
	// carried it. ErrNotFound when no derived row came from that event.
	GetBySourceEvent(ctx context.Context, sourceEventID string) (Rating, error)
	// DeleteBySourceEvent retracts the derived row a NIP-09 deletion
	// pointed at; returns the number of rows removed (0 = nothing to
	// retract).
	DeleteBySourceEvent(ctx context.Context, sourceEventID string) (int64, error)
	// EndorserAlignmentForTag is mechanism A's material: for every post
	// carrying tag that both endorser and self have judged, the
	// endorser's lean, self's own quality and the endorser row's source —
	// one (prediction, truth) pair each, the source deciding the pair's
	// evidence mass.
	EndorserAlignmentForTag(ctx context.Context, endorser, self, tag string) ([]EndorserAlignment, error)
	// ListRatersOfPost returns every rater of a post except exclude —
	// mechanism A maintenance: when self's own rating of a post changes,
	// every co-rater who also judged it needs their derived trust
	// recomputed (all sources: a compass judgement is a full-mass
	// prediction pair since ticket 06).
	ListRatersOfPost(ctx context.Context, postID, exclude string) ([]string, error)
	// HotRated returns posts that gathered at least minCount ratings
	// since (unix seconds), hottest first, bounded by limit — the
	// ratings axis of ADR 0032's hot list. Derived rows (source
	// repost/reaction) count too: an endorsement is engagement whether
	// stated or implied.
	HotRated(ctx context.Context, since int64, minCount, limit int) ([]EngagementCount, error)

	// --- Co-rating facts (subjective-logic ticket 09's legs table) ---

	// RefreshCoRater rewrites the co-rating fact rows for (post, rater)
	// from the current ratings rows: Save calls it on every upsert, so a
	// re-rating flips the pair's conflict on that post without
	// double-counting the co-rating. Store-level, like Save itself —
	// the discipline that keeps the legs table materialized beside the
	// ratings, never stale.
	RefreshCoRater(ctx context.Context, postID, rater string) error
	// CoRatedStats returns, for every rater who has co-rated at least
	// one post with rater, the pair's (co-rating count, sign-conflict
	// count) — the legs the dependence discount (rater, rater), author
	// feedback (author, rater) and display flavor (self, rater) each
	// plug into ONE statistic. The dis() rate itself is derived in Go
	// (Laplace-smoothed sign-conflict rate, ticket 01), never stored.
	CoRatedStats(ctx context.Context, rater string) ([]CoRatingStat, error)
	// RebuildCoRatings drops and re-derives the whole legs table from
	// the ratings table — the one-shot repair path (backfill, drift),
	// proof the facts carry no information ratings don't.
	RebuildCoRatings(ctx context.Context) error

	// --- Tag aliases (shelf-mentions) ---

	// SaveAlias upserts one declarer's claim that the tag pair names the
	// same community (insert-or-refresh by canonical pair + declarer).
	// The pair MUST be passed in canonical (sorted) order: canonicalization
	// is the caller's job, so a reversed declaration is the same row.
	SaveAlias(ctx context.Context, a TagAlias) error
	// ListAliases returns every declaration touching tag (canonical pair
	// order means tag can be either side), most recently declared first,
	// each row still naming its declarer — trust weighting/discarding is
	// the caller's read-side computation, never a filter here.
	ListAliases(ctx context.Context, tag string) ([]TagAlias, error)

	// SaveAliasDeclaration inserts one immutable signed declaration. Replays
	// are no-ops; viewer-local state and raw withdrawal history live apart so
	// redelivery can never silently reverse an explicit local choice.
	SaveAliasDeclaration(ctx context.Context, a TagAlias) error
	AliasDeclaration(ctx context.Context, eventID string) (TagAlias, error)
	ListAliasDeclarations(ctx context.Context) ([]TagAlias, error)
	SetAliasPublication(ctx context.Context, eventID, status string) error
	SetAliasLocalState(ctx context.Context, eventID, state string) error
	ListAliasLocalStates(ctx context.Context) (map[string]TagAliasLocalState, error)
	SaveAliasWithdrawal(ctx context.Context, w TagAliasWithdrawal) error
	SetAliasWithdrawalPublication(ctx context.Context, eventID, status string) error
	ListAliasWithdrawals(ctx context.Context) ([]TagAliasWithdrawal, error)
	SetAliasDisplay(ctx context.Context, groupKey, replacement string) error
	ListAliasDisplays(ctx context.Context) (map[string]string, error)
}

const (
	AliasStatePending   = "pending"
	AliasStateAccepted  = "accepted"
	AliasStateDismissed = "dismissed"
	AliasStateRemoved   = "removed"
)

// TagAliasLocalState is the viewer's reversible treatment of one signed
// declaration. PreviousState makes removal/dismissal undo honest across replay.
type TagAliasLocalState struct {
	EventID       string `json:"eventId"`
	State         string `json:"localState"`
	PreviousState string `json:"previousState,omitempty"`
	UpdatedAt     int64  `json:"updatedAt"`
}

// TagAliasWithdrawal retains every valid same-signer kind-8805 withdrawal,
// including one arriving before its declaration. It is a signed historical
// record, never a request to delete the declaration.
type TagAliasWithdrawal struct {
	EventID           string `json:"eventId"`
	OriginalEventID   string `json:"originalEventId"`
	TagA              string `json:"tagA"`
	TagB              string `json:"tagB"`
	WithdrawerPubkey  string `json:"withdrawerPubkey"`
	CreatedAt         int64  `json:"createdAt"`
	PublicationStatus string `json:"publicationStatus"`
}

// TagAlias is one declarer's soft claim that two tags name the same
// community (#dune / #dune-herbert). TagA/TagB are stored in canonical
// (sorted) order so the pair is directionless; there is deliberately no
// status — unlike a tag dispute a declaration is never adjudicated,
// it is weighted by the reader's trust in DeclarerPubkey at read time.
type TagAlias struct {
	// EventID is the immutable signed kind-8804 identity. Legacy rows migrated
	// before event ids were retained have a stable legacy: identifier and can
	// still be read, but cannot be signed-withdrawn until redeclared.
	EventID           string `json:"eventId"`
	TagA              string `json:"tagA"`
	TagB              string `json:"tagB"`
	DeclarerPubkey    string `json:"declarerPubkey"`
	CreatedAt         int64  `json:"createdAt"`
	WithdrawnBy       string `json:"withdrawnBy,omitempty"`
	WithdrawnAt       int64  `json:"withdrawnAt,omitempty"`
	LocalState        string `json:"localState"`
	PreviousState     string `json:"previousState,omitempty"`
	PublicationStatus string `json:"publicationStatus"`
	// Read-side evidence for suggestion ranking; not persisted with the event.
	AliasingScore  float64            `json:"aliasingScore"`
	EndpointScores map[string]float64 `json:"endpointScores,omitempty"`
}

// EndorserAlignment is one doubly-judged post from
// EndorserAlignmentForAuthorTag: the endorser's lean (their derived-or-
// compass agreement, signed), self's own quality judgement of the same
// post, and the endorser row's source — one (prediction, truth) pair
// for the mechanism-A evidence, whose mass the source decides (ticket
// 06: compass = stated judgement, full unit; repost/reaction = cheap
// click, scrap mass).
type EndorserAlignment struct {
	EndorserAgreement float64 `json:"endorserAgreement"`
	SelfQuality       float64 `json:"selfQuality"`
	EndorserSource    string  `json:"endorserSource"`
	// EndorserCreatedAt and SelfCreatedAt are unix seconds of the two
	// underlying ratings-table rows: ticket 08's forgetting decays the
	// pair's mass from the newer of the two halves — the pair first
	// became true testimony when both judgements existed, but self's
	// verdict restamps the slice every own-rating recompute, which the
	// max naturally honours for free.
	EndorserCreatedAt int64 `json:"endorserCreatedAt"`
	SelfCreatedAt     int64 `json:"selfCreatedAt"`
}

// QualityPoint is one quality rating with its commit time — mechanism
// B's per-row history, fetched by QualityHistoryForAuthorTag so
// recompute sites can decay each unit of testimony individually
// (ticket 08); pooling into an average would erase the ages.
type QualityPoint struct {
	Quality   float64 `json:"quality"`
	CreatedAt int64   `json:"createdAt"`
}

// CoRatingStat is one partner's row of the legs table read: the pair
// (rater from the query, Partner) has co-rated CoRated posts, with
// Conflicts of those putting their latest agreement stances on
// strictly opposite sides of neutral. Counts only — smoothing and the
// co-rating floor live with the consumer (rating.disIndependence).
type CoRatingStat struct {
	Partner   string `json:"partner"`
	CoRated   int    `json:"coRated"`
	Conflicts int    `json:"conflicts"`
}

// RatingHistoryItem is one row of a rater's own history, joined with
// what the rating was about: a content excerpt and the post's tags,
// which the reputation tab and history screen render per row — the
// join lives in the query so one list read doesn't become N+1 module
// round-trips from the UI.
type RatingHistoryItem struct {
	Rating `json:",inline"`
	// Excerpt is the rated post's first 140 characters.
	Excerpt string `json:"excerpt"`
	// Tags is the rated post's tags, space-joined in query order.
	Tags []string `json:"tags"`
}

// RatingSummary is the per-post read-side aggregate of every rating this
// node knows about — what the compass UI shows alongside a post when the
// feed loads ("4 raters, avg quality 0.62, avg agreement +0.18"). Never
// aggregates anything from peers' self vectors: this is a summary of the
// raw ratings table, not derived trust.
type RatingSummary struct {
	NumRaters    int     `json:"numRaters"`
	AvgQuality   float64 `json:"avgQuality"`
	AvgAgreement float64 `json:"avgAgreement"`
}

// QualityRating is one rater's direct quality judgment on one post:
// the raw input the viewer-specific confidence-weighted projection
// (subjective-logic ticket 15) weights by the viewer's WoT confidence
// in that rater. Agreement rides along because the same row fetch
// serves stance-aware pool composition.
type QualityRating struct {
	PostID       string  `json:"postId"`
	RaterPubkey  string  `json:"raterPubkey"`
	AuthorPubkey string  `json:"authorPubkey"`
	Quality      float64 `json:"quality"`
	Agreement    float64 `json:"agreement"`
}

// Repost is one reposter's NIP-18 kind:6 repost of one post. One row per
// (post, reposter) pair — reposting twice does not create a second row,
// the first repost's event id and timestamp stay the pair's identity.
type Repost struct {
	PostID         string `json:"postId"`
	ReposterPubkey string `json:"reposterPubkey"`
	// RepostEventID is the id of the kind:6 event this row records. It is
	// what an unrepost (a NIP-09 kind:5 deletion) must reference, and what
	// a peer backfilling this node's reposts serves verbatim.
	RepostEventID string `json:"repostEventId"`
	// CreatedAt is unix seconds.
	CreatedAt int64 `json:"createdAt"`
}

// RepostRepository persists repost state. Counts and presence are what
// the post module needs to expose on its feed — no listing flow is
// spec'd anywhere, so none is exposed.
type RepostRepository interface {
	// Save upserts a repost (insert-or-ignore by PostID+ReposterPubkey —
	// reposting a post you already reposted is a no-op, not a new row).
	Save(ctx context.Context, r Repost) error
	// Get returns the repost row for (postID, reposter). Returns
	// ErrNotFound if absent — callers that want presence-as-a-bool should
	// use RepostedBy instead.
	Get(ctx context.Context, postID, reposter string) (Repost, error)
	// CountForPosts returns the number of distinct reposters per requested
	// post id. Post ids no one has reposted are absent from the map, not
	// zero-valued — a caller that wants to render "0 reposts" reads a
	// missing key the same way.
	CountForPosts(ctx context.Context, postIDs []string) (map[string]int, error)
	// RepostedBy returns which of the given posts reposter has reposted —
	// the caller's own "did I repost this" check rendered alongside the
	// count, batched across a whole feed like CountForPosts. Post ids not
	// reposted by reposter are absent from the result set.
	RepostedBy(ctx context.Context, postIDs []string, reposter string) (map[string]bool, error)
	// HotReposted returns posts that gathered at least minCount reposts
	// since (unix seconds), hottest first, bounded by limit — the
	// reposts axis of ADR 0032's hot list. One grouped query per feed
	// call, never a per-id loop.
	HotReposted(ctx context.Context, since int64, minCount, limit int) ([]EngagementCount, error)
	// ListByReposter returns one reposter's boost rows, newest first,
	// bounded by limit — the boosts surface's base page. The caller joins
	// the rows back to held notes and skips ids the store no longer
	// holds; the row itself is the act's record.
	ListByReposter(ctx context.Context, reposter string, limit int) ([]Repost, error)
	// ListByReposterBefore is the older-page half: rows strictly past
	// the (beforeCreated, beforePostID) cursor tuple, same order.
	ListByReposterBefore(ctx context.Context, reposter string, limit int, beforeCreated int64, beforePostID string) ([]Repost, error)
}

// DisputeStatus is where a tag-repair dispute stands.
type DisputeStatus string

const (
	DisputePending DisputeStatus = "pending"
	DisputeValid   DisputeStatus = "valid"
	DisputeInvalid DisputeStatus = "invalid"
)

// TagDispute is a claim that tag is irrelevant to a specific post
// (tag-repair, ADR 0008). Resolving one invalid is what costs the
// disputer trust in that tag.
type TagDispute struct {
	PostID         string        `json:"postId"`
	Tag            string        `json:"tag"`
	DisputerPubkey string        `json:"disputerPubkey"`
	Status         DisputeStatus `json:"status"`
	// CreatedAt is unix seconds.
	CreatedAt int64 `json:"createdAt"`
}

// DisputeRepository persists tag-repair disputes.
type DisputeRepository interface {
	// Save upserts a dispute (upsert by PostID+Tag+DisputerPubkey);
	// re-disputing refreshes CreatedAt but never resets an existing
	// resolution.
	Save(ctx context.Context, d TagDispute) error
	// Get returns one dispute. Returns ErrNotFound if absent.
	Get(ctx context.Context, postID, tag, disputerPubkey string) (TagDispute, error)
	// Resolve marks a pending dispute valid or invalid. Returns
	// ErrAlreadyResolved if the dispute is not currently pending.
	Resolve(ctx context.Context, postID, tag, disputerPubkey string, valid bool) error
	// List returns every dispute, most recently raised first.
	List(ctx context.Context) ([]TagDispute, error)
	// ListForPost returns one post's disputes, most recently raised
	// first — the read behind a post screen's tag-repair list.
	ListForPost(ctx context.Context, postID string) ([]TagDispute, error)
}

// WikiRevision is one immutable revision of a wiki article (ADR 0016: a
// non-replaceable kind, not NIP-33 — publishing a new revision never
// destroys the previous one, so an old revision remains fully readable and
// a fork can always resolve the specific revision it based itself on).
// DTag is the article's stable identifier across its author's own
// revisions; the pair (AuthorPubkey, DTag) is an article's identity, not
// this revision's ID. "Current" is deliberately not a field here — it is
// whatever ListRevisions' caller decides from the revisions it has.
type WikiRevision struct {
	ID           string   `json:"id"`
	DTag         string   `json:"dTag"`
	Title        string   `json:"title"`
	Content      string   `json:"content"`
	Tags         []string `json:"tags"`
	AuthorPubkey string   `json:"authorPubkey"`
	// CreatedAt is unix seconds.
	CreatedAt int64 `json:"createdAt"`
	// ForkOf is the revision ID this one was forked from, or "" if it
	// isn't a fork of anything.
	ForkOf string `json:"forkOf"`
	// RawEvent is the original signed nostr.Event, JSON-marshaled, exactly
	// as this node has it (self-authored right after signing, or as
	// received from whoever published it). It is what lets this revision
	// be served to a peer requesting it by id verbatim and
	// self-verifying (ticket 13) — a reconstruction from the other,
	// individually-persisted fields could never carry a valid signature.
	RawEvent []byte `json:"rawEvent"`
}

// WikiMergeRequest proposes that the article identified by
// (TargetAuthorPubkey, TargetDTag) adopt ProposedRevisionID — one of the
// proposer's own revisions, built on top of BaseRevisionID (the revision
// the proposer forked from) — as a new revision of its own. Accepting or
// rejecting a merge request is left to the target author out of band
// (e.g. by simply publishing ProposedRevisionID as their own next
// revision); nothing here enforces or tracks a response.
type WikiMergeRequest struct {
	ID                 string `json:"id"`
	TargetAuthorPubkey string `json:"targetAuthorPubkey"`
	TargetDTag         string `json:"targetDTag"`
	BaseRevisionID     string `json:"baseRevisionId"`
	ProposedRevisionID string `json:"proposedRevisionId"`
	Message            string `json:"message"`
	ProposerPubkey     string `json:"proposerPubkey"`
	// CreatedAt is unix seconds.
	CreatedAt int64 `json:"createdAt"`
}

// WikiRepository persists wiki article revisions and the merge requests
// proposed against them.
type WikiRepository interface {
	// SaveRevision inserts a revision. A revision's ID never changes once
	// assigned, so this is an insert-or-ignore, not an upsert — re-saving
	// an already-known revision (e.g. the author's own event echoed back
	// by the network) is a harmless no-op, never a silent overwrite.
	SaveRevision(ctx context.Context, r WikiRevision) error
	// GetRevision returns one revision by ID. Returns ErrNotFound if
	// absent — proves an old revision stays readable regardless of
	// whether newer ones exist for the same article.
	GetRevision(ctx context.Context, id string) (WikiRevision, error)
	// ListRevisions returns one newest-first page of revisions of the article
	// identified by (authorPubkey, dTag). Deriving "current" from these — by
	// CreatedAt, or by whatever other rule a client chooses — is deliberately
	// the caller's job, not this method's (ADR 0016).
	ListRevisions(ctx context.Context, authorPubkey, dTag string, limit, offset int32) ([]WikiRevision, error)
	// LatestRevision returns the article's newest revision this node
	// holds, ErrNotFound when it holds none — the feed-card marker's
	// revised-recency read (ADR 0034). Deliberately NOT a "current
	// version" claim: newest is a store fact; honored is ADR 0034's
	// resolveCurrent.
	LatestRevision(ctx context.Context, authorPubkey, dTag string) (WikiRevision, error)
	// ListByDTag returns one row per article published under dTag, any
	// author — each article's newest revision, newest article first. The
	// wikilink resolution read: a wikilink names only the target's d-tag
	// (no author), so the reader needs every locally-held article under
	// the tag, and a title LIKE cannot answer a link slug.
	ListByDTag(ctx context.Context, dTag string) ([]WikiRevision, error)
	// ListByTag returns every revision (of any article, any author)
	// carrying tag, most recently published first — the tag feed. Like
	// ListRevisions, this can return more than one revision of the same
	// article; reducing that to one "current" entry per article is left
	// to the caller.
	ListByTag(ctx context.Context, tag string) ([]WikiRevision, error)

	// SaveMergeRequest inserts a merge request (insert-or-ignore by ID,
	// same reasoning as SaveRevision).
	SaveMergeRequest(ctx context.Context, m WikiMergeRequest) error
	// GetMergeRequest returns one merge request by its event id. Returns
	// ErrNotFound if absent — respondMerge's keyed lookup (ticket 27).
	GetMergeRequest(ctx context.Context, id string) (WikiMergeRequest, error)
	// ListMergeRequests returns one page of merge requests targeting the
	// article identified by (targetAuthorPubkey, targetDTag), most recently
	// proposed first.
	ListMergeRequests(ctx context.Context, targetAuthorPubkey, targetDTag string, limit, offset int32) ([]WikiMergeRequest, error)

	// Search returns revisions whose title or body contains every
	// whitespace-separated term in query, deduped to the newest matching
	// revision per article and ordered by bm25 relevance, at most limit.
	// An empty query returns an empty slice, never an error — search is a
	// discovery convenience, not a lookup that can "miss".
	Search(ctx context.Context, query string, limit int32) ([]WikiRevision, error)
	// Trending returns one summary per article ever revised locally,
	// ordered most-trended first (highest WoTScore, then most recent), at
	// most limit. WoTScore is the summed quality of every rating this node
	// has seen on any note by the article's author — a WoT-aware activity
	// signal read straight off the raw ratings table, never trust-propagated
	// (the same raw-table rule ticket 18's compass feed applies). An article
	// nobody has rated scores 0 rather than dropping out.
	Trending(ctx context.Context, limit int32) ([]WikiArticleSummary, error)

	// SaveLibraryEntry marks the article (authorPubkey, dTag) as saved by the
	// local user at savedAt (unix seconds). Insert-or-ignore by the pair —
	// saving an already-saved article keeps its original savedAt, not a new
	// one.
	SaveLibraryEntry(ctx context.Context, authorPubkey, dTag string, savedAt int64) error
	// DeleteLibraryEntry un-saves the article. No-ops if it was never saved.
	DeleteLibraryEntry(ctx context.Context, authorPubkey, dTag string) error
	// ListLibrarySaved returns every entry the local user has saved, most
	// recently saved first, each carrying the article's latest revision when
	// this node has one (Revision nil when it does not — a saved article the
	// node hasn't fetched yet still lists).
	ListLibrarySaved(ctx context.Context) ([]WikiLibraryEntry, error)
	// ListLibraryAuthored returns every entry for an article the local user
	// (selfPubkey) authored at least one revision of, most recently revised
	// first, each carrying its latest revision.
	ListLibraryAuthored(ctx context.Context, selfPubkey string) ([]WikiLibraryEntry, error)

	// SaveMergeResponse records responder's current verdict on one merge
	// request. Latest-per-(merge request, responder): a newer verdict
	// replaces an older one, and a stale replay of an older one is
	// ignored (ticket 27).
	SaveMergeResponse(ctx context.Context, r WikiMergeResponse) error
	// MergeResponse returns responder's current verdict on one merge
	// request, or ErrNotFound when responder has not responded. Callers
	// always know the responder they care about (the merge request's
	// target author), so this is a keyed lookup rather than a list.
	MergeResponse(ctx context.Context, mergeRequestID, responderPubkey string) (WikiMergeResponse, error)
	// ListMergeRequestsTargetingAuthor returns one page of merge requests
	// whose target author is authorPubkey (any of their articles), most
	// recently proposed first — the inbox's incoming half (ticket 27).
	ListMergeRequestsTargetingAuthor(ctx context.Context, authorPubkey string, limit, offset int32) ([]WikiMergeRequest, error)
	// ListMergeRequestsByProposer returns one page of merge requests
	// proposerPubkey sent (against anyone's articles), most recently
	// proposed first — the inbox's outgoing half (ticket 27).
	ListMergeRequestsByProposer(ctx context.Context, proposerPubkey string, limit, offset int32) ([]WikiMergeRequest, error)

	// SaveEndorsement records labeler's current verdict on one revision.
	// Latest-per-(revision, labeler): a newer verdict replaces an older
	// one, and a stale replay of an older one is ignored (ticket 19
	// group B).
	SaveEndorsement(ctx context.Context, e WikiEndorsement) error
	// Endorsement returns one labeler's current verdict and scope on a
	// revision. ErrNotFound means that labeler has delivered no verdict.
	Endorsement(ctx context.Context, revisionID, labelerPubkey string) (WikiEndorsement, error)
	// EndorsementCounts returns how many distinct labelers currently endorse
	// vs debunk a whole revision (zero scope only) — 0/0 when nobody has.
	EndorsementCounts(ctx context.Context, revisionID string) (WikiEndorsementCounts, error)
	// ListEndorsementsByArticle returns one page of current whole-revision
	// verdicts (both scope values zero) on revisions of the article
	// (authorPubkey, dTag), oldest first —
	// the resolveCurrent read (ADR 0034). Unlike EndorsementCounts it carries
	// the labeler, because the resolver weighs each endorser in the
	// viewer's trust graph rather than counting heads. Latest-per-
	// (revision, labeler) is enforced by the write path, so one row per
	// verdict is already the current one.
	ListEndorsementsByArticle(ctx context.Context, authorPubkey, dTag string, limit, offset int32) ([]WikiEndorsement, error)
	// ListEndorsementAdoptions returns current endorsements on revisions the
	// contributor also endorses. Debunks are a different verdict, not an
	// adoption of the contributor's positive fix.
	ListEndorsementAdoptions(ctx context.Context, contributor string) ([]ContributionAdoption, error)
	// SaveResolution records resolver's currently honored revision of the
	// article (authorPubkey, dTag) — the kind 8822 event's stored form
	// (ADR 0034). Publish-on-change: the write only fires when the honored
	// revision differs from the stored one and the event is newer, so a
	// stale replay is a no-op and callers decide publication by comparing
	// GetResolution first.
	SaveResolution(ctx context.Context, r WikiResolution) error
	// GetResolution returns resolver's current resolution of the article,
	// ErrNotFound when they have never resolved one — resolveCurrent's
	// "did my honored version change" check.
	GetResolution(ctx context.Context, resolver, authorPubkey, dTag string) (WikiResolution, error)
	// ListResolutionsByArticle returns one page of resolvers' current honored
	// revisions for the article, most recently resolved first — the DAG's
	// "graph of what others trust" read.
	ListResolutionsByArticle(ctx context.Context, authorPubkey, dTag string, limit, offset int32) ([]WikiResolution, error)
	// SaveRead records the viewer's last read of the article as this
	// revision — the post_reads precedent applied to articles (ADR 0031's
	// shape: viewer-local attention, never federated). Latest wins
	// unconditionally: re-reading is what clears the changed-since
	// badge, so there is nothing to guard (ADR 0034).
	SaveRead(ctx context.Context, r WikiRead) error
	// GetRead returns the viewer's last read of the article, ErrNotFound
	// when they never read it — resolveCurrent's changed-since check.
	GetRead(ctx context.Context, viewer, authorPubkey, dTag string) (WikiRead, error)
	// HasArticleStake reports whether selfPubkey holds a stake in the
	// article: saved it, is its author or proposed a merge into it,
	// commented on one of its revisions, or attached it to a post —
	// the wiki.revised notification trigger (ADR 0034). One query over
	// the four stake tables; endorsement is deliberately not a stake
	// (an upvote is not a subscription).
	HasArticleStake(ctx context.Context, selfPubkey, authorPubkey, dTag string) (bool, error)
	// SaveMute sets the article's two-node-local mute switches (ADR
	// 0034): MuteRevisions suppresses wiki.revised notifications for
	// it, HideAttachments stops this node rendering its teaser in
	// post context lists. Latest write wins — a preference toggle —
	// and it never federates.
	SaveMute(ctx context.Context, m WikiMute) error
	// DeleteMute removes the article's mute row entirely (both
	// switches off); unmuting an article that was never muted is a
	// no-op.
	DeleteMute(ctx context.Context, authorPubkey, dTag string) error
	// GetMute returns the article's current mute switches, ErrNotFound
	// when the article was never muted — the wiki.revised emission's
	// per-article check.
	GetMute(ctx context.Context, authorPubkey, dTag string) (WikiMute, error)
	// ListMutes returns every muted article, both switches — the
	// wiki.mutes op's own read.
	ListMutes(ctx context.Context) ([]WikiMute, error)
	// ListHiddenAttachmentMutes returns the coordinates of every
	// article whose hide-attachments switch is on — post.getContext
	// loads these into a set and drops the matching teasers before
	// any ordering or trust work runs.
	ListHiddenAttachmentMutes(ctx context.Context) ([]WikiMute, error)
	// Backlinks returns the articles referencing the article
	// (authorPubkey, dTag): forks of any of its revisions by other
	// authors, plus other articles whose content wikilinks [[dTag]]
	// (ticket 19 group B). One entry per referencing article, deduped
	// across both kinds.
	Backlinks(ctx context.Context, authorPubkey, dTag string) ([]WikiBacklink, error)
	// ForkDescendants returns one newest-first page of revisions of other
	// articles forked from any revision of the article (authorPubkey, dTag) —
	// the fork half of a DAG page. Unlike Backlinks, this
	// returns revision rows (the article's own revisions carry no fork
	// parent, a fork descendant always does), so a self-fork by the
	// article's own author still counts here: it is part of the DAG's
	// fork topology even though Backlinks hides it as a "reference".
	ForkDescendants(ctx context.Context, authorPubkey, dTag string, limit, offset int32) ([]WikiRevision, error)
}

// WikiEndorsement is one labeler's current verdict on one wiki revision
// (ticket 19 group B): endorse ("this revision is good") or debunk ("this
// revision is wrong"), with an optional reason. The latest verdict per
// (revision, labeler) is the only one that counts — endorse→debunk flips
// rather than double-counts.
type WikiEndorsement struct {
	RevisionID    string `json:"revisionId"`
	LabelerPubkey string `json:"labelerPubkey"`
	// Verdict is "endorse" or "debunk".
	Verdict string `json:"verdict"`
	Reason  string `json:"reason"`
	// StartLine and EndLine are an inclusive, one-based passage scope.
	// Both zero denote endorsement of the whole immutable revision.
	StartLine int   `json:"startLine"`
	EndLine   int   `json:"endLine"`
	CreatedAt int64 `json:"createdAt"`
}

// WikiEndorsementCounts is the per-revision tally of current verdicts.
type WikiEndorsementCounts struct {
	Endorse int `json:"endorse"`
	Debunk  int `json:"debunk"`
}

// WikiResolution is one viewer's currently honored revision of one
// article (ADR 0034): the stored form of a kind 8822 event. Latest per
// (resolver, article) — a resolution naming a new revision replaces,
// a stale replay cannot flip it back.
type WikiResolution struct {
	ResolverPubkey string `json:"resolverPubkey"`
	AuthorPubkey   string `json:"authorPubkey"`
	DTag           string `json:"dTag"`
	RevisionID     string `json:"revisionId"`
	ResolvedAt     int64  `json:"resolvedAt"`
}

// WikiRead is one viewer's last read of one article (ADR 0034): the
// post_reads precedent applied to articles. The changed-since badge
// is resolved-vs-read; a re-read updates the row, which is what
// clears the badge.
type WikiRead struct {
	ViewerPubkey string `json:"viewerPubkey"`
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
	RevisionID   string `json:"revisionId"`
	ReadAt       int64  `json:"readAt"`
}

// WikiMute is one article's node-local mute state (ADR 0034): two
// INDEPENDENT switches, because quieting notifications and hiding
// teasers answer different annoyances. Never federated, never a
// social signal — the same privacy rule the personal mute set carries.
type WikiMute struct {
	AuthorPubkey    string `json:"authorPubkey"`
	DTag            string `json:"dTag"`
	MuteRevisions   bool   `json:"muteRevisions"`
	HideAttachments bool   `json:"hideAttachments"`
}

// ArticleRef is the bare (author, dTag) coordinate of one article —
// comparable, so it works as a set key for the read-side filters that
// match articles by coordinate (the hide-attachments mute).
type ArticleRef struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
}

// WikiMergeResponse is one responder's current accept/reject verdict on
// one merge request (ticket 27). Latest-per-(merge request, responder):
// a newer response replaces an older one. Only the target author's
// response counts as the merge request's verdict — the read side (the
// inbox) ignores other responders.
type WikiMergeResponse struct {
	MergeRequestID  string `json:"mergeRequestId"`
	ResponderPubkey string `json:"responderPubkey"`
	// Verdict is "accept" or "reject".
	Verdict   string `json:"verdict"`
	CreatedAt int64  `json:"createdAt"`
}

// PostWikiContext is one post's attached wiki article (ticket 27): the
// article (named by its ADR 0016 identity pair) plus the specific
// revision the attacher referenced, so a later revision of the article
// never silently changes what the post's context card shows. The wire
// carries the joined revision when this node has it (Revision nil when
// it only has the reference — backfill ordering).
type PostWikiContext struct {
	PostID         string        `json:"postId"`
	AttacherPubkey string        `json:"attacherPubkey"`
	AuthorPubkey   string        `json:"authorPubkey"`
	DTag           string        `json:"dTag"`
	RevisionID     string        `json:"revisionId"`
	AttachedAt     int64         `json:"attachedAt"`
	Revision       *WikiRevision `json:"revision,omitempty"`
}

// WikiBacklink is one article referencing another (ticket 19 group B):
// either a fork of one of its revisions or a [[wikilink]] in its content.
type WikiBacklink struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
	Title        string `json:"title"`
	// Kind is "fork" or "wikilink" — which reference mechanism produced it.
	Kind string `json:"kind"`
}

// WikiArticleSummary is one article's trending row (ticket 19 group A):
// the article identity (AuthorPubkey+DTag), the revision to render for it
// (its latest), and the WoT-aware activity score it trended with.
type WikiArticleSummary struct {
	AuthorPubkey string `json:"authorPubkey"`
	DTag         string `json:"dTag"`
	// Revision is the article's latest revision; always set on summary
	// rows (trending only surfaces articles that have at least one).
	Revision WikiRevision `json:"revision"`
	// WoTScore is the summed quality of every rating this node has seen on
	// any note by this article's author; 0 for an article nobody has rated.
	WoTScore float64 `json:"wotScore"`
}

// WikiLibraryEntry is one row of a node's personal wiki library (ticket 19
// group A): an article the local user saved, or one they authored.
// Article identity is (AuthorPubkey+DTag); Revision is the article's
// latest when this node has one, nil when it has none (saved-author
// entry whose revisions haven't been fetched yet).
type WikiLibraryEntry struct {
	AuthorPubkey string        `json:"authorPubkey"`
	DTag         string        `json:"dTag"`
	SavedAt      int64         `json:"savedAt"`
	Revision     *WikiRevision `json:"revision,omitempty"`
}

// ContributionKindEvent and ContributionKindBlob discriminate the two
// planes one ledger now records (media-webrtc ticket 09). Rows written
// before the column existed read back as events: a blob row is always
// written by code that knows it served WebRTC bytes.
const (
	ContributionKindEvent = "event"
	ContributionKindBlob  = "blob"
)

// ContributionEntry is one observed serving in the contribution
// ledger (main-functions ticket 05, the fn:contribution axis's
// own-experience anchor): a peer (or this node itself) served a
// fetch, matched to a want this node expressed or answered. NoteIDs
// carries the served ids as stored (a JSON array in SQL); the
// module-side read counts ids, not bytes. For blob rows NoteIDs
// carries the served sha256 (one fetch session = one row = one
// item, both planes meaning the same thing by the same word).
// Requester is set only on responder-side rows (this node served
// someone): who asked. It is empty on requester-side rows, where
// Peer already names the server.
type ContributionEntry struct {
	Peer      string  `json:"peer"`
	NoteIDs   string  `json:"noteIds"`
	Weight    float64 `json:"weight"`
	ServedAt  int64   `json:"servedAt"`
	Kind      string  `json:"kind,omitempty"`
	Requester string  `json:"requester,omitempty"`
}

// ContributionRepository is the contribution ledger (ticket 05):
// rows are appended per observed serving and read back for the
// decayed contribution score. The fn:contribution axis's writers.
type ContributionRepository interface {
	// RecordContribution appends one observed serving. peer is the
	// server's pubkey ("self" rows carry the local identity's own
	// serving, for the visible own-ledger summary).
	RecordContribution(ctx context.Context, entry ContributionEntry) error
	// ListContributions returns every entry, oldest first — the
	// module-side exponential decay folds them into per-peer scores.
	ListContributions(ctx context.Context) ([]ContributionEntry, error)
	// PruneContributions drops entries older than the horizon: after
	// the decay half-life they read as ~0, so dropping is a size
	// bound, not a scoring change.
	PruneContributions(ctx context.Context, olderThan int64) error
}

// Participation retention and shape bounds (relays-as-trackers ticket 05).
// The ledger stores per-day aggregate buckets, never raw traffic: the
// retention is the widest window the ratios read plus margin, and the peer
// cap is what a Sybil flood cannot push past — the least-recently-active
// peers beyond the cap lose their rows, so the table's size is bounded by
// peers this account actually exchanged with recently, not by everyone who
// ever sent a want.
const (
	// ParticipationRetention is how long aggregate buckets are kept: the
	// 30-day window's span. Older buckets cannot change any ratio the
	// spec reads, so dropping them is a size bound, not a display change.
	ParticipationRetention = 30 * 24 * time.Hour
	// ParticipationPeerCap is the distinct-peer bound. A flood of
	// fabricated peers grows the table only up to this many
	// least-recently-active evictions.
	ParticipationPeerCap = 256
)

// ParticipationEntry is one per-day aggregate bucket (relays-as-trackers
// ticket 05): peer × direction × plane × UTC day, with the counters the
// ratios and classifications read. Written by upsert-adding into the day
// the events happened; never a raw traffic log — no note ids, no bodies,
// no paths, no per-event timeline. The direction and plane words are the
// network package's ParticipationDirection/ParticipationPlane values;
// repository keeps the dumb string, the network layer owns the meaning.
type ParticipationEntry struct {
	Peer string
	// Direction: "in" (they served us) or "out" (we served them).
	Direction string
	// Plane: "event", "blob", or "relay".
	Plane string
	// Day is the UTC day bucket, "2006-01-02".
	Day string
	// Items is the event/item count that moved in this bucket.
	Items int64
	// Bytes is the payload volume that moved in this bucket.
	Bytes int64
	// Requests, Answered, Declined are the coordination-plane counters.
	Requests int64
	Answered int64
	Declined int64
}

// ParticipationRepository is the durable participation ledger
// (relays-as-trackers ticket 05): per-day aggregate buckets per account,
// written by upsert, read as whole windows (24h/7d/30d), bounded by
// retention and the peer cap.
type ParticipationRepository interface {
	// Record upsert-adds one observed event into its UTC day bucket.
	// The store applies retention and the peer cap as part of the write.
	Record(ctx context.Context, entry ParticipationEntry) error
	// Rows returns every bucket with day >= since, ordered for
	// deterministic aggregation.
	Rows(ctx context.Context, since time.Time) ([]ParticipationEntry, error)
}

// ParticipationStore is the optional capability assertion for the
// participation ledger, the RequestHistoryStore pattern: the interface
// stays outside Store so module and engine test fakes remain small, and
// the production SQLStore asserts it explicitly. Readers and writers
// discover it with a plain type assertion.
type ParticipationStore interface {
	Participation() ParticipationRepository
}

// ParticipationDay is a timestamp's UTC day bucket, the ledger's row key.
// Exposed because the writers and the reader must never invent two
// spellings of "a day".
func ParticipationDay(t time.Time) string {
	return t.UTC().Format(ParticipationDayLayout)
}

// ParticipationDayLayout is the bucket string's format.
const ParticipationDayLayout = "2006-01-02"

// RequestHistoryRepository persists successful standing-request completions.
// It uses network's readout type directly rather than adding a duplicate domain
// model; repository already imports network for Note and its other store types.
type RequestHistoryRepository interface {
	RecordRequestSatisfaction(ctx context.Context, entry network.CompletedRequest, retention int) error
	ListRequestHistory(ctx context.Context, limit int) ([]network.CompletedRequest, error)
}

// TagActivityRepository is the durable topic-activity atlas
// (network-resilience ticket 02): rows are upserted per observation and
// read back whole for boot seeding — the restart-persistence half of
// "a client that previously found #politics on relays A, B and C must
// not forget that evidence". The entry type and kind constants live in
// the network package (TagActivityAtlas is the view's own seam over
// this interface — same pattern as RequestHistoryRepository using
// network's readout types): network sits below the store, so the shared
// vocabulary is theirs.
type TagActivityRepository interface {
	// RecordTagActivity upserts one observation: existing rows
	// increment and refresh last_seen, new rows insert.
	RecordTagActivity(ctx context.Context, entry network.TagActivityEntry) error
	// ListTagActivity returns every row of one kind, most observed
	// first within a tag — the boot seed reads it whole.
	ListTagActivity(ctx context.Context, kind string) ([]network.TagActivityEntry, error)
	// PruneTagActivity drops rows older than the horizon: a size
	// bound, not a scoring change.
	PruneTagActivity(ctx context.Context, olderThan int64) error
}

// FirstSeenRepository is the per-pubkey first-observation record
// (moderation-standing ticket 01, ADR 0055 section 1): earliest and
// latest observation plus the observed kind set, written only by ingest
// paths with monotonic merge semantics and never by opinion paths.
type FirstSeenRepository interface {
	// RecordObservation records one observation of pubkey for kind,
	// merged monotonically into any existing row.
	RecordObservation(ctx context.Context, pubkey string, kind int64, at time.Time) error
	// StructuralFacts returns the row's facts: first seen, last seen,
	// and the count of distinct observed kinds. ErrNotFound when the
	// pubkey was never observed.
	StructuralFacts(ctx context.Context, pubkey string) (firstSeen, lastSeen time.Time, kindCount int, err error)
}

// RequestHistoryStore is an optional capability of Store. It is deliberately
// not added to Store itself: lightweight module fakes must not grow a history
// implementation they never use. The production composition root discovers it
// with a type assertion and installs the repository in network.Backfill.
type RequestHistoryStore interface {
	RequestHistory() RequestHistoryRepository
}

// P2PBlock is one row of the swarm blockstore's index (v2-retirement
// ticket 03): every block this node holds, file roots and UnixFS chunk
// leaves alike — unlike MediaBlob, which is one row per file.
type P2PBlock struct {
	CID       string
	SHA256    string
	DataPath  string
	Size      int64
	Pinned    bool
	CreatedAt int64
}

// P2PIdentity is the node's libp2p key pair, a singleton row. Losing it
// silently re-addresses the node out of the swarm, so the v2→v3
// migration copies the row rather than re-keying.
type P2PIdentity struct {
	PeerID     string
	PrivateKey []byte
	// YggPrivateKey is vestigial (no live writer ever set it; the live
	// Yggdrasil seed is the settings key ygg.ed25519_seed). Kept so the
	// migration copies legacy rows verbatim. Nil is preserved on save.
	YggPrivateKey []byte
}

// P2PPeer is a known swarm peer discovered via Nostr.
type P2PPeer struct {
	PeerID      string
	NostrPub    string
	Multiaddr   string
	HTTPGateway string
	Role        string
	LastSeen    int64
	CreatedAt   int64
}

// P2PSeeder is one peer announcing it seeds one CID.
type P2PSeeder struct {
	CID         string
	PeerID      string
	HTTPGateway string
	AnnouncedAt int64
	ExpiresAt   int64
} // P2PLedgerSummary is the swarm-wide fold of the ledger.// P2PAttestation is one peer-attested serving record ("I received X
// from subject"). UpdatedAt is the attestation event's own created_at,
// so a replayed older attestation cannot clobber a newer one.
type P2PAttestation struct {
	SubjectPub     string
	AttesterPub    string
	BytesReceived  int64
	BlocksReceived int64
	EventID        string
	UpdatedAt      int64
}

// P2PReputation is the published serving fold per subject.
type P2PReputation struct {
	NostrPub     string
	BytesServed  int64
	BlocksServed int64
	Attesters    int64
}

// P2PRoute is one content-routing fact: sha256 is (probably) available
// from peer. ExpiresAt zero never expires; DeleteExpiredRoutes prunes
// the rest.
type P2PRoute struct {
	SHA256     string
	PeerPub    string
	Source     string // download | gossip | redirect
	Confidence float64
	ExpiresAt  int64
}

// P2PRouteHit is a route row enriched with the serving peer's last
// announced addresses, when it announced any (the legacy
// GetRoutesForBlock join shape), Addr* fields empty otherwise.
type P2PRouteHit struct {
	SHA256          string
	PeerPub         string
	Source          string
	Confidence      float64
	AddrPeerID      string
	AddrMultiaddrs  string // JSON array
	AddrHTTPGateway string
	AddrYggAddr     string
}

// P2PPeerAddr is a peer's last announced network addresses (Nostr
// kind-10094 replaceable events), with the row's TTL.
type P2PPeerAddr struct {
	NostrPub    string
	PeerID      string
	Multiaddrs  string // JSON array
	HTTPGateway string
	YggAddr     string
	UpdatedAt   int64
	ExpiresAt   int64
}

// P2PRepository is the libp2p swarm plane's storage (v2-retirement
// ticket 03), ported from the legacy pkg/store p2p_* queries. Two notes
// carried over from that census: the ledger reads are a zombie (no
// writer is wired; see P2PLedger), and the follow-edge filtering the
// legacy address lookups did in SQL is now the call sites' job over
// ListPeerAddrsLive plus the follow edges.
type P2PRepository interface {
	// PutBlock records a block (upsert by CID, all identity columns
	// refreshed — the chunked-file fix-up relies on overwriting the
	// root row's sha/size/data_path after the leaves were put).
	PutBlock(ctx context.Context, block P2PBlock) error
	// GetBlock returns a block by CID; ErrNotFound on a miss.
	GetBlock(ctx context.Context, cid string) (P2PBlock, error)
	// GetBlockBySHA256 returns the block for a sha256 digest;
	// ErrNotFound on a miss.
	GetBlockBySHA256(ctx context.Context, sha256 string) (P2PBlock, error)
	// DeleteBlock removes the block's row. No-ops if absent.
	DeleteBlock(ctx context.Context, cid string) error
	// CountBlocks is the blockstore's held count (the stats op used to
	// list-and-len up to 10k rows for this).
	CountBlocks(ctx context.Context) (int64, error)
	// ListBlocksPage pages the whole index in CID order — the
	// AllKeysChan walk behind Bitswap's want-matching.
	ListBlocksPage(ctx context.Context, limit, offset int64) ([]P2PBlock, error)
	// ListCachedBlocks returns file-indexable blocks (SHA256 non-empty),
	// newest first — the "media.cached" op's half of the retired
	// ListCachedMedia query; the file-level filter is the caller's Go join
	// against the media catalog (post_media died with the legacy engine).
	ListCachedBlocks(ctx context.Context, limit int64) ([]P2PBlock, error)

	// GetIdentity returns the singleton identity; ErrNotFound before
	// first key generation.
	GetIdentity(ctx context.Context) (P2PIdentity, error)
	// SaveIdentity upserts the singleton; a nil YggPrivateKey never
	// clobbers a stored one.
	SaveIdentity(ctx context.Context, identity P2PIdentity) error

	// SavePeer upserts a peer and stamps last_seen.
	SavePeer(ctx context.Context, peer P2PPeer) error
	// GetPeer returns a peer by libp2p ID; ErrNotFound on a miss.
	GetPeer(ctx context.Context, peerID string) (P2PPeer, error)
	// ListPeers returns peers, most recently seen first.
	ListPeers(ctx context.Context, limit int64) ([]P2PPeer, error)

	// SaveSeeder records or refreshes one seeding announcement.
	SaveSeeder(ctx context.Context, seeder P2PSeeder) error
	// GetSeedersForCID returns the live seeders of one CID, newest first.
	GetSeedersForCID(ctx context.Context, cid string) ([]P2PSeeder, error)
	// DeleteExpiredSeeders prunes announcements past their TTL.
	DeleteExpiredSeeders(ctx context.Context) error

	// SaveAttestation records a peer attestation; replays of events
	// older than the stored one are dropped by the timestamp guard.
	SaveAttestation(ctx context.Context, att P2PAttestation) error
	// ListReputation folds attestations per subject, most served first.
	ListReputation(ctx context.Context, limit int64) ([]P2PReputation, error)

	// SaveRoute records a routing fact; a fresher or more confident
	// fact for the same (sha256, peer) wins, never the older one.
	SaveRoute(ctx context.Context, route P2PRoute) error
	// GetRoutesForBlock returns live routes for one digest, most
	// confident first, enriched with the peer's announced addresses.
	GetRoutesForBlock(ctx context.Context, sha256 string) ([]P2PRouteHit, error)
	// DeleteExpiredRoutes prunes rows past their TTL.
	DeleteExpiredRoutes(ctx context.Context) error
	// CountRoutes counts live routes (the stats op's denominator).
	CountRoutes(ctx context.Context) (int64, error)
	// ListLocalRoutes returns digests this node holds download-routes
	// for — the payload of the on-connect route gossip.
	ListLocalRoutes(ctx context.Context, peerPub string, limit int64) ([]string, error)

	// SavePeerAddr upserts a peer's announced addresses (upsert is a
	// wholesale replace, kind-10094 replaceable-event shaped).
	SavePeerAddr(ctx context.Context, addr P2PPeerAddr) error
	// GetPeerAddr returns a peer's announcement; ErrNotFound on a miss.
	GetPeerAddr(ctx context.Context, nostrPub string) (P2PPeerAddr, error)
	// GetPeerAddrIfOnline is GetPeerAddr restricted to live, reachable
	// announcements: non-expired and with at least one dialable way in
	// (gateway, yggdrasil address, or libp2p ID).
	GetPeerAddrIfOnline(ctx context.Context, nostrPub string) (P2PPeerAddr, error)
	// ListPeerAddrsLive returns every non-expired announcement — the
	// set the swarm module intersects with its follow edges
	// (replacing the legacy SQL joins against those dead tables).
	ListPeerAddrsLive(ctx context.Context) ([]P2PPeerAddr, error)
	// DeleteExpiredPeerAddrs prunes announcements past their TTL.
	DeleteExpiredPeerAddrs(ctx context.Context) error
}

// Store is the top-level storage abstraction.
// Obtain one from a concrete constructor (e.g. sql.NewStore).
type Store interface {
	Nodes() NodeRepository
	Notes() NoteRepository
	// Pins returns the pinned-notes custodianship store (pins-and-saves
	// ticket 01): saves and evidence pins, the deletion-ask flow.
	Pins() PinRepository
	WoT() WoTRepository
	Ratings() RatingRepository
	Reposts() RepostRepository
	Disputes() DisputeRepository
	Wiki() WikiRepository
	Relay() RelayRepository
	Media() MediaRepository
	Follows() FollowRepository
	// NodeRelayLists returns peers' advertised NIP-65 relay lists
	// (network-map-v2 ticket 01).
	NodeRelayLists() NodeRelayListRepository
	DMs() DMRepository
	// Mutes returns the person-mute repository (block-and-report
	// ticket 01).
	Mutes() MuteRepository
	// Verdicts returns the ticket-03 verdict set: author blocks, tag
	// mutes, and the per-author tag cross of both tiers.
	Verdicts() VerdictRepository
	// FlaggerExclusions returns the flagger-influence gate's storage
	// (moderation-ux ticket 05).
	FlaggerExclusions() FlaggerExclusionRepository
	// Settings returns the kv repository (one-time flags and small
	// host-side values).
	Settings() SettingsRepository
	// Notifications returns the stored-notification repository (the
	// notification center's persistence).
	Notifications() NotificationRepository
	// PostReads returns the per-viewer read state the post feed filters
	// on (ADR 0031).
	PostReads() PostReadRepository
	// Contributions returns the contribution ledger (the
	// fn:contribution axis's writers, wayfinder ticket 05).
	Contributions() ContributionRepository
	// P2P returns the libp2p swarm plane's storage (v2-retirement
	// ticket 03).
	P2P() P2PRepository
	// TagActivity returns the durable topic-activity atlas
	// (network-resilience ticket 02): which relays — and, for the
	// people-discovery follow-up, which peers — each tag is observed
	// on, so a restart does not forget where a topic lives.
	TagActivity() TagActivityRepository
	// FirstSeen returns the per-pubkey first-observation record
	// (moderation-standing ticket 01, ADR 0055 section 1): the local
	// structural facts the WoT engine's structure axis derives from,
	// written only by ingest paths with monotonic merge semantics.
	FirstSeen() FirstSeenRepository
	// Vouches returns the vouch-list storage (moderation-standing
	// tickets 04/05): one replaceable row per author; the SELF row is
	// this viewer's vouch policy.
	Vouches() VouchListRepository
	// WithTx runs fn inside a single atomic transaction.
	// The Store passed to fn shares the same transaction scope.
	// fn returning a non-nil error causes a rollback; nil commits.
	WithTx(ctx context.Context, fn func(Store) error) error

	// Close releases any underlying resources (connections, file handles).
	Close() error
}
