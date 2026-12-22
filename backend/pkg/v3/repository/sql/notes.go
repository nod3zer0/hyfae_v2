package sql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

type sqlNoteRepo struct {
	pool *sql.DB // kept for withTx when called outside WithTx; nil inside one
	raw  aliasQueryDB
	q    *db.Queries
	// localPubkey is this device's own identity, the blocked-tag gate's
	// own-content exception (wayfinder ticket 03). Empty in stores built
	// without one: the gate is then inert (nothing is ever blocked),
	// which keeps the module-test setups unchanged.
	localPubkey string
	retention   repository.RetentionController
	pools       *sqlFeedPoolRepo
	asks        *sqlFeedAskRepo
}

// Save upserts the note and replaces its tag set atomically: the old tags
// (if any) are cleared and the new ones inserted in the same transaction,
// so a reader never observes a note with a stale or partial tag set.
//
// The blocked-tag gate (wayfinder ticket 03) runs first: a note carrying
// a tag this device's user has blocked is never stored, on any path —
// subscription delivery, wantlist answer, relay query. Its id is
// recorded as a tombstone (naming the tag) and Save returns
// ErrBlockedTag, so the caller can distinguish "gated out by my own
// standing verdict" from a real failure. Own content is exempt.
//
// The muted-author gate (block-and-report ticket 01) runs second, same
// position in the first line, with no tombstone: a note from a pubkey
// this device's user muted returns ErrMutedAuthor and is never stored.
// SaveIgnoringBlock skips only the tag half — its caller is an explicit
// user request for a named note, which outranks a topic verdict but is
// allowed to keep the person verdict (the mute was never about that
// one note).
func (r *sqlNoteRepo) Save(ctx context.Context, note network.Note) error {
	if tag, err := r.blockedTagFor(ctx, note.Tags, note.Author.Node.Pubkey); err != nil {
		return fmt.Errorf("blocked-tag gate: %w", err)
	} else if tag != "" {
		if err := r.q.SaveTombstone(ctx, db.SaveTombstoneParams{
			NoteID:     note.ID,
			BlockedTag: tag,
		}); err != nil {
			return fmt.Errorf("record blocked-tag tombstone: %w", err)
		}
		return repository.ErrBlockedTag
	}
	// The author-scoped store verdicts (block-and-report ticket 03): a
	// blocked author, or a blocked author's note carrying the verdict's
	// tag. Each writes its tombstone and returns ErrBlockedAuthor. The
	// store tier outranks the mute tier: an author who is both blocked
	// and muted gets the block's tombstone, not the mute's silent
	// refusal.
	if err := r.authorVerdictGate(ctx, note); err != nil {
		return err
	}
	if r.mutedAuthor(ctx, note.Author.Node.Pubkey) {
		return repository.ErrMutedAuthor
	}
	// The reading-tier verdicts: a muted tag, or a muted author-tag
	// cross. Arrivals are refused without a tombstone (a mute is not a
	// topic verdict), held rows stay stored and read-excluded.
	if err := r.muteGate(ctx, note); err != nil {
		return err
	}
	if decision, err := r.admit(ctx, note, repository.AdmissionBackground); err != nil {
		return err
	} else if !decision.Allowed {
		return &repository.RetainSkipError{Reason: decision.Reason, Scope: decision.Scope, Transient: false}
	}
	return r.saveAndMaterialize(ctx, note)
}

// SaveIgnoringBlock is Save past the blocked-tag gate (the
// fetch-anyway exception, wayfinder ticket 03): an explicit user request
// for one named note outranks the standing verdict. The
// tombstone the gate may have written for this id is the caller's to
// clear (fetchById does).
//
// The topic-scoped reading verdict — a muted tag — is skipped with the
// tag block it mirrors: one named note the user asked to see outranks a
// topic verdict either way.
//
// The person verdicts STAY (block-and-report tickets 01 and 03): the
// fetch exception is about a topic — one named note the user asked to
// see past a tag block. A person verdict is not about one note, and
// the mute's whole promise is that nothing from that author renders;
// a dead-reference fetch under a muted or blocked author is refused
// the same as an ordinary ingest. (Unreachable today: the blocked or
// muted author's notes are never referenced from a feed this device
// renders. Kept anyway — see Save's own gate.) The author-tag cross
// stays with them: it is a person-scoped verdict, not a topic one.
func (r *sqlNoteRepo) SaveIgnoringBlock(ctx context.Context, note network.Note) error {
	if err := r.authorVerdictGate(ctx, note); err != nil {
		return err
	}
	if r.mutedAuthor(ctx, note.Author.Node.Pubkey) {
		return repository.ErrMutedAuthor
	}
	if r.authorTagMutedFor(ctx, note.Tags, note.Author.Node.Pubkey) {
		return repository.ErrMutedTag
	}
	if decision, err := r.admit(ctx, note, repository.AdmissionExplicit); err != nil {
		return err
	} else if !decision.Allowed {
		return &repository.RetainSkipError{Reason: decision.Reason, Scope: decision.Scope, Transient: true}
	}
	return r.saveAndMaterialize(ctx, note)
}

func (r *sqlNoteRepo) admit(ctx context.Context, note network.Note, purpose repository.AdmissionPurpose) (repository.AdmissionDecision, error) {
	if r.retention == nil {
		return repository.AdmissionDecision{Allowed: true}, nil
	}
	return r.retention.AdmitNote(ctx, note, purpose)
}

func (r *sqlNoteRepo) saveAndMaterialize(ctx context.Context, note network.Note) error {
	if err := r.saveUngated(ctx, note); err != nil {
		return err
	}
	// Kind-1111 comments affect thread engagement only; they are pool rows
	// neither at ingest nor after a later recompute.
	if note.Kind == 1 && r.pools != nil {
		r.pools.refreshAfterMutation(ctx)
	}
	return nil
}

// saveUngated is Save's storage body, shared by both entry points so
// the gated and ungated paths can never drift on mechanics.
// saveUngated retries only SQLite's transient write-lock error. Every failed
// attempt is rolled back by withTx; the upsert and all following replacements
// are idempotent, so a later attempt cannot duplicate note state.
func (r *sqlNoteRepo) saveUngated(ctx context.Context, note network.Note) error {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(25 * time.Millisecond):
			}
		}
		err = r.saveUngatedOnce(ctx, note)
		if err == nil || err.Error() != "database is locked" {
			return err
		}
	}
	return err
}

func (r *sqlNoteRepo) saveUngatedOnce(ctx context.Context, note network.Note) error {
	var rootID, parentID, parentAuthor sql.NullString
	if note.ReplyTo != nil {
		rootID = sql.NullString{String: note.ReplyTo.Root, Valid: true}
		parentID = sql.NullString{String: note.ReplyTo.ID, Valid: true}
		parentAuthor = sql.NullString{String: note.ReplyTo.Author, Valid: true}
	}
	return withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		// The arrival stamp: the note's own claim of when it arrived if
		// its carrier knows (ArrivedAt — re-ingest paths, harnesses),
		// the store's now otherwise. saveUngated is the seam every
		// content arrival converges on, so this one line is where the
		// node's arrival clock lives.
		arrivedAt := time.Now().UTC()
		if note.ArrivedAt != nil {
			arrivedAt = note.ArrivedAt.UTC()
		}
		if err := q.SaveNote(ctx, db.SaveNoteParams{
			ID:           note.ID,
			Content:      note.Content,
			Timestamp:    note.Timestamp.UTC().Unix(),
			AuthorPubkey: note.Author.Node.Pubkey,
			Kind:         int64(note.Kind),
			RootID:       rootID,
			ParentID:     parentID,
			ParentAuthor: parentAuthor,
			RawEvent:     note.Raw,
			IngestedAt:   arrivedAt.Unix(),
		}); err != nil {
			return err
		}
		if err := q.DeleteNoteTags(ctx, note.ID); err != nil {
			return err
		}
		for _, tag := range note.Tags {
			if err := q.AddNoteTag(ctx, db.AddNoteTagParams{NoteID: note.ID, Tag: tag}); err != nil {
				return err
			}
		}
		// URL objects (the objects feature): the note_urls junction is
		// written from the note's URL list the same way note_tags is
		// written from its tag list. The junction serves the SQL side
		// (census, object feed slices); the r tags the rows mirror stay
		// in raw_event, so the two cannot drift.
		if err := q.DeleteNoteURLs(ctx, note.ID); err != nil {
			return err
		}
		for _, link := range note.URLs {
			if err := q.AddNoteURL(ctx, db.AddNoteURLParams{NoteID: note.ID, Url: link}); err != nil {
				return err
			}
		}
		// First-seen record (moderation-standing ticket 01, ADR 0055
		// section 1): every content arrival path converges here — relay
		// subscription, fetch, backfill, and local publishes all Save —
		// so this is the chosen central seam for content kinds. The
		// non-content kinds record at their module handlers instead
		// (rating ingest, moderation ingest, dm unwrap); there is no
		// single dispatch seam that sees every arrival (Engine's
		// DeliverEvent lacks store access), and the monotonic upsert
		// makes duplicate or missed writes safe either way. Observation
		// time is the local receive clock, never the event's claimed
		// timestamp: the row records when THIS node first observed the
		// pubkey, and a wire-claimable stamp would let a backdated event
		// fake tenure. Delete/reingest never touches the row (keyed by
		// pubkey, only ever upserted).
		if err := q.RecordFirstSeen(ctx, db.RecordFirstSeenParams{
			Pubkey:    note.Author.Node.Pubkey,
			FirstSeen: time.Now().UTC().Unix(),
			LastSeen:  time.Now().UTC().Unix(),
			Kinds:     strconv.FormatInt(int64(note.Kind), 10),
		}); err != nil {
			return err
		}
		return nil
	})
}

// Get, like every other read below, fetches the note and its tags inside a
// single transaction (withTx) rather than as two independent queries: two
// independent queries could otherwise interleave with a concurrent Save
// and pair one write's row with a different write's tags — a torn result
// that never existed as a single Save.
func (r *sqlNoteRepo) Get(ctx context.Context, id string) (network.Note, error) {
	var note network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		row, err := q.GetNote(ctx, id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return repository.ErrNotFound
			}
			return err
		}
		n, err := attachTags(ctx, q, noteFromRow(row))
		if err != nil {
			return err
		}
		note = n
		return nil
	})
	if err != nil {
		return network.Note{}, err
	}
	return note, nil
}

func (r *sqlNoteRepo) Delete(ctx context.Context, id string) error {
	return r.q.DeleteNote(ctx, id)
}

// DeleteForAuthor is the author-initiated delete body (post-lifecycle
// ticket 02), the one handler both post.delete and the kind:5 ingest
// call so a local deletion and an applied ingested deletion cannot
// drift. One transaction: a delete that stopped halfway would leave
// the note gone but its tree half-attached (the same coherence the
// blocked-tag purge runs under). The own-comment exception mirrors
// BlockTag's: comments this device's user authored survive under a
// deleted root — their own words, not collateral — and reads skip
// orphans anyway. Edition edges whose original cascades in SQL; the
// reverse direction (this note AS an edition) has no FK by design
// (the schema's backfill-survival reasoning), so DeletePostEditionsFor
// clears those rows explicitly.
func (r *sqlNoteRepo) DeleteForAuthor(ctx context.Context, id, ownPubkey string) (int, error) {
	return r.deleteForAuthorSkipping(ctx, id, ownPubkey, nil)
}

// DeleteForAuthorExcept is DeleteForAuthor with a skip set (pins-and-
// saves ticket 01): pinned note ids survive the author's deletion, the
// rest of the tree goes. The skip set arrives from the caller's
// pre-check — this method runs no pin reads itself, so the pin store
// never joins this transaction.
func (r *sqlNoteRepo) DeleteForAuthorExcept(ctx context.Context, id, ownPubkey string, skip map[string]struct{}) (int, error) {
	return r.deleteForAuthorSkipping(ctx, id, ownPubkey, skip)
}

// TreeIDs is the read-only half of the delete walk: the note and its
// held comment-tree descendants, outside any transaction, so the pin
// pre-check can consult the pin store before the delete runs.
func (r *sqlNoteRepo) TreeIDs(ctx context.Context, id string) ([]string, error) {
	var ids []string
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		tree, err := q.ListNoteTree(ctx, id)
		if err != nil {
			return err
		}
		seen := make(map[string]struct{}, len(tree))
		for _, noteID := range tree {
			if _, dup := seen[noteID]; dup {
				continue
			}
			seen[noteID] = struct{}{}
			ids = append(ids, noteID)
		}
		return nil
	})
	return ids, err
}

func (r *sqlNoteRepo) deleteForAuthorSkipping(ctx context.Context, id, ownPubkey string, skip map[string]struct{}) (int, error) {
	deleted := 0
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		tree, err := q.ListNoteTree(ctx, id)
		if err != nil {
			return err
		}
		seen := make(map[string]struct{}, len(tree))
		for _, noteID := range tree {
			if _, dup := seen[noteID]; dup {
				continue
			}
			seen[noteID] = struct{}{}
			// The own-comment exception: only the tree's descendants
			// are eligible (the root was just verified as the
			// author's own post by the caller — the op's own check,
			// not re-derived here). ownPubkey is always a real key:
			// both callers pass one (the local identity), never "".
			if noteID != id {
				owner, err := q.GetNoteAuthor(ctx, noteID)
				if err == nil && owner == ownPubkey {
					continue
				}
			}
			if _, protected := skip[noteID]; protected {
				continue
			}
			// The reverse-direction edition edges die with the note
			// (no FK by design); the original_id direction cascades.
			if err := q.DeletePostEditionsFor(ctx, noteID); err != nil {
				return err
			}
			if err := q.DeleteNote(ctx, noteID); err != nil {
				return err
			}
			deleted++
		}
		return nil
	})
	return deleted, err
}

func (r *sqlNoteRepo) List(ctx context.Context) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotes(ctx)
		if err != nil {
			return err
		}
		notes, err = r.attachTagsToAll(ctx, q, notesFromRows(rows))
		return err
	})
	return notes, err
}

func (r *sqlNoteRepo) ListByAuthor(ctx context.Context, pubkey string) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesByAuthor(ctx, pubkey)
		if err != nil {
			return err
		}
		notes, err = r.attachTagsToAll(ctx, q, notesFromRows(rows))
		return err
	})
	return notes, err
}

// ListByAuthorKindLimitedBefore is the older-page half of the feed's
// per-author read (perf-hardening ticket 01): rows strictly past the
// (timestamp, event-id) boundary.
func (r *sqlNoteRepo) ListByAuthorKindLimitedBefore(ctx context.Context, pubkey string, kind, limit int, beforeTS int64, beforeID string) ([]network.Note, error) {
	if r.pool == nil {
		return r.listByAuthorKindLimitedBeforeInScope(ctx, pubkey, kind, limit, beforeTS, beforeID)
	}
	rows, err := r.q.ListNotesByAuthorKindLimitedBefore(ctx, db.ListNotesByAuthorKindLimitedBeforeParams{
		AuthorPubkey: pubkey,
		Kind:         int64(kind),
		Timestamp:    beforeTS,
		ID:           beforeID,
		Limit:        int64(limit),
	})
	if err != nil {
		return nil, err
	}
	return r.attachTagsBatched(ctx, r.pool, notesFromRows(rows))
}

func (r *sqlNoteRepo) listByAuthorKindLimitedBeforeInScope(ctx context.Context, pubkey string, kind, limit int, beforeTS int64, beforeID string) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesByAuthorKindLimitedBefore(ctx, db.ListNotesByAuthorKindLimitedBeforeParams{
			AuthorPubkey: pubkey,
			Kind:         int64(kind),
			Timestamp:    beforeTS,
			ID:           beforeID,
			Limit:        int64(limit),
		})
		if err != nil {
			return err
		}
		notes, err = r.attachTagsToAll(ctx, q, notesFromRows(rows))
		return err
	})
	return notes, err
}

// ListByAuthorTagLimitedBefore is the older-page half of the tagged
// per-author read (perf-hardening ticket 01).
func (r *sqlNoteRepo) ListByAuthorTagLimitedBefore(ctx context.Context, pubkey, tag string, kind, limit int, beforeTS int64, beforeID string) ([]network.Note, error) {
	if r.pool == nil {
		return r.listByAuthorTagLimitedBeforeInScope(ctx, pubkey, tag, kind, limit, beforeTS, beforeID)
	}
	rows, err := r.q.ListNotesByAuthorTagLimitedBefore(ctx, db.ListNotesByAuthorTagLimitedBeforeParams{
		AuthorPubkey: pubkey,
		Tag:          tag,
		Kind:         int64(kind),
		Timestamp:    beforeTS,
		ID:           beforeID,
		Limit:        int64(limit),
	})
	if err != nil {
		return nil, err
	}
	return r.attachTagsBatched(ctx, r.pool, notesFromRows(rows))
}

func (r *sqlNoteRepo) listByAuthorTagLimitedBeforeInScope(ctx context.Context, pubkey, tag string, kind, limit int, beforeTS int64, beforeID string) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesByAuthorTagLimitedBefore(ctx, db.ListNotesByAuthorTagLimitedBeforeParams{
			AuthorPubkey: pubkey,
			Tag:          tag,
			Kind:         int64(kind),
			Timestamp:    beforeTS,
			ID:           beforeID,
			Limit:        int64(limit),
		})
		if err != nil {
			return err
		}
		notes, err = r.attachTagsToAll(ctx, q, notesFromRows(rows))
		return err
	})
	return notes, err
}

// ListByAuthorTagLimited is the feed's tagged per-author read
// (perf-hardening ticket 01): the tag filter rides the SQL join.
func (r *sqlNoteRepo) ListByAuthorTagLimited(ctx context.Context, pubkey, tag string, kind, limit int) ([]network.Note, error) {
	if r.pool == nil {
		return r.listByAuthorTagLimitedInScope(ctx, pubkey, tag, kind, limit)
	}
	rows, err := r.q.ListNotesByAuthorTagLimited(ctx, db.ListNotesByAuthorTagLimitedParams{
		AuthorPubkey: pubkey,
		Tag:          tag,
		Kind:         int64(kind),
		Limit:        int64(limit),
	})
	if err != nil {
		return nil, err
	}
	return r.attachTagsBatched(ctx, r.pool, notesFromRows(rows))
}

func (r *sqlNoteRepo) listByAuthorTagLimitedInScope(ctx context.Context, pubkey, tag string, kind, limit int) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesByAuthorTagLimited(ctx, db.ListNotesByAuthorTagLimitedParams{
			AuthorPubkey: pubkey,
			Tag:          tag,
			Kind:         int64(kind),
			Limit:        int64(limit),
		})
		if err != nil {
			return err
		}
		notes, err = r.attachTagsToAll(ctx, q, notesFromRows(rows))
		return err
	})
	return notes, err
}

// ListByAuthorKindLimited is the feed's per-author read (perf-hardening
// ticket 01): kind scope and page bound pushed into SQL.
func (r *sqlNoteRepo) ListByAuthorKindLimited(ctx context.Context, pubkey string, kind, limit int) ([]network.Note, error) {
	if r.pool == nil {
		return r.listByAuthorKindLimitedInScope(ctx, pubkey, kind, limit)
	}
	rows, err := r.q.ListNotesByAuthorKindLimited(ctx, db.ListNotesByAuthorKindLimitedParams{
		AuthorPubkey: pubkey,
		Kind:         int64(kind),
		Limit:        int64(limit),
	})
	if err != nil {
		return nil, err
	}
	return r.attachTagsBatched(ctx, r.pool, notesFromRows(rows))
}

func (r *sqlNoteRepo) listByAuthorKindLimitedInScope(ctx context.Context, pubkey string, kind, limit int) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesByAuthorKindLimited(ctx, db.ListNotesByAuthorKindLimitedParams{
			AuthorPubkey: pubkey,
			Kind:         int64(kind),
			Limit:        int64(limit),
		})
		if err != nil {
			return err
		}
		notes, err = r.attachTagsToAll(ctx, q, notesFromRows(rows))
		return err
	})
	return notes, err
}

// CountPostAndCommentByAuthors returns the study snapshot's activity counts
// in one grouped query per author batch. It deliberately mirrors
// ListByAuthorKindLimited's kind scope without fetching note bodies.
func (r *sqlNoteRepo) CountPostAndCommentByAuthors(ctx context.Context, authors []string) (map[string]map[int]int, error) {
	out := make(map[string]map[int]int, len(authors))
	if len(authors) == 0 {
		return out, nil
	}
	var pool queryContexter = r.q.DB()
	if r.pool != nil {
		pool = r.pool
	}
	err := queryNoteIDBatch(ctx, pool, authors, `SELECT author_pubkey, kind, COUNT(*) FROM notes
		WHERE author_pubkey IN (%s) AND kind IN (1, 1111)
		GROUP BY author_pubkey, kind`, func(rows *sql.Rows) error {
		var author string
		var kind, count int
		if err := rows.Scan(&author, &kind, &count); err != nil {
			return err
		}
		if out[author] == nil {
			out[author] = make(map[int]int, 2)
		}
		out[author][kind] = count
		return nil
	})
	return out, err
}

func (r *sqlNoteRepo) ListByKind(ctx context.Context, kind int) ([]network.Note, error) {
	observed, err := r.ListByKindObserved(ctx, kind)
	return observed.Notes, err
}

// ListByKindObserved returns the filtered notes and the held rows the mute
// pass removed, both from the same read. It powers the feed's honest local
// hidden-count companion without changing NoteRepository's ordinary result.
func (r *sqlNoteRepo) ListByKindObserved(ctx context.Context, kind int) (repository.ObservedNotes, error) {
	var observed repository.ObservedNotes
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesByKind(ctx, int64(kind))
		if err != nil {
			return err
		}
		notes, err := r.attachTagsToAll(ctx, q, notesFromRows(rows))
		if err != nil {
			return err
		}
		observed.Notes, observed.MutedNotes, observed.MutedReasons = excludeMutedObserved(ctx, q, r.localPubkey, notes)
		return nil
	})
	return observed, err
}

// ListByTag is the tag feed's storage: a real indexed lookup (the
// note_tags junction table, joined against notes), not a filter over an
// already-loaded general timeline.
//
// Like the other List methods, attaching each result's tags is a
// deliberate N+1 (one ListTagsForNote per row) rather than a single
// batched fetch: sqlc's generated Queries type has no batched/IN-clause
// tag query today, and at this store's current scale (a single local
// user's own ingested notes) the simplicity is worth more than the extra
// round trips. Revisit with a batched fetch if a tag feed's result size
// ever makes that cost real.
// NewestPostPerTag is the subscription home's new-state read (the
// sweep's subscriptions grilling, Q3/Q9): the newest held post's
// timestamp per tag, one grouped query for the whole list. The
// subscription home compares this against each tag's last visit to
// render the qualitative "new posts since <date>" line - the local
// pool only, never a completeness claim.
func (r *sqlNoteRepo) NewestPostPerTag(ctx context.Context) (map[string]int64, error) {
	const newestQuery = `SELECT nt.tag, MAX(n.timestamp) AS newest
FROM note_tags nt
JOIN notes n ON n.id = nt.note_id
WHERE n.discovered = 0
GROUP BY nt.tag`
	rows, err := r.pool.QueryContext(ctx, newestQuery)
	if err != nil {
		return nil, fmt.Errorf("tag newest read: %w", err)
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var tag string
		var newest int64
		if err := rows.Scan(&tag, &newest); err != nil {
			return nil, fmt.Errorf("scan tag newest: %w", err)
		}
		out[tag] = newest
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate tag newest: %w", err)
	}
	return out, nil
}

// CountNotesByTags is the census's grouped read (the sweep's
// performance M2, ticket 12): how many DISTINCT held notes carry ANY of
// the group's tags, kind-scoped, with the caller's mute exclusion
// expressed in SQL — the same semantics the per-member ListByTag scan
// produced (ListNotesByTag's kind+discovered join, minus
// blocked_people, the local user's own rows never muted). One grouped
// query replaces one unbounded scan per alias-group member; the
// parity fixture pins the equivalence.
func (r *sqlNoteRepo) CountNotesByTags(ctx context.Context, tags []string, kind int) (int, error) {
	if len(tags) == 0 {
		return 0, nil
	}
	tagsJSON, err := json.Marshal(tags)
	if err != nil {
		return 0, fmt.Errorf("marshal census tags: %w", err)
	}
	const countQuery = `SELECT COUNT(DISTINCT nt.note_id)
FROM note_tags nt
JOIN notes n ON n.id = nt.note_id
WHERE nt.tag IN (SELECT value FROM json_each(?))
  AND n.kind = ?
  AND n.discovered = 0
  AND (n.author_pubkey = ? OR n.author_pubkey NOT IN (SELECT pubkey FROM blocked_people))`
	var count int64
	if err := r.pool.QueryRowContext(ctx, countQuery, string(tagsJSON), int64(kind), r.localPubkey).Scan(&count); err != nil {
		return 0, fmt.Errorf("census count: %w", err)
	}
	return int(count), nil
}

func (r *sqlNoteRepo) ListByTag(ctx context.Context, tag string, kind int) ([]network.Note, error) {
	observed, err := r.ListByTagObserved(ctx, tag, kind)
	return observed.Notes, err
}

// ListByTagObserved is ListByTag with the mute-filter evidence attached.
func (r *sqlNoteRepo) ListByTagObserved(ctx context.Context, tag string, kind int) (repository.ObservedNotes, error) {
	var observed repository.ObservedNotes
	if r.pool == nil {
		// Already transaction-scoped: retain the per-note fallback rather than
		// nesting a transaction just to use the pool-direct batch path.
		err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
			rows, err := q.ListNotesByTag(ctx, db.ListNotesByTagParams{Tag: tag, Kind: int64(kind)})
			if err != nil {
				return err
			}
			notes, err := r.attachTagsToAll(ctx, q, notesFromRows(rows))
			if err != nil {
				return err
			}
			observed.Notes, observed.MutedNotes, observed.MutedReasons = excludeMutedObserved(ctx, q, r.localPubkey, notes)
			return nil
		})
		return observed, err
	}
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return observed, fmt.Errorf("begin tag feed read: %w", err)
	}
	q := db.New(tx)
	rows, err := q.ListNotesByTag(ctx, db.ListNotesByTagParams{Tag: tag, Kind: int64(kind)})
	if err != nil {
		_ = tx.Rollback()
		return observed, err
	}
	notes, err := r.attachTagsBatched(ctx, tx, notesFromRows(rows))
	if err != nil {
		_ = tx.Rollback()
		return observed, err
	}
	observed.Notes, observed.MutedNotes, observed.MutedReasons = excludeMutedObservedBatched(ctx, q, r.localPubkey, notes)
	if err := tx.Commit(); err != nil {
		return observed, err
	}
	return observed, nil
}

// ListByTagsObserved is the combined any-of tag-set read. Every matching note
// appears once, with full tags and the same mute evidence as ListByTagObserved.
func (r *sqlNoteRepo) ListByTagsObserved(ctx context.Context, tags []string, kind int) (repository.ObservedNotes, error) {
	var combined repository.ObservedNotes
	if len(tags) == 0 {
		return combined, nil
	}
	if r.pool == nil {
		seenVisible, seenMuted := map[string]bool{}, map[string]bool{}
		for _, tag := range tags {
			observed, err := r.ListByTagObserved(ctx, tag, kind)
			if err != nil {
				return combined, err
			}
			for _, n := range observed.Notes {
				if !seenVisible[n.ID] {
					seenVisible[n.ID] = true
					combined.Notes = append(combined.Notes, n)
				}
			}
			for _, n := range observed.MutedNotes {
				if !seenMuted[n.ID] {
					seenMuted[n.ID] = true
					combined.MutedNotes = append(combined.MutedNotes, n)
				}
			}
			if len(observed.MutedReasons) > 0 && combined.MutedReasons == nil {
				combined.MutedReasons = map[string]repository.HiddenReason{}
			}
			for id, reason := range observed.MutedReasons {
				combined.MutedReasons[id] = reason
			}
		}
		return combined, nil
	}
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return combined, fmt.Errorf("begin tag-set feed read: %w", err)
	}
	q := db.New(tx)
	notes := make([]network.Note, 0)
	err = queryNoteIDBatch(ctx, tx, tags, `SELECT DISTINCT n.id, n.content, n.timestamp, n.author_pubkey, n.kind,
		n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered, n.ingested_at
		FROM notes n JOIN note_tags t ON t.note_id = n.id
		WHERE t.tag IN (%s) AND n.kind = ? AND n.discovered = 0
		ORDER BY n.timestamp DESC, n.id DESC`, func(rows *sql.Rows) error {
		var row db.Note
		if err := rows.Scan(&row.ID, &row.Content, &row.Timestamp, &row.AuthorPubkey, &row.Kind,
			&row.RootID, &row.ParentID, &row.ParentAuthor, &row.RawEvent, &row.Discovered, &row.IngestedAt); err != nil {
			return err
		}
		notes = append(notes, noteFromRow(row))
		return nil
	}, int64(kind))
	if err != nil {
		_ = tx.Rollback()
		return combined, err
	}
	notes, err = r.attachTagsBatched(ctx, tx, notes)
	if err != nil {
		_ = tx.Rollback()
		return combined, err
	}
	combined.Notes, combined.MutedNotes, combined.MutedReasons = excludeMutedObservedBatched(ctx, q, r.localPubkey, notes)
	if err := tx.Commit(); err != nil {
		return combined, err
	}
	return combined, nil
}

// ListByAuthorAndTag is the shelf's tagged path: ListByTag's indexed
// junction lookup with the author conjunct added, same kind scoping and
// same ordering. Same deliberate tag-attach N+1 as ListByTag.
func (r *sqlNoteRepo) ListByAuthorAndTag(ctx context.Context, author, tag string, kind int) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesByAuthorAndTag(ctx, db.ListNotesByAuthorAndTagParams{
			AuthorPubkey: author,
			Tag:          tag,
			Kind:         int64(kind),
		})
		if err != nil {
			return err
		}
		notes, err = r.attachTagsToAll(ctx, q, notesFromRows(rows))
		return err
	})
	return r.excludeMuted(ctx, notes), err
}

// CountPostsPerTag is the tag census (ui-rework ticket 10): one GROUP
// BY over the note_tags junction, kind-scoped, substring-filtered for
// the tag browser's search — a fragment matches anywhere in the tag
// ("lang" finds golang), which is what a search field means. No
// per-row attach, no N+1 — the census is a pure aggregate, unlike
// every List method above it.
func (r *sqlNoteRepo) CountPostsPerTag(ctx context.Context, kind int, prefix string) ([]repository.TagCount, error) {
	var counts []repository.TagCount
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.CountPostsPerTag(ctx, db.CountPostsPerTagParams{
			Kind: int64(kind),
			Tag:  "%" + prefix + "%",
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			counts = append(counts, repository.TagCount{Tag: row.Tag, Count: int(row.N)})
		}
		return nil
	})
	return counts, err
}

// TrendingPostsPerTag is the recency-windowed census (feed tailoring):
// same GROUP BY over the note_tags junction as CountPostsPerTag, plus
// a unix-seconds floor on the note's timestamp, busiest-in-window
// first, capped. Kind-scoped and ring-excluded for the same reasons
// the census is.
func (r *sqlNoteRepo) TrendingPostsPerTag(ctx context.Context, kind int, sinceUnix int64, limit int) ([]repository.TagCount, error) {
	if limit <= 0 {
		limit = 20
	}
	var counts []repository.TagCount
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.CountPostsPerTagSince(ctx, db.CountPostsPerTagSinceParams{
			Kind:      int64(kind),
			Timestamp: sinceUnix,
			Limit:     int64(limit),
		})
		if err != nil {
			return err
		}
		for _, row := range rows {
			counts = append(counts, repository.TagCount{Tag: row.Tag, Count: int(row.N)})
		}
		return nil
	})
	return counts, err
}

// TrendingObjects is the objects feature's census (objects spec): two
// GROUP BYs — links over the note_urls junction, media hashes over the
// media module's attachment evidence — merged busiest-first across both
// kinds, capped. The per-kind queries each cap at limit, so the merge
// can hold up to 2x limit before the final cap; sorting is stable on
// the value tiebreak so both queries' own orders survive a merge of
// equal counts. Blocked objects are flagged here, not dropped — the
// census carries the strike as data, the same shadow the tag census
// carries, so every consumer excludes or strikes from one read.
func (r *sqlNoteRepo) TrendingObjects(ctx context.Context, kind int, sinceUnix int64, limit int) ([]repository.ObjectCount, error) {
	if limit <= 0 {
		limit = 20
	}
	var counts []repository.ObjectCount
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		urlRows, err := q.CountPostsPerURLSince(ctx, db.CountPostsPerURLSinceParams{
			Kind:      int64(kind),
			Timestamp: sinceUnix,
			Limit:     int64(limit),
		})
		if err != nil {
			return err
		}
		hashRows, err := q.CountPostsPerSHA256Since(ctx, db.CountPostsPerSHA256SinceParams{
			Kind:      int64(kind),
			Timestamp: sinceUnix,
			Limit:     int64(limit),
		})
		if err != nil {
			return err
		}
		blockedRows, err := q.ListBlockedObjects(ctx)
		if err != nil {
			return err
		}
		blocked := make(map[repository.ObjectRef]struct{}, len(blockedRows))
		for _, row := range blockedRows {
			blocked[repository.ObjectRef{Kind: row.Kind, Value: row.Value}] = struct{}{}
		}
		counts = make([]repository.ObjectCount, 0, len(urlRows)+len(hashRows))
		for _, row := range urlRows {
			counts = append(counts, repository.ObjectCount{Ref: repository.ObjectRef{Kind: "url", Value: row.Url}, Count: int(row.N)})
		}
		for _, row := range hashRows {
			counts = append(counts, repository.ObjectCount{Ref: repository.ObjectRef{Kind: "sha256", Value: row.Sha256}, Count: int(row.N)})
		}
		sort.SliceStable(counts, func(i, j int) bool {
			if counts[i].Count != counts[j].Count {
				return counts[i].Count > counts[j].Count
			}
			if counts[i].Ref.Kind != counts[j].Ref.Kind {
				return counts[i].Ref.Kind < counts[j].Ref.Kind
			}
			return counts[i].Ref.Value < counts[j].Ref.Value
		})
		if len(counts) > limit {
			counts = counts[:limit]
		}
		for i := range counts {
			if _, bad := blocked[counts[i].Ref]; bad {
				counts[i].Blocked = true
			}
		}
		return nil
	})
	return counts, err
}

// ListByObjectObserved is the object feed slice (objects spec): one
// object's held kind-scoped notes, newest first, with the mute-filter
// evidence attached — the ObservedNotes contract ListByTagObserved
// keeps, so the object slice rides the same feed predicates as every
// tag slice. The media half joins the media module's attachment
// evidence, whose orphan rows (evidence outliving its note) the join
// itself drops.
func (r *sqlNoteRepo) ListByObjectObserved(ctx context.Context, kind int, obj repository.ObjectRef) (repository.ObservedNotes, error) {
	if !obj.Valid() {
		return repository.ObservedNotes{}, fmt.Errorf("list by object: kind must be url or sha256 with a non-empty value")
	}
	var observed repository.ObservedNotes
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		// The block verdict's slice-side gate: a blocked object's slice
		// is empty, enforced at the one read every caller shares. The
		// census flags the same verdict as data; this empties the
		// slice. No error — an empty slice is the verdict's shape, not
		// a failure.
		blockedCount, err := q.IsObjectBlocked(ctx, db.IsObjectBlockedParams{Kind: obj.Kind, Value: obj.Value})
		if err != nil {
			return err
		}
		if blockedCount > 0 {
			return nil
		}
		var rows []db.Note
		switch obj.Kind {
		case "url":
			rows, err = q.ListNotesByURL(ctx, db.ListNotesByURLParams{Url: obj.Value, Kind: int64(kind)})
		case "sha256":
			rows, err = q.ListNotesBySHA256(ctx, db.ListNotesBySHA256Params{Sha256: obj.Value, Kind: int64(kind)})
		}
		if err != nil {
			return err
		}
		notes, err := r.attachTagsToAll(ctx, q, notesFromRows(rows))
		if err != nil {
			return err
		}
		observed.Notes, observed.MutedNotes, observed.MutedReasons = excludeMutedObserved(ctx, q, r.localPubkey, notes)
		return nil
	})
	return observed, err
}

// --- Blocked objects (the objects feature, grilling Q10) ---

// BlockObject records the device-local reference verdict: strike this
// object from the census and empty its feed slice. No purge, no ingest
// gate — a blocked object is a reference verdict, not a topic verdict,
// and posts carrying it stay governed by their own post-level verdicts.
func (r *sqlNoteRepo) BlockObject(ctx context.Context, obj repository.ObjectRef) error {
	if !obj.Valid() {
		return fmt.Errorf("block object: kind must be url or sha256 with a non-empty value")
	}
	return r.q.BlockObject(ctx, db.BlockObjectParams{Kind: obj.Kind, Value: obj.Value})
}

// UnblockObject removes the verdict. Lossy like UnblockTag by the same
// reasoning: nothing was deleted, so nothing needs restoring — the
// census row simply counts again.
func (r *sqlNoteRepo) UnblockObject(ctx context.Context, obj repository.ObjectRef) error {
	if !obj.Valid() {
		return fmt.Errorf("unblock object: kind must be url or sha256 with a non-empty value")
	}
	return r.q.UnblockObject(ctx, db.UnblockObjectParams{Kind: obj.Kind, Value: obj.Value})
}

// ListBlockedObjects returns every blocked object, most recently
// blocked first.
func (r *sqlNoteRepo) ListBlockedObjects(ctx context.Context) ([]repository.BlockedObject, error) {
	rows, err := r.q.ListBlockedObjects(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.BlockedObject, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.BlockedObject{
			Ref:       repository.ObjectRef{Kind: row.Kind, Value: row.Value},
			BlockedAt: row.BlockedAt,
		})
	}
	return out, nil
}

// excludeMuted drops rows whose author is muted (block-and-report
// ticket 01). The feed-level teeth, Go-side by judgement call: the
// blocked-tag precedent purges at write time because a topic verdict
// arrives before the note does (the tag rides the note), but a mute is
// a standing person verdict whose target set must apply to rows
// already held AND still arrive, while the queries above share one
// sqlc shape per read -- a JOIN blocked_people per query would mean
// regenerating every List variant this store answers. The Go-side pass
// runs after attachTagsToAll inside the same tx-acquired slice, so a
// concurrent Mute cannot tear a feed: the read holds a snapshot, and
// the next feed query excludes the new mute. Nil localPubkey (module
// tests) is inert, matching the write gate.
func (r *sqlNoteRepo) excludeMuted(ctx context.Context, notes []network.Note) []network.Note {
	visible, _, _ := excludeMutedObserved(ctx, r.q, r.localPubkey, notes)
	return visible
}

// excludeMutedObserved also returns removed rows so a multi-member feed can
// apply its own predicates before counting distinct hidden notes. The feed
// response carries only their count, never the muted authors' content.
// It is the read pass that removes the reading
// verdicts' held rows and names what removed each one (the wire's
// hidden-entries contract): 'person' for the author mute, 'tag' for a
// muted tag, 'cross' for the (author, tag) mute — the feed's hidden
// section renders the reason beside the undo, which only the pass that
// applied the exclusion knows.
func excludeMutedObserved(ctx context.Context, q *db.Queries, localPubkey string, notes []network.Note) ([]network.Note, []network.Note, map[string]repository.HiddenReason) {
	if localPubkey == "" || len(notes) == 0 {
		return notes, nil, nil
	}
	out := notes[:0]
	var hidden []network.Note
	reasons := make(map[string]repository.HiddenReason, len(notes))
	for _, n := range notes {
		author := n.Author.Node.Pubkey
		own := author == localPubkey
		muted := false
		reason := repository.HiddenReason{Kind: "person"}
		if !own && author != "" {
			count, err := q.IsPersonBlocked(ctx, author)
			muted = err == nil && count > 0
		}
		// The tag reading verdicts (block-and-report ticket 03): a
		// muted tag on the note, or the (author, tag) mute cross. Held
		// rows leave the visible page into the same hidden bucket the
		// person mute feeds, so the transparency count stays one
		// number per hidden note no matter which verdict removed it.
		// The own-content exception is the same one the person check
		// keeps and the gate enforces: one's own posts are not the
		// collateral of one's own verdict. Fail-open on a store error,
		// the same direction the person check reads.
		if !muted && !own {
			mutedTags, err := q.IsTagMutedForNote(ctx, n.ID)
			if err == nil && len(mutedTags) > 0 {
				muted = true
				reason = repository.HiddenReason{Kind: "tag", Tag: mutedTags[0]}
			}
		}
		if !muted && !own && author != "" {
			mutedCross, err := q.IsAuthorTagMutedForNote(ctx, db.IsAuthorTagMutedForNoteParams{
				AuthorPubkey: author,
				NoteID:       n.ID,
			})
			if err == nil && len(mutedCross) > 0 {
				muted = true
				reason = repository.HiddenReason{Kind: "cross", Tag: mutedCross[0]}
			}
		}
		if muted {
			hidden = append(hidden, n)
			reasons[n.ID] = reason
			continue
		}
		out = append(out, n)
	}
	return out, hidden, reasons
}

// excludeMutedObservedBatched is the tag feed's constant-query equivalent of
// excludeMutedObserved. The three standing verdict sets are read once in the
// same transaction as the notes and their tags, preserving both snapshot
// consistency and the person > tag > author/tag reason precedence.
func excludeMutedObservedBatched(ctx context.Context, q *db.Queries, localPubkey string, notes []network.Note) ([]network.Note, []network.Note, map[string]repository.HiddenReason) {
	if localPubkey == "" || len(notes) == 0 {
		return notes, nil, nil
	}
	blockedPeople, err := q.ListBlockedPeople(ctx)
	if err != nil {
		return excludeMutedObserved(ctx, q, localPubkey, notes)
	}
	mutedTagRows, err := q.ListMutedTags(ctx)
	if err != nil {
		return excludeMutedObserved(ctx, q, localPubkey, notes)
	}
	crossRows, err := q.ListAuthorTagVerdicts(ctx)
	if err != nil {
		return excludeMutedObserved(ctx, q, localPubkey, notes)
	}
	people := make(map[string]bool, len(blockedPeople))
	for _, pubkey := range blockedPeople {
		people[pubkey] = true
	}
	tags := make(map[string]bool, len(mutedTagRows))
	for _, tag := range mutedTagRows {
		tags[tag] = true
	}
	cross := make(map[string]map[string]bool)
	for _, row := range crossRows {
		if row.Verdict != "mute" {
			continue
		}
		if cross[row.AuthorPubkey] == nil {
			cross[row.AuthorPubkey] = map[string]bool{}
		}
		cross[row.AuthorPubkey][row.Tag] = true
	}
	out := notes[:0]
	var hidden []network.Note
	reasons := make(map[string]repository.HiddenReason, len(notes))
	for _, n := range notes {
		author := n.Author.Node.Pubkey
		own := author == localPubkey
		muted := !own && author != "" && people[author]
		reason := repository.HiddenReason{Kind: "person"}
		if !muted && !own {
			for _, tag := range n.Tags {
				if tags[tag] {
					muted = true
					reason = repository.HiddenReason{Kind: "tag", Tag: tag}
					break
				}
			}
		}
		if !muted && !own && author != "" {
			for _, tag := range n.Tags {
				if cross[author][tag] {
					muted = true
					reason = repository.HiddenReason{Kind: "cross", Tag: tag}
					break
				}
			}
		}
		if muted {
			hidden = append(hidden, n)
			reasons[n.ID] = reason
			continue
		}
		out = append(out, n)
	}
	return out, hidden, reasons
}

// ListByRoot is a comment thread's storage (ticket 11): every note whose
// root_id is rootID — a comment at any nesting depth, regardless of which
// immediate parent it replies to — oldest first, the natural order for
// reading a discussion.
func (r *sqlNoteRepo) ListByRoot(ctx context.Context, rootID string) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesByRoot(ctx, sql.NullString{String: rootID, Valid: true})
		if err != nil {
			return err
		}
		notes, err = r.attachTagsToAll(ctx, q, notesFromRows(rows))
		return err
	})
	return notes, err
}

// DeleteByKindOutsideAuthors is the one-time firehose purge's storage:
// every note of kind whose author is not in authors (the caller
// guarantees self is in the set, so the SQL's NOT IN never sees an
// empty list — SQLite treats NOT IN over an empty set as always-true,
// which would delete everything of the kind). FK cascades clear
// note_tags and post_mentions rows referencing the removed notes.
// Executed raw, not through sqlc: the analyzer does not resolve a bind
// parameter inside json_each() (the query text is kept in
// queries/notes.sql for documentation), and the followed set's arity
// rules out a plain NOT IN placeholder list anyway.
func (r *sqlNoteRepo) DeleteByKindOutsideAuthors(ctx context.Context, kind int, authors []string) (int64, error) {
	if len(authors) == 0 {
		return 0, nil // never purge on an empty set; self is always a member
	}
	authorsJSON, err := json.Marshal(authors)
	if err != nil {
		return 0, fmt.Errorf("marshal authors: %w", err)
	}
	const q = "DELETE FROM notes WHERE kind = ? AND author_pubkey NOT IN (SELECT value FROM json_each(?))"
	// Top-level repo only (pool non-nil): the purge runs from the
	// composition root outside any WithTx scope, so there is no tx
	// branch — a nil pool here is a programming error, not a case to
	// silently skip.
	res, err := r.pool.ExecContext(ctx, q, kind, string(authorsJSON))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ─── discovery ring (implicit-endorsement ticket 05) ──────────────────────────

// SaveDiscoveryNote upserts a note into the discovery ring: Save's
// exact shape with the discovered flag set, so the ring's rows live in
// the same notes table as ordinary ingests (spec Q22 — existing
// rating/compass read paths evaluate strangers) while feeds and the
// retention pass exclude them by that flag.
// discoveryAuthorRingCap is the per-author share of the discovery ring
// (the xvd-stat fix, 2026-12-04): a stranger holds at most this many of
// the ring's rows no matter how loudly they post. The FFI layer's
// discoveryRingSize (150) is the ring's total budget; a quarter of it
// per voice means a flood can own a share but never the sample, and the
// picker's trending read keeps at least three other voices on offer.
// Mirrored in cmd/hyfae_ffi at the ring-size constant — the module layer
// cannot import cmd.
const discoveryAuthorRingCap = 37

func (r *sqlNoteRepo) SaveDiscoveryNote(ctx context.Context, note network.Note) error {
	// The per-author ring budget (the xvd-stat fix, 2026-12-04): one
	// account posting 90 near-identical blobs took 90 of the 150 ring
	// slots, and the interest picker's trending read — drawn from the
	// held corpus — then offered that one hashtag as the only choice.
	// The ring is a SAMPLE of the network's voices, not a volume
	// contest: once an author holds the per-author cap of ring rows,
	// their next post is skipped (not tombstoned, not an error — the
	// sample already carries this voice). The cap clears naturally as
	// older rows trim out, so a genuinely prolific-but-real author
	// re-enters as their old rows age past the ring window. Followed
	// authors never reach this path with the flag set (the follow flip
	// clears it), so this budgets strangers only — exactly the posture
	// the owner asked for.
	ringRows, countErr := r.q.CountDiscoveryRingByAuthor(ctx, note.Author.Node.Pubkey)
	if countErr != nil {
		return fmt.Errorf("ring budget count: %w", countErr)
	}
	if ringRows >= discoveryAuthorRingCap {
		return nil
	}
	// discovered records arrival provenance only. Pool membership derives from
	// the author's current relationship, exactly as for an ordinary Save.
	// The same gate as Save: a blocked tag excludes a stranger's sampled
	// post exactly as it excludes a followed author's — the verdict is
	// about the tag, not the arrival path.
	if tag, err := r.blockedTagFor(ctx, note.Tags, note.Author.Node.Pubkey); err != nil {
		return fmt.Errorf("blocked-tag gate: %w", err)
	} else if tag != "" {
		if err := r.q.SaveTombstone(ctx, db.SaveTombstoneParams{
			NoteID:     note.ID,
			BlockedTag: tag,
		}); err != nil {
			return fmt.Errorf("record blocked-tag tombstone: %w", err)
		}
		return repository.ErrBlockedTag
	}
	// The author-scoped store verdicts, the same tier order Save runs:
	// the block writes its tombstone and outranks the mute tier.
	if err := r.authorVerdictGate(ctx, note); err != nil {
		return err
	}
	// The muted-author half: no tombstone — a mute is a person
	// verdict, not a topic verdict, and the rescue-dialog flow does
	// not apply to it.
	if r.mutedAuthor(ctx, note.Author.Node.Pubkey) {
		return repository.ErrMutedAuthor
	}
	// The reading-tier verdicts (muted tag, muted author-tag cross):
	// refused without a tombstone, the same contract Save runs.
	if err := r.muteGate(ctx, note); err != nil {
		return err
	}
	var rootID, parentID, parentAuthor sql.NullString
	if note.ReplyTo != nil {
		rootID = sql.NullString{String: note.ReplyTo.Root, Valid: true}
		parentID = sql.NullString{String: note.ReplyTo.ID, Valid: true}
		parentAuthor = sql.NullString{String: note.ReplyTo.Author, Valid: true}
	}
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		arrivedAt := time.Now().UTC()
		if note.ArrivedAt != nil {
			arrivedAt = note.ArrivedAt.UTC()
		}
		if err := q.SaveDiscoveryNote(ctx, db.SaveDiscoveryNoteParams{
			ID:           note.ID,
			Content:      note.Content,
			Timestamp:    note.Timestamp.UTC().Unix(),
			AuthorPubkey: note.Author.Node.Pubkey,
			Kind:         int64(note.Kind),
			RootID:       rootID,
			ParentID:     parentID,
			ParentAuthor: parentAuthor,
			RawEvent:     note.Raw,
			IngestedAt:   arrivedAt.Unix(),
		}); err != nil {
			return err
		}
		if err := q.DeleteNoteTags(ctx, note.ID); err != nil {
			return err
		}
		for _, tag := range note.Tags {
			if err := q.AddNoteTag(ctx, db.AddNoteTagParams{NoteID: note.ID, Tag: tag}); err != nil {
				return err
			}
		}
		// URL objects (the objects feature): the note_urls junction is
		// written from the note's URL list the same way note_tags is
		// written from its tag list. The junction serves the SQL side
		// (census, object feed slices); the r tags the rows mirror stay
		// in raw_event, so the two cannot drift.
		if err := q.DeleteNoteURLs(ctx, note.ID); err != nil {
			return err
		}
		for _, link := range note.URLs {
			if err := q.AddNoteURL(ctx, db.AddNoteURLParams{NoteID: note.ID, Url: link}); err != nil {
				return err
			}
		}
		// First-seen record (moderation-standing ticket 01, ADR 0055
		// section 1): every content arrival path converges here — relay
		// subscription, fetch, backfill, and local publishes all Save —
		// so this is the chosen central seam for content kinds. The
		// non-content kinds record at their module handlers instead
		// (rating ingest, moderation ingest, dm unwrap); there is no
		// single dispatch seam that sees every arrival (Engine's
		// DeliverEvent lacks store access), and the monotonic upsert
		// makes duplicate or missed writes safe either way. Observation
		// time is the local receive clock, never the event's claimed
		// timestamp: the row records when THIS node first observed the
		// pubkey, and a wire-claimable stamp would let a backdated event
		// fake tenure. Delete/reingest never touches the row (keyed by
		// pubkey, only ever upserted).
		if err := q.RecordFirstSeen(ctx, db.RecordFirstSeenParams{
			Pubkey:    note.Author.Node.Pubkey,
			FirstSeen: time.Now().UTC().Unix(),
			LastSeen:  time.Now().UTC().Unix(),
			Kinds:     strconv.FormatInt(int64(note.Kind), 10),
		}); err != nil {
			return err
		}
		return nil
	})
	if err == nil && note.Kind == 1 && r.pools != nil {
		r.pools.refreshAfterMutation(ctx)
	}
	return err
}

// ListDiscoveryNotes is the discovery feed's storage: the ring, newest
// first, kind:1 only (spec Q20 — the sub samples posts, nothing else).
func (r *sqlNoteRepo) ListDiscoveryNotes(ctx context.Context) ([]network.Note, error) {
	observed, err := r.ListDiscoveryNotesObserved(ctx)
	return observed.Notes, err
}

// ListDiscoveryNotesObserved is the discovery ring with mute-filter evidence.
func (r *sqlNoteRepo) ListDiscoveryNotesObserved(ctx context.Context) (repository.ObservedNotes, error) {
	var observed repository.ObservedNotes
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListDiscoveryNotes(ctx)
		if err != nil {
			return err
		}
		notes, err := r.attachTagsToAll(ctx, q, notesFromRows(rows))
		if err != nil {
			return err
		}
		observed.Notes, observed.MutedNotes, observed.MutedReasons = excludeMutedObserved(ctx, q, r.localPubkey, notes)
		return nil
	})
	return observed, err
}

// TrimDiscoveryRing keeps the newest keep discovery rows and deletes
// the rest. No protection rules (spec Q20): the ring is a bounded
// sample by construction, and a note worth keeping is a note worth
// rating — rating protects ordinary rows, and a rated discovery row
// still deletes here by design; the rating's FK cascade is the same
// one every other note deletion takes.
func (r *sqlNoteRepo) TrimDiscoveryRing(ctx context.Context, keep int) (int64, error) {
	return r.q.TrimDiscoveryRing(ctx, int64(keep))
}

// ClearDiscoveryForAuthor is the follow flip: a followed author's
// sampled posts become first-class followed-author notes, so the ring
// stops owning their lifetime (the follow module's listener fires
// this on every add).
func (r *sqlNoteRepo) ClearDiscoveryForAuthor(ctx context.Context, pubkey string) (int64, error) {
	return r.q.ClearDiscoveryForAuthor(ctx, pubkey)
}

// ─── moderation labels (ticket 14) ────────────────────────────────────────────
// SaveLabel upserts labeler's current label on a post, guarded by
// created_at so a stale replay cannot flip a newer label back — the
// same one-row-per-judge guard wiki_endorsements carries.
func (r *sqlNoteRepo) SaveLabel(ctx context.Context, l repository.PostLabel) error {
	return r.q.UpsertPostLabel(ctx, db.UpsertPostLabelParams{
		PostID:        l.PostID,
		LabelerPubkey: l.LabelerPubkey,
		Namespace:     l.Namespace,
		Value:         l.Value,
		Reason:        l.Reason,
		CreatedAt:     l.CreatedAt,
		EventID:       l.EventID,
	})
}

// ListLabels returns every labeler's current label on one post, oldest
// first. Trust weighting is deliberately not SQL's job: the read paths
// weight these rows by their own WoT view.
func (r *sqlNoteRepo) ListLabels(ctx context.Context, postID string) ([]repository.PostLabel, error) {
	rows, err := r.q.ListPostLabels(ctx, postID)
	return postLabelsFromRows(rows), err
}

// Batched label, vote, and person-label reads share this bounded plain-IN
// implementation. noteIDBatchSize stays below SQLite's variable limit and avoids
// the json_each temp b-tree that caused disk-I/O failures on WASM.
const noteIDBatchSize = 500

type queryContexter interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

// queryNoteIDBatch runs one exact batch query per noteIDBatchSize ids. query
// must contain one %s placeholder for the generated IN-list placeholders.
func queryNoteIDBatch(ctx context.Context, pool queryContexter, ids []string, query string, scan func(*sql.Rows) error, extraArgs ...any) error {
	for start := 0; start < len(ids); start += noteIDBatchSize {
		end := min(start+noteIDBatchSize, len(ids))
		batch := ids[start:end]
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(batch)), ",")
		args := make([]any, 0, len(batch)+len(extraArgs))
		for _, id := range batch {
			args = append(args, id)
		}
		args = append(args, extraArgs...)
		rows, err := pool.QueryContext(ctx, fmt.Sprintf(query, placeholders), args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			if err := scan(rows); err != nil {
				rows.Close()
				return err
			}
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	return nil
}

// CountAnnotationTagPosts is the tag census's label-side half
// (feature-gap ticket 04): one row per annotation:tag/<name> value and
// the count of distinct held posts carrying it.
func (r *sqlNoteRepo) CountAnnotationTagPosts(ctx context.Context) ([]repository.AnnotationTagCount, error) {
	rows, err := r.q.CountAnnotationTagPosts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.AnnotationTagCount, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.AnnotationTagCount{Tag: row.Tag, Count: int(row.PostCount)})
	}
	return out, nil
}

// ListPostLabelsByNamespaceValue is the community-tag feed's by-value
// read (feature-gap ticket 04): every standing label of one namespace
// carrying one value — the annotation:tag/<name> lookup the tag feed
// unions with its note_tags rows. Backed by idx_post_labels_value.
func (r *sqlNoteRepo) ListPostLabelsByNamespaceValue(ctx context.Context, namespace, value string) ([]repository.PostLabel, error) {
	rows, err := r.q.ListPostLabelsByNamespaceValue(ctx, db.ListPostLabelsByNamespaceValueParams{
		Namespace: namespace,
		Value:     value,
	})
	if err != nil {
		return nil, err
	}
	return postLabelsFromRows(rows), nil
}

func (r *sqlNoteRepo) ListLabelsForPosts(ctx context.Context, postIDs []string) ([]repository.PostLabel, error) {
	if len(postIDs) == 0 {
		return []repository.PostLabel{}, nil
	}
	out := make([]repository.PostLabel, 0)
	err := queryNoteIDBatch(ctx, r.pool, postIDs, `SELECT post_id, labeler_pubkey, namespace, value, reason, created_at
		FROM post_labels WHERE post_id IN (%s) ORDER BY created_at ASC, post_id ASC, labeler_pubkey ASC`,
		func(rows *sql.Rows) error {
			var row repository.PostLabel
			if err := rows.Scan(&row.PostID, &row.LabelerPubkey, &row.Namespace, &row.Value, &row.Reason, &row.CreatedAt); err != nil {
				return err
			}
			out = append(out, row)
			return nil
		})
	return out, err
}

// ListLabelsByPostAuthor returns every label whose target post was
// authored by authorPubkey, oldest first — the friend-flagged surface's
// per-friend iteration.
func (r *sqlNoteRepo) ListLabelsByPostAuthor(ctx context.Context, authorPubkey string) ([]repository.PostLabel, error) {
	rows, err := r.q.ListLabelsByPostAuthor(ctx, authorPubkey)
	return postLabelsFromRows(rows), err
}

// ─── person labels (block-and-report ticket 02) ───────────────────────────────
// SavePersonLabel upserts labeler's current label on one person, the
// same created_at stale-replay guard SaveLabel carries.
func (r *sqlNoteRepo) SavePersonLabel(ctx context.Context, l repository.PersonLabel) error {
	if err := r.q.UpsertPersonLabel(ctx, db.UpsertPersonLabelParams{
		SubjectPubkey: l.SubjectPubkey,
		LabelerPubkey: l.LabelerPubkey,
		Namespace:     l.Namespace,
		Value:         l.Value,
		Reason:        l.Reason,
		CreatedAt:     l.CreatedAt,
		EventID:       l.EventID,
	}); err != nil {
		return err
	}
	if r.asks != nil && r.localPubkey != l.SubjectPubkey {
		// The ask's reference rides the same fallback the ask's own id
		// uses: an agree-vote's derived label row carries no event id,
		// so the guard's non-empty requirement would reject the offer
		// outright (the "feed ask requires id" failure the
		// person-flag-inbox tests hit) — the composite key is the
		// addressable reference for such a row.
		return r.asks.Offer(ctx, repository.FeedAsk{
			ID:   personAskID(l.EventID, l.SubjectPubkey, l.LabelerPubkey, l.Namespace, l.Value),
			Kind: "person_flag",
			ReferenceID: func() string {
				if l.EventID != "" {
					return l.EventID
				}
				return personAskID("", l.SubjectPubkey, l.LabelerPubkey, l.Namespace, l.Value)
			}(),
			AskedAt:       l.CreatedAt,
			SubjectPubkey: l.SubjectPubkey, LabelerPubkey: l.LabelerPubkey,
			Namespace: l.Namespace, Value: l.Value, Reason: l.Reason,
		})
	}
	return nil
}

func personAskID(eventID, subject, labeler, namespace, value string) string {
	if eventID != "" {
		return "person:" + eventID
	}
	return "person:" + subject + ":" + labeler + ":" + namespace + ":" + value
}

// ListPersonLabels returns every labeler's current label on one
// person, oldest first — personFlags' raw material, trust-weighted by
// the caller like every label read.
func (r *sqlNoteRepo) ListPersonLabels(ctx context.Context, subjectPubkey string) ([]repository.PersonLabel, error) {
	rows, err := r.q.ListPersonLabels(ctx, subjectPubkey)
	return personLabelsFromRows(rows), err
}

// PersonLabelByEvent returns the canonical report behind one signed event id.
func (r *sqlNoteRepo) PersonLabelByEvent(ctx context.Context, eventID string) (repository.PersonLabel, error) {
	row, err := r.q.GetPersonLabelByEvent(ctx, eventID)
	if err != nil {
		return repository.PersonLabel{}, err
	}
	rows := personLabelsFromRows([]db.PersonLabel{row})
	if len(rows) == 0 {
		return repository.PersonLabel{}, repository.ErrNotFound
	}
	return rows[0], nil
}

func (r *sqlNoteRepo) ListPersonLabelsFor(ctx context.Context, subjectPubkeys []string) ([]repository.PersonLabel, error) {
	if len(subjectPubkeys) == 0 {
		return []repository.PersonLabel{}, nil
	}
	out := make([]repository.PersonLabel, 0)
	err := queryNoteIDBatch(ctx, r.pool, subjectPubkeys, `SELECT subject_pubkey, labeler_pubkey, namespace, value, reason, created_at, event_id
		FROM person_labels WHERE subject_pubkey IN (%s) ORDER BY created_at ASC`, func(rows *sql.Rows) error {
		var row repository.PersonLabel
		if err := rows.Scan(&row.SubjectPubkey, &row.LabelerPubkey, &row.Namespace, &row.Value,
			&row.Reason, &row.CreatedAt, &row.EventID); err != nil {
			return err
		}
		out = append(out, row)
		return nil
	})
	return out, err
}

// ListPersonLabelsWithValue is the person-label read that goes the other way
// round: by value, across every subject. A migration claim targets the new
// key, so the question "who claims to be me now?" cannot be asked of a subject
// this node already holds — see the repository method's comment for why no
// other label read has this shape.
func (r *sqlNoteRepo) ListPersonLabelsWithValue(ctx context.Context, value string) ([]repository.PersonLabel, error) {
	rows, err := r.q.ListPersonLabelsWithValue(ctx, value)
	return personLabelsFromRows(rows), err
}

// ListAllPersonLabels returns the flag inbox's raw material: every held
// person label, newest first, bounded by the caller. Trust and vote state
// are derived in the module.
func (r *sqlNoteRepo) ListAllPersonLabels(ctx context.Context, limit int64) ([]repository.PersonLabel, error) {
	rows, err := r.q.ListAllPersonLabels(ctx, limit)
	if err != nil {
		return nil, err
	}
	return personLabelsFromRows(rows), nil
}

// SavePersonFlagVote upserts the voter's current verdict on the original
// person-label event, with the same created_at stale-replay guard every
// other replaceable verdict carries.
func (r *sqlNoteRepo) SavePersonFlagVote(ctx context.Context, v repository.PersonFlagVote) error {
	agree := int64(0)
	if v.Agree {
		agree = 1
	}
	if err := r.q.UpsertPersonFlagVote(ctx, db.UpsertPersonFlagVoteParams{
		LabelEventID:  v.LabelEventID,
		LabelerPubkey: v.LabelerPubkey,
		Namespace:     v.Namespace,
		Value:         v.Value,
		VoterPubkey:   v.VoterPubkey,
		Agree:         agree,
		CreatedAt:     v.CreatedAt,
	}); err != nil {
		return err
	}
	if r.asks != nil && v.LabelEventID != "" && (r.localPubkey == "" || v.VoterPubkey == r.localPubkey) {
		return r.asks.Resolve(ctx, "person:"+v.LabelEventID)
	}
	return nil
}

// ListPersonFlagVotes returns every held verdict on one person-label event,
// oldest first.
func (r *sqlNoteRepo) ListPersonFlagVotes(ctx context.Context, labelEventID, labeler, namespace, value string) ([]repository.PersonFlagVote, error) {
	rows, err := r.q.ListPersonFlagVotesForFlag(ctx, db.ListPersonFlagVotesForFlagParams{
		LabelEventID:  labelEventID,
		LabelerPubkey: labeler,
		Namespace:     namespace,
		Value:         value,
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.PersonFlagVote, len(rows))
	for i, row := range rows {
		out[i] = repository.PersonFlagVote{
			LabelEventID:  row.LabelEventID,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			VoterPubkey:   row.VoterPubkey,
			Agree:         row.Agree != 0,
			CreatedAt:     row.CreatedAt,
		}
	}
	return out, nil
}

// personLabelsFromRows postLabelsFromRows' person sibling: one row shape,
// one conversion, shared by both person-label reads so a new column cannot be
// mapped by one and forgotten by the other.
func personLabelsFromRows(rows []db.PersonLabel) []repository.PersonLabel {
	out := make([]repository.PersonLabel, len(rows))
	for i, row := range rows {
		out[i] = repository.PersonLabel{
			SubjectPubkey: row.SubjectPubkey,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			Reason:        row.Reason,
			CreatedAt:     row.CreatedAt,
			EventID:       row.EventID,
		}
	}
	return out
}

// postLabelsFromRows maps sqlc's post-label rows — every post-label
// SELECT now selects the table's full column set (event_id joined it
// with the retraction registry, ticket 13), so sqlc reuses db.PostLabel
// itself as the row type and one mapping serves every read.
func postLabelsFromRows(rows []db.PostLabel) []repository.PostLabel {
	out := make([]repository.PostLabel, len(rows))
	for i, row := range rows {
		out[i] = repository.PostLabel{
			PostID:        row.PostID,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			Reason:        row.Reason,
			CreatedAt:     row.CreatedAt,
			EventID:       row.EventID,
		}
	}
	return out
}

// --- media labels (media-flags ticket 01) ---

func (r *sqlNoteRepo) SaveMediaLabel(ctx context.Context, l repository.MediaLabel) error {
	return r.q.UpsertMediaLabel(ctx, db.UpsertMediaLabelParams{
		Sha256:        l.SHA256,
		LabelerPubkey: l.LabelerPubkey,
		Namespace:     l.Namespace,
		Value:         l.Value,
		Reason:        l.Reason,
		CreatedAt:     l.CreatedAt,
		EventID:       l.EventID,
	})
}

// SaveURLLabel records one labeler's current label on one link object
// (the objects feature): the media label's latest-per-key upsert keyed
// by the normalized URL, with the same stale-replay guard.
func (r *sqlNoteRepo) SaveURLLabel(ctx context.Context, l repository.URLLabel) error {
	return r.q.UpsertURLLabel(ctx, db.UpsertURLLabelParams{
		Url:           l.URL,
		LabelerPubkey: l.LabelerPubkey,
		Namespace:     l.Namespace,
		Value:         l.Value,
		Reason:        l.Reason,
		CreatedAt:     l.CreatedAt,
		EventID:       l.EventID,
	})
}

// ListURLLabels returns every labeler's current label on one URL,
// oldest first.
func (r *sqlNoteRepo) ListURLLabels(ctx context.Context, url string) ([]repository.URLLabel, error) {
	rows, err := r.q.ListURLLabels(ctx, url)
	if err != nil {
		return nil, err
	}
	out := make([]repository.URLLabel, len(rows))
	for i, row := range rows {
		out[i] = repository.URLLabel{
			URL:           row.Url,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			Reason:        row.Reason,
			CreatedAt:     row.CreatedAt,
			EventID:       row.EventID,
		}
	}
	return out, nil
}

// --- Link previews (the objects feature, grilling Q11/Q12) ---

// previewCacheCap is the LRU cap the insert applies: the preview cache
// is bounded working-set, not an archive — beyond the cap the oldest
// rows go, and a re-visit simply refetches.
const previewCacheCap = 500

func (r *sqlNoteRepo) GetURLPreviews(ctx context.Context, urls []string) ([]repository.URLPreview, error) {
	if len(urls) == 0 {
		return []repository.URLPreview{}, nil
	}
	// json_each's bind is invisible to sqlc's analyzer — the established
	// raw-on-the-pool shape (the ReadSet discipline applies to feed
	// paths; a cache read tolerates a separate snapshot the same way
	// the label batches do).
	idsJSON, err := json.Marshal(urls)
	if err != nil {
		return nil, fmt.Errorf("preview cache: marshal urls: %w", err)
	}
	rows, err := r.pool.QueryContext(ctx, `SELECT url, title, description, image_url, failed, fetched_at
FROM url_previews WHERE url IN (SELECT value FROM json_each(?))`, idsJSON)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repository.URLPreview{}
	for rows.Next() {
		var p repository.URLPreview
		var failed int
		if err := rows.Scan(&p.URL, &p.Title, &p.Description, &p.ImageURL, &failed, &p.FetchedAt); err != nil {
			return nil, err
		}
		p.Failed = failed != 0
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *sqlNoteRepo) SaveURLPreview(ctx context.Context, p repository.URLPreview) error {
	return withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		if err := q.SaveURLPreview(ctx, db.SaveURLPreviewParams{
			Url:         p.URL,
			Title:       p.Title,
			Description: p.Description,
			ImageUrl:    p.ImageURL,
			Failed:      previewBoolToInt(p.Failed),
		}); err != nil {
			return err
		}
		return q.TrimURLPreviews(ctx, previewCacheCap)
	})
}

func previewBoolToInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func (r *sqlNoteRepo) ListMediaLabels(ctx context.Context, sha256 string) ([]repository.MediaLabel, error) {
	rows, err := r.q.ListMediaLabels(ctx, sha256)
	if err != nil {
		return nil, err
	}
	out := make([]repository.MediaLabel, len(rows))
	for i, row := range rows {
		out[i] = repository.MediaLabel{
			SHA256:        row.Sha256,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			Reason:        row.Reason,
			CreatedAt:     row.CreatedAt,
			EventID:       row.EventID,
		}
	}
	return out, nil
}

// ListMediaLabelsForHashes batches a whole feed page into one query. Kept
// raw like readSetSQL: sqlc cannot bind a parameter inside json_each().
const listMediaLabelsForHashesSQL = `SELECT sha256, labeler_pubkey, namespace, value, reason, created_at
FROM media_labels
WHERE sha256 IN (SELECT value FROM json_each(?))
ORDER BY created_at ASC, sha256 ASC, labeler_pubkey ASC`

func (r *sqlNoteRepo) ListMediaLabelsForHashes(ctx context.Context, hashes []string) ([]repository.MediaLabel, error) {
	if len(hashes) == 0 {
		return []repository.MediaLabel{}, nil
	}
	encoded, err := json.Marshal(hashes)
	if err != nil {
		return nil, fmt.Errorf("marshal media hashes: %w", err)
	}
	rows, err := r.pool.QueryContext(ctx, listMediaLabelsForHashesSQL, string(encoded))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]repository.MediaLabel, 0)
	for rows.Next() {
		var row repository.MediaLabel
		if err := rows.Scan(&row.SHA256, &row.LabelerPubkey, &row.Namespace, &row.Value, &row.Reason, &row.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ListContributionAdoptions reads three label stores in one ordinary SQL
// statement. Each correlated subquery selects only exact contributions the
// local user made, so no unrelated public labels become digest candidates.
const listContributionAdoptionsSQL = `SELECT kind, target_id, namespace, value, labeler_pubkey
FROM (
    SELECT 'post' AS kind, l.post_id AS target_id, l.namespace, l.value, l.labeler_pubkey
    FROM post_labels l
    WHERE EXISTS (
        SELECT 1 FROM post_labels own
        WHERE own.post_id = l.post_id AND own.namespace = l.namespace
          AND own.value = l.value AND own.labeler_pubkey = ?
    )
    UNION ALL
    SELECT 'person', l.subject_pubkey, l.namespace, l.value, l.labeler_pubkey
    FROM person_labels l
    WHERE EXISTS (
        SELECT 1 FROM person_labels own
        WHERE own.subject_pubkey = l.subject_pubkey AND own.namespace = l.namespace
          AND own.value = l.value AND own.labeler_pubkey = ?
    )
    UNION ALL
    SELECT 'media', l.sha256, l.namespace, l.value, l.labeler_pubkey
    FROM media_labels l
    WHERE EXISTS (
        SELECT 1 FROM media_labels own
        WHERE own.sha256 = l.sha256 AND own.namespace = l.namespace
          AND own.value = l.value AND own.labeler_pubkey = ?
    )
)
ORDER BY kind, target_id, namespace, value, labeler_pubkey`

func (r *sqlNoteRepo) ListContributionAdoptions(ctx context.Context, contributor string) ([]repository.ContributionAdoption, error) {
	if contributor == "" {
		return []repository.ContributionAdoption{}, nil
	}
	rows, err := r.pool.QueryContext(ctx, listContributionAdoptionsSQL, contributor, contributor, contributor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]repository.ContributionAdoption, 0)
	for rows.Next() {
		var row repository.ContributionAdoption
		if err := rows.Scan(&row.Kind, &row.TargetID, &row.Namespace, &row.Value, &row.LabelerPubkey); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// ─── mentions (shelf-mentions) ────────────────────────────────────────────────

func (r *sqlNoteRepo) SaveMention(ctx context.Context, mentioningID, mentionedID string) error {
	return r.q.SavePostMention(ctx, db.SavePostMentionParams{
		MentioningID: mentioningID,
		MentionedID:  mentionedID,
	})
}

// ListMentionsOf returns the mentioning side as fully-loaded notes (tags
// attached, one tx like every other note read). ListPostMentions is a
// LEFT JOIN by design (backfill can deliver a mention before the
// mentioning post); rows whose note this node has never ingested scan
// back with an invalid Timestamp and are dropped here — the backlinks
// surface renders held notes, never bare references, and counts the
// same set.

// SaveCheckVote upserts the voter's current verdict on one check. The
// agree flag travels as a Go bool and lands as SQLite's 0/1 — the
// no-boolean-type rule every flag-ish column follows.
func (r *sqlNoteRepo) SaveCheckVote(ctx context.Context, v repository.CheckVote) error {
	agree := int64(0)
	if v.Agree {
		agree = 1
	}
	return r.q.UpsertCheckVote(ctx, db.UpsertCheckVoteParams{
		PostID:      v.PostID,
		VoterPubkey: v.VoterPubkey,
		Target:      v.Target,
		CheckAuthor: v.CheckAuthor,
		Attacher:    v.Attacher,
		DTag:        v.DTag,
		Agree:       agree,
		CreatedAt:   v.CreatedAt,
	})
}

// ListCheckVotes returns every voter's current verdict on every check
// of one post, oldest first — the tally read's raw material.
func (r *sqlNoteRepo) ListCheckVotes(ctx context.Context, postID string) ([]repository.CheckVote, error) {
	rows, err := r.q.ListCheckVotesForPost(ctx, postID)
	if err != nil {
		return nil, err
	}
	out := make([]repository.CheckVote, len(rows))
	for i, row := range rows {
		out[i] = repository.CheckVote{
			PostID:      row.PostID,
			VoterPubkey: row.VoterPubkey,
			Target:      row.Target,
			CheckAuthor: row.CheckAuthor,
			Attacher:    row.Attacher,
			DTag:        row.DTag,
			Agree:       row.Agree != 0,
			CreatedAt:   row.CreatedAt,
		}
	}
	return out, nil
}

// ─── flag votes (subjective-logic ticket 14) ──────────────────────────────────

// SaveFlagVote upserts the voter's current verdict on one flag, the same
// created_at stale-replay guard SaveCheckVote carries.
func (r *sqlNoteRepo) SaveFlagVote(ctx context.Context, v repository.FlagVote) error {
	agree := int64(0)
	if v.Agree {
		agree = 1
	}
	return r.q.UpsertFlagVote(ctx, db.UpsertFlagVoteParams{
		PostID:        v.PostID,
		LabelerPubkey: v.LabelerPubkey,
		Namespace:     v.Namespace,
		Value:         v.Value,
		VoterPubkey:   v.VoterPubkey,
		Agree:         agree,
		CreatedAt:     v.CreatedAt,
	})
}

// ListFlagVotes returns every voter's current verdict on one flag,
// oldest first — retroactive voter-accuracy scoring's raw material.
func (r *sqlNoteRepo) ListFlagVotes(ctx context.Context, postID, labeler, namespace, value string) ([]repository.FlagVote, error) {
	rows, err := r.q.ListFlagVotesForFlag(ctx, db.ListFlagVotesForFlagParams{
		PostID:        postID,
		LabelerPubkey: labeler,
		Namespace:     namespace,
		Value:         value,
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.FlagVote, len(rows))
	for i, row := range rows {
		out[i] = repository.FlagVote{
			PostID:        row.PostID,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			VoterPubkey:   row.VoterPubkey,
			Agree:         row.Agree != 0,
			CreatedAt:     row.CreatedAt,
		}
	}
	return out, nil
}

// SaveLabelSuppression records one suppression; Delete re-enables.
// Ticket 12's local verdict, mirroring the mute table's locality.
func (r *sqlNoteRepo) SaveLabelSuppression(ctx context.Context, s repository.LabelSuppression) error {
	return r.q.SaveLabelSuppression(ctx, db.SaveLabelSuppressionParams{
		PostID:       s.PostID,
		Namespace:    s.Namespace,
		Value:        s.Value,
		SuppressedAt: s.SuppressedAt,
	})
}

func (r *sqlNoteRepo) DeleteLabelSuppression(ctx context.Context, postID, namespace, value string) error {
	return r.q.DeleteLabelSuppression(ctx, db.DeleteLabelSuppressionParams{
		PostID:    postID,
		Namespace: namespace,
		Value:     value,
	})
}

func (r *sqlNoteRepo) ListLabelSuppressionsForPost(ctx context.Context, postID string) ([]repository.LabelSuppression, error) {
	rows, err := r.q.ListLabelSuppressionsForPost(ctx, postID)
	if err != nil {
		return nil, err
	}
	out := make([]repository.LabelSuppression, len(rows))
	for i, row := range rows {
		out[i] = repository.LabelSuppression{
			PostID:       row.PostID,
			Namespace:    row.Namespace,
			Value:        row.Value,
			SuppressedAt: row.SuppressedAt,
		}
	}
	return out, nil
}

// SaveRetractedLabel records one kind:5 retraction by label event id;
// ON CONFLICT DO NOTHING keeps the first retraction authoritative.
// CoFlagStats is hand-written SQL, not sqlc: the generated query kept
// losing its trailing parameter (the analyzer's last-parameter quirk,
// hit twice while landing ticket 15 — the same reason the firehose
// purge is hand-written). The statistic itself is the co-rating
// heuristic's shape: posts both labelers flagged, and how many of
// those carry conflicting values.
func (r *sqlNoteRepo) CoFlagStats(ctx context.Context, labelerA, labelerB string) (int, int, error) {
	const query = `SELECT
    COUNT(*) AS co_rated,
    CAST(COALESCE(SUM(CASE WHEN a.value != b.value THEN 1 ELSE 0 END), 0) AS INTEGER) AS conflicts
FROM post_labels a
JOIN post_labels b ON a.post_id = b.post_id AND b.labeler_pubkey = ?
WHERE a.labeler_pubkey = ?`
	var coRated, conflicts int
	// Top-level repo only (pool non-nil), the firehose purge's rule: the
	// tally reads run outside any WithTx scope, so a nil pool here is a
	// programming error, not a case to silently skip.
	if r.pool == nil {
		return 0, 0, fmt.Errorf("co-flag stats require the top-level store")
	}
	if err := r.pool.QueryRowContext(ctx, query, labelerB, labelerA).Scan(&coRated, &conflicts); err != nil {
		return 0, 0, err
	}
	return coRated, conflicts, nil
}

func (r *sqlNoteRepo) SaveRetractedLabel(ctx context.Context, eventID, labeler string, retractedAt int64) error {
	return r.q.SaveRetractedLabel(ctx, db.SaveRetractedLabelParams{
		EventID:       eventID,
		LabelerPubkey: labeler,
		RetractedAt:   retractedAt,
	})
}

func (r *sqlNoteRepo) IsLabelRetracted(ctx context.Context, eventID string) (bool, error) {
	row, err := r.q.IsLabelRetracted(ctx, eventID)
	if err != nil {
		return false, err
	}
	return row > 0, nil
}

func (r *sqlNoteRepo) DeletePostLabelByEvent(ctx context.Context, eventID, labeler string) (int64, error) {
	return r.q.DeletePostLabelByEvent(ctx, db.DeletePostLabelByEventParams{
		EventID:       eventID,
		LabelerPubkey: labeler,
	})
}

func (r *sqlNoteRepo) DeleteMediaLabelByEvent(ctx context.Context, eventID, labeler string) (int64, error) {
	return r.q.DeleteMediaLabelByEvent(ctx, db.DeleteMediaLabelByEventParams{
		EventID:       eventID,
		LabelerPubkey: labeler,
	})
}

func (r *sqlNoteRepo) DeletePersonLabelByEvent(ctx context.Context, eventID, labeler string) (int64, error) {
	return r.q.DeletePersonLabelByEvent(ctx, db.DeletePersonLabelByEventParams{
		EventID:       eventID,
		LabelerPubkey: labeler,
	})
}

func (r *sqlNoteRepo) ListLabelSuppressions(ctx context.Context, limit int64) ([]repository.LabelSuppression, error) {
	rows, err := r.q.ListLabelSuppressions(ctx, limit)
	if err != nil {
		return nil, err
	}
	out := make([]repository.LabelSuppression, len(rows))
	for i, row := range rows {
		out[i] = repository.LabelSuppression{
			PostID:       row.PostID,
			Namespace:    row.Namespace,
			Value:        row.Value,
			SuppressedAt: row.SuppressedAt,
		}
	}
	return out, nil
}

// ListFlagVotesForPost returns every vote on one post across all flags,
// oldest first — ticket 09's read-time vote-to-row join reads this once
// per tally and dedupes voters per (namespace, value) in the module.
func (r *sqlNoteRepo) ListFlagVotesForPost(ctx context.Context, postID string) ([]repository.FlagVote, error) {
	rows, err := r.q.ListFlagVotesForPost(ctx, postID)
	if err != nil {
		return nil, err
	}
	out := make([]repository.FlagVote, len(rows))
	for i, row := range rows {
		out[i] = repository.FlagVote{
			PostID:        row.PostID,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			VoterPubkey:   row.VoterPubkey,
			Agree:         row.Agree != 0,
			CreatedAt:     row.CreatedAt,
		}
	}
	return out, nil
}

func (r *sqlNoteRepo) ListFlagVotesForPosts(ctx context.Context, postIDs []string) ([]repository.FlagVote, error) {
	if len(postIDs) == 0 {
		return []repository.FlagVote{}, nil
	}
	out := make([]repository.FlagVote, 0)
	err := queryNoteIDBatch(ctx, r.pool, postIDs, `SELECT post_id, labeler_pubkey, namespace, value, voter_pubkey, agree, created_at
		FROM flag_votes WHERE post_id IN (%s) ORDER BY created_at ASC`, func(rows *sql.Rows) error {
		var row repository.FlagVote
		var agree int64
		if err := rows.Scan(&row.PostID, &row.LabelerPubkey, &row.Namespace, &row.Value,
			&row.VoterPubkey, &agree, &row.CreatedAt); err != nil {
			return err
		}
		row.Agree = agree != 0
		out = append(out, row)
		return nil
	})
	return out, err
}

// ─── by-flagger label reads (moderation-ux ticket 06) ────────────────────────

// ListAllPostLabels returns the roster's whole-corpus read: every held
// post label, newest first, grouped by labeler in the module.
func (r *sqlNoteRepo) ListAllPostLabels(ctx context.Context) ([]repository.PostLabel, error) {
	rows, err := r.q.ListAllPostLabels(ctx)
	if err != nil {
		return nil, err
	}
	return postLabelsFromRows(rows), nil
}

// ListPostLabelsByLabeler returns one flagger's held post labels, newest
// first — the flagger detail view's post half.
func (r *sqlNoteRepo) ListPostLabelsByLabeler(ctx context.Context, labelerPubkey string) ([]repository.PostLabel, error) {
	rows, err := r.q.ListPostLabelsByLabeler(ctx, labelerPubkey)
	if err != nil {
		return nil, err
	}
	return postLabelsFromRows(rows), nil
}

// ListPersonLabelsByLabeler returns one flagger's held person labels,
// newest first — the detail view's person half.
func (r *sqlNoteRepo) ListPersonLabelsByLabeler(ctx context.Context, labelerPubkey string) ([]repository.PersonLabel, error) {
	rows, err := r.q.ListPersonLabelsByLabeler(ctx, labelerPubkey)
	if err != nil {
		return nil, err
	}
	return personLabelsFromRows(rows), nil
}

// ListMediaLabelsByLabeler returns one flagger's held media labels,
// newest first — the detail view's media half.
func (r *sqlNoteRepo) ListMediaLabelsByLabeler(ctx context.Context, labelerPubkey string) ([]repository.MediaLabel, error) {
	rows, err := r.q.ListMediaLabelsByLabeler(ctx, labelerPubkey)
	if err != nil {
		return nil, err
	}
	out := make([]repository.MediaLabel, len(rows))
	for i, row := range rows {
		out[i] = repository.MediaLabel{
			SHA256:        row.Sha256,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			Reason:        row.Reason,
			CreatedAt:     row.CreatedAt,
			EventID:       row.EventID,
		}
	}
	return out, nil
}

// ListAllMediaLabels returns the roster's whole-corpus media read:
// every held media label, newest first, grouped by labeler in the module.
func (r *sqlNoteRepo) ListAllMediaLabels(ctx context.Context) ([]repository.MediaLabel, error) {
	rows, err := r.q.ListAllMediaLabels(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.MediaLabel, len(rows))
	for i, row := range rows {
		out[i] = repository.MediaLabel{
			SHA256:        row.Sha256,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			Reason:        row.Reason,
			CreatedAt:     row.CreatedAt,
			EventID:       row.EventID,
		}
	}
	return out, nil
}

// ListOwnFlagVotesByLabeler returns this viewer's current verdicts on
// every held post flag by one labeler — the detail view's own-vote
// column, one query instead of one per flag.
func (r *sqlNoteRepo) ListOwnFlagVotesByLabeler(ctx context.Context, voterPubkey, labelerPubkey string) ([]repository.FlagVote, error) {
	rows, err := r.q.ListOwnFlagVotesByLabeler(ctx, db.ListOwnFlagVotesByLabelerParams{
		VoterPubkey:   voterPubkey,
		LabelerPubkey: labelerPubkey,
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.FlagVote, len(rows))
	for i, row := range rows {
		out[i] = repository.FlagVote{
			PostID:        row.PostID,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			VoterPubkey:   row.VoterPubkey,
			Agree:         row.Agree != 0,
			CreatedAt:     row.CreatedAt,
		}
	}
	return out, nil
}

// ListOwnPersonFlagVotesByLabeler is ListOwnFlagVotesByLabeler's
// person-targeted sibling, anchored on the original label event id.
func (r *sqlNoteRepo) ListOwnPersonFlagVotesByLabeler(ctx context.Context, voterPubkey, labelerPubkey string) ([]repository.PersonFlagVote, error) {
	rows, err := r.q.ListOwnPersonFlagVotesByLabeler(ctx, db.ListOwnPersonFlagVotesByLabelerParams{
		VoterPubkey:   voterPubkey,
		LabelerPubkey: labelerPubkey,
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.PersonFlagVote, len(rows))
	for i, row := range rows {
		out[i] = repository.PersonFlagVote{
			LabelEventID:  row.LabelEventID,
			LabelerPubkey: row.LabelerPubkey,
			Namespace:     row.Namespace,
			Value:         row.Value,
			VoterPubkey:   row.VoterPubkey,
			Agree:         row.Agree != 0,
			CreatedAt:     row.CreatedAt,
		}
	}
	return out, nil
}

// ─── mentions (shelf-mentions) ────────────────────────────────────────────────

// ListMentionsOf returns the mentioning side as fully-loaded notes (tags
// attached, one tx like every other note read). ListPostMentions is a
// LEFT JOIN by design (backfill can deliver a mention before the
// mentioning post); rows whose note this node has never ingested scan
// back with an invalid Timestamp and are dropped here — the backlinks
// surface renders held notes, never bare references, and counts the
// same set.
func (r *sqlNoteRepo) ListMentionsOf(ctx context.Context, postID string) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListPostMentions(ctx, postID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if !row.Timestamp.Valid {
				continue
			}
			n, err := attachTags(ctx, q, noteFromRow(db.Note{
				ID:           row.MentioningID,
				Content:      row.Content.String,
				Timestamp:    row.Timestamp.Int64,
				AuthorPubkey: row.AuthorPubkey.String,
				Kind:         row.Kind.Int64,
				RootID:       row.RootID,
				ParentID:     row.ParentID,
				ParentAuthor: row.ParentAuthor,
				RawEvent:     row.RawEvent,
			}))
			if err != nil {
				return err
			}
			notes = append(notes, n)
		}
		return nil
	})
	return notes, err
}

// ─── language editions (i18n ticket 04) ────────────────────────────────────────

func (r *sqlNoteRepo) SaveEdition(ctx context.Context, editionID, originalID string) error {
	return r.q.SavePostEdition(ctx, db.SavePostEditionParams{
		EditionID:  editionID,
		OriginalID: originalID,
	})
}

// ─── note origins (i18n ticket 08) ─────────────────────────────────────────────

// SaveOrigins records the relays a note was observed on, one idempotent
// row per (note, relay): the pump's delivery loop calls it with n.SeenOn
// before the note's event reaches the engine, so relay provenance —
// local observation metadata the note's own storage never carried —
// survives into a table the edition fetch can seed its RelayHints from
// (ticket 05 scope 3's recorded refinement). No gate, no delete: seen
// is seen, and both sides of the row outlive their referents by design
// (see note_origins in schema.sql).
func (r *sqlNoteRepo) SaveOrigins(ctx context.Context, noteID string, relayIDs []string) error {
	// One transaction for the whole set: a failure mid-loop used to
	// persist the earlier origins and drop the rest — a partial
	// relay-provenance set the edition fetch would silently seed its
	// RelayHints from. The rows are idempotent and the pump re-delivers,
	// so all-or-nothing is strictly the more honest shape.
	return withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		for _, relayID := range relayIDs {
			if relayID == "" {
				continue
			}
			if err := q.SaveNoteOrigins(ctx, db.SaveNoteOriginsParams{
				NoteID:  noteID,
				RelayID: relayID,
			}); err != nil {
				return fmt.Errorf("save note origin: %w", err)
			}
		}
		return nil
	})
}

// OriginsFor answers the relays a note was observed on, most recent
// first — the RelayHints seed for the edition sibling fetch. An
// unknown note answers empty, never an error: no origins is the
// pre-ticket state and every caller degrades to its existing plan.
func (r *sqlNoteRepo) OriginsFor(ctx context.Context, noteID string) ([]string, error) {
	return r.q.ListNoteOrigins(ctx, noteID)
}

// EditionGroup walks the connected component of edition edges around
// id: BFS over both directions of every edge (an edition points at its
// original; the group read must also walk originals' other editions,
// and an edition-of-an-edition is reached from either side). Over
// held notes only — the edge query INNER JOINs notes, so a row whose
// edition this node never ingested is invisible here, and the start
// note itself is loaded once at the top (an unknown id answers empty,
// never an error: the module op's every-absence-is-empty contract).
// Oldest first, so the caller does not have to sort.
func (r *sqlNoteRepo) EditionGroup(ctx context.Context, id string) ([]network.Note, error) {
	var out []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		// The start note; absent means an empty group, not an error.
		start, err := q.GetNote(ctx, id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		seen := map[string]bool{id: true}
		originalsByEdition := map[string][]string{}
		queue := []string{id}
		var members []editionMember
		members = append(members, editionMember{note: noteFromRow(start), ts: start.Timestamp})

		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]

			// Downward: every held edition of the current note.
			editions, err := q.ListEditionsOf(ctx, current)
			if err != nil {
				return err
			}
			for _, row := range editions {
				originalsByEdition[row.EditionID] = append(originalsByEdition[row.EditionID], current)
				if seen[row.EditionID] {
					continue
				}
				seen[row.EditionID] = true
				queue = append(queue, row.EditionID)
				n := noteFromRow(db.Note{
					ID:           row.EditionID,
					Content:      row.Content,
					Timestamp:    row.Timestamp,
					AuthorPubkey: row.AuthorPubkey,
					Kind:         row.Kind,
					RootID:       row.RootID,
					ParentID:     row.ParentID,
					ParentAuthor: row.ParentAuthor,
					RawEvent:     row.RawEvent,
				})
				if n, err = attachTags(ctx, q, n); err != nil {
					return err
				}
				members = append(members, editionMember{note: n, ts: row.Timestamp})
			}

			// Upward: every original this note translates, when we
			// hold it. An edition naming two originals is two rows
			// (the PK is per-pair), so the hop is a list, not a
			// single id — the walk stays a connected-component
			// traversal. An edition row whose original is gone was
			// cascade-deleted, so a missing row here is simply "no
			// parent hop".
			originals, err := q.EditionPointsAt(ctx, current)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			for _, original := range originals {
				originalsByEdition[current] = append(originalsByEdition[current], original)
				if seen[original] {
					continue
				}
				seen[original] = true
				queue = append(queue, original)
				parent, err := q.GetNote(ctx, original)
				if err != nil {
					if errors.Is(err, sql.ErrNoRows) {
						// The upward hop named an original we do not
						// hold (the edge row survived its note's
						// deletion by design): not a group member.
						continue
					}
					return err
				}
				n := noteFromRow(parent)
				if n, err = attachTags(ctx, q, n); err != nil {
					return err
				}
				members = append(members, editionMember{note: n, ts: parent.Timestamp})
			}
		}

		// Oldest first. Equal-second timestamps use distance from originals so
		// parent/child chains retain their actual order, independent of which member
		// started the walk and independent of event-ID hashes.
		levels := map[string]int{}
		var level func(string, map[string]bool) int
		level = func(noteID string, visiting map[string]bool) int {
			if known, ok := levels[noteID]; ok {
				return known
			}
			if visiting[noteID] {
				return 0 // malformed cycles fall back to the ID tie-break below
			}
			visiting[noteID] = true
			defer delete(visiting, noteID)
			result := 0
			for _, original := range originalsByEdition[noteID] {
				if !seen[original] {
					continue
				}
				if candidate := level(original, visiting) + 1; candidate > result {
					result = candidate
				}
			}
			levels[noteID] = result
			return result
		}
		for _, member := range members {
			level(member.note.ID, map[string]bool{})
		}
		sort.Slice(members, func(i, j int) bool {
			if members[i].ts != members[j].ts {
				return members[i].ts < members[j].ts
			}
			if levels[members[i].note.ID] != levels[members[j].note.ID] {
				return levels[members[i].note.ID] < levels[members[j].note.ID]
			}
			return members[i].note.ID < members[j].note.ID
		})
		for _, m := range members {
			out = append(out, m.note)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// editionMember is one group member plus its raw unix timestamp for
// ordering (Timestamp on the note is a time.Time; comparing int64s is
// the cheap, obviously-correct form here).
type editionMember struct {
	note network.Note
	ts   int64
}

// ─── tag-value queries (i18n ticket 05) ────────────────────────────────────────

// notesReferencingSQL is the #e local match, run raw rather than through
// sqlc: the analyzer does not resolve a bind parameter inside json_each()
// (the same shape DeleteByKindOutsideAuthors works around; the query text
// lives in queries/editions.sql for documentation). Every held note with
// an edge - edition OR mention - pointing at any of the ids. The json
// list never contains the empty string (QueryByTagValues drops those),
// so json_each is never handed the empty-array edge case.
const notesReferencingSQL = `SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind, n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered
FROM (
    SELECT edition_id AS src FROM post_editions WHERE original_id IN (SELECT value FROM json_each(?))
    UNION
    SELECT mentioning_id AS src FROM post_mentions WHERE mentioned_id IN (SELECT value FROM json_each(?))
) edges
JOIN notes n ON n.id = edges.src
ORDER BY n.timestamp DESC`

// QueryByTagValues is the local half of network.Filter.TagValues: the
// tag-value queries a relay answers by index, answered from what this
// node holds. See the repository interface's own doc comment for the
// letter-by-letter contract - the load-bearing rule is that an
// unsupported letter is an explicit error, never a silent empty list.
//
// The per-letter reads are deliberately shaped by what is cheap and
// indexed: "l" and "d" have no column (the label and the d-tag live in
// the note's wire form only, re-derived on read - Lang's own rule), so
// those letters read the corpus (kind/author/time-scoped by the
// accompanying filter, discovery rows excluded, newest first) and
// match in Go; "e" walks the edge tables, which ARE the index. The
// corpus read for l/d is the sqlc-analyzer workaround's cousin: no
// json_each arity problem exists here, but a scalar LIKE over a JSON
// blob would be, so the match stays in Go where LangFromNoteRaw
// already parses.
func (r *sqlNoteRepo) QueryByTagValues(ctx context.Context, tagValues map[string][]string, filter network.Filter) ([]network.Note, error) {
	if len(tagValues) == 0 {
		return []network.Note{}, nil
	}

	switch letter, values := pickTagLetter(tagValues); letter {
	case "l":
		return r.queryByLang(ctx, values, filter)
	case "e":
		return r.queryByReferences(ctx, values, filter)
	case "d":
		return r.queryByDTag(ctx, values, filter)
	default:
		return nil, fmt.Errorf("notes: tag letter %q is not locally queryable (supported: e, l, d)", letter)
	}
}

// pickTagLetter normalizes the map to one letter: SQL-style multi-key
// filters would AND their keys, but every caller of this seam asks one
// question at a time (the wire's own dominant shape), and a map with
// several letters whose AND semantics were silently dropped would be a
// bug farm. One letter (deterministic order for the error message) or
// an explicit error naming the offending combination.
func pickTagLetter(tagValues map[string][]string) (string, []string) {
	letters := make([]string, 0, len(tagValues))
	for l := range tagValues {
		letters = append(letters, l)
	}
	sort.Strings(letters)
	if len(letters) == 0 {
		return "", nil
	}
	letter := letters[0]
	values := make([]string, 0, len(tagValues[letter]))
	for _, v := range tagValues[letter] {
		if v != "" {
			values = append(values, v)
		}
	}
	if len(values) == 0 {
		return "", nil
	}
	return letter, values
}

// corpusNotes reads the held-notes corpus under the accompanying
// filter's constraints (kinds, authors, since/until, the discovery-row
// exclusion), newest first - the read shape the l and d letters match
// against in Go.
func (r *sqlNoteRepo) corpusNotes(ctx context.Context, filter network.Filter) ([]network.Note, error) {
	var notes []network.Note
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotes(ctx)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.Discovered != 0 {
				continue
			}
			if len(filter.Kinds) > 0 && !slices.Contains(filter.Kinds, int(row.Kind)) {
				continue
			}
			if len(filter.Authors) > 0 && !slices.Contains(filter.Authors, row.AuthorPubkey) {
				continue
			}
			if !filter.Since.IsZero() && row.Timestamp < filter.Since.Unix() {
				continue
			}
			if !filter.Until.IsZero() && row.Timestamp > filter.Until.Unix() {
				continue
			}
			n, err := attachTags(ctx, q, noteFromRow(row))
			if err != nil {
				return err
			}
			notes = append(notes, n)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return notes, nil
}

// queryByLang answers the "l" letter: notes whose declared language is
// one of the values, lowercased on both sides (Lang is normalized at
// derivation, the values here follow the wire's own case-insensitivity
// by the same lowercase).
func (r *sqlNoteRepo) queryByLang(ctx context.Context, langs []string, filter network.Filter) ([]network.Note, error) {
	want := make(map[string]struct{}, len(langs))
	for _, l := range langs {
		want[strings.ToLower(l)] = struct{}{}
	}
	notes, err := r.corpusNotes(ctx, filter)
	if err != nil {
		return nil, err
	}
	var out []network.Note
	for _, n := range notes {
		if _, ok := want[n.Lang]; ok {
			out = append(out, n)
		}
	}
	return out, nil
}

// queryByDTag answers the "d" letter: notes whose parameterized-
// replaceable d-tag is one of the values, matched against the DTag
// re-derived from Raw (the label's own no-column rule).
func (r *sqlNoteRepo) queryByDTag(ctx context.Context, dTags []string, filter network.Filter) ([]network.Note, error) {
	want := make(map[string]struct{}, len(dTags))
	for _, d := range dTags {
		want[d] = struct{}{}
	}
	notes, err := r.corpusNotes(ctx, filter)
	if err != nil {
		return nil, err
	}
	var out []network.Note
	for _, n := range notes {
		// DTag is re-derived from Raw here rather than trusted from the
		// Note struct: corpusNotes builds notes through noteFromRow,
		// which (correctly) does not populate DTag - the d tag lives in
		// the wire form only. LangFromNoteRaw's own rule.
		d := network.DTagFromNoteRaw(n.Raw)
		if _, ok := want[d]; ok {
			out = append(out, n)
		}
	}
	return out, nil
}

// queryByReferences answers the "e" letter: held notes with an edition
// or mention edge to any of the value ids, single hop (the literal
// value match a relay's #e index performs, NOT EditionGroup's
// transitive walk). The remaining filter constraints (kinds, authors,
// since/until) apply on top of the edge-matched rows; the discovery
// exclusion is the corpus read's own rule.
//
// Top-level repo only (pool non-nil), the DeleteByKindOutsideAuthors
// convention: the raw json_each SQL runs on the pool directly, so a
// call from inside a WithTx scope (where newTxStore sets pool nil)
// would nil-deref. No production caller enters that scope today; this
// comment is the guard-rail that keeps the next one honest.
func (r *sqlNoteRepo) queryByReferences(ctx context.Context, ids []string, filter network.Filter) ([]network.Note, error) {
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		return nil, fmt.Errorf("marshal reference ids: %w", err)
	}
	rows, err := r.pool.QueryContext(ctx, notesReferencingSQL, string(idsJSON), string(idsJSON))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var matched []db.Note
	for rows.Next() {
		var row db.Note
		if err := rows.Scan(
			&row.ID, &row.Content, &row.Timestamp, &row.AuthorPubkey, &row.Kind,
			&row.RootID, &row.ParentID, &row.ParentAuthor, &row.RawEvent, &row.Discovered,
		); err != nil {
			return nil, err
		}
		matched = append(matched, row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	var out []network.Note
	for _, row := range matched {
		if row.Discovered != 0 {
			continue
		}
		if len(filter.Kinds) > 0 && !slices.Contains(filter.Kinds, int(row.Kind)) {
			continue
		}
		if len(filter.Authors) > 0 && !slices.Contains(filter.Authors, row.AuthorPubkey) {
			continue
		}
		if !filter.Since.IsZero() && row.Timestamp < filter.Since.Unix() {
			continue
		}
		if !filter.Until.IsZero() && row.Timestamp > filter.Until.Unix() {
			continue
		}
		out = append(out, noteFromRow(row))
	}
	return out, nil
}

// ─── mapping helpers ──────────────────────────────────────────────────────────

func attachTags(ctx context.Context, q *db.Queries, note network.Note) (network.Note, error) {
	tags, err := q.ListTagsForNote(ctx, note.ID)
	if err != nil {
		return network.Note{}, err
	}
	note.Tags = tags
	return note, nil
}

// attachTagsBatched returns (note_id, tag) for every id on the page in
// bounded plain-IN batches, grouped in Go — the old shape ran
// ListTagsForNote per note, an N+1 on every feed read. The executor may be
// either the pool or the caller's transaction, so tag-observed reads keep
// their snapshot while avoiding that loop. WithTx scopes without a pool fall
// back to the per-note loop (they have no handle to batch on).
func (r *sqlNoteRepo) attachTagsBatched(ctx context.Context, executor db.DBTX, notes []network.Note) ([]network.Note, error) {
	if len(notes) == 0 {
		return notes, nil
	}
	ids := make([]string, 0, len(notes))
	for _, n := range notes {
		ids = append(ids, n.ID)
	}
	byNote := map[string][]string{}
	err := queryNoteIDBatch(ctx, executor, ids, `SELECT nt.note_id, nt.tag FROM note_tags nt
		WHERE nt.note_id IN (%s) ORDER BY nt.note_id ASC, nt.tag ASC`, func(rows *sql.Rows) error {
		var noteID, tag string
		if err := rows.Scan(&noteID, &tag); err != nil {
			return fmt.Errorf("scan note tag: %w", err)
		}
		byNote[noteID] = append(byNote[noteID], tag)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("batch note tags: %w", err)
	}
	for i, n := range notes {
		notes[i].Tags = byNote[n.ID]
	}
	return notes, nil
}

// attachTagsToAll stays the PER-NOTE loop: it runs inside withTx
// scopes, whose tx holds the pool's single SQLite connection — the
// batched read's pool query would deadlock against it (measured). The
// batched shape lives in the four pool-direct bounded reads
// (ListByAuthorKindLimited and siblings, perf-hardening ticket 01),
// which run outside any tx and own their connection lifecycle.
func (r *sqlNoteRepo) attachTagsToAll(ctx context.Context, q *db.Queries, notes []network.Note) ([]network.Note, error) {
	for i, n := range notes {
		tagged, err := attachTags(ctx, q, n)
		if err != nil {
			return nil, err
		}
		notes[i] = tagged
	}
	return notes, nil
}

func noteFromRow(row db.Note) network.Note {
	n := network.Note{
		ID:        row.ID,
		Content:   row.Content,
		Timestamp: time.Unix(row.Timestamp, 0).UTC(),
		Author:    social.Contact{Node: social.NewNode(row.AuthorPubkey, "")},
		Kind:      int(row.Kind),
		Raw:       row.RawEvent,
	}
	// Raw carries the derived wire fields, but they must not each trigger
	// another JSON unmarshal. One NoteFromRaw pass shares the media, URL,
	// anchor, language, and quote extraction across every feed candidate;
	// the columns above remain canonical for identity/content/reply state.
	if parsed, ok := network.NoteFromRaw(row.RawEvent); ok {
		n.Media, n.URLs = parsed.Media, parsed.URLs
		n.ContentWarnings = parsed.ContentWarnings
		n.Anchor, n.Lang = parsed.Anchor, parsed.Lang
		n.QuoteID = parsed.QuoteID
		n.EventCoordinate = parsed.EventCoordinate
		n.Geohash = parsed.Geohash
		if n.Kind == network.KindCalendarEvent {
			n.DTag, n.ExtraTags = parsed.DTag, parsed.ExtraTags
		}
	}
	if row.RootID.Valid {
		n.ReplyTo = &network.NoteRef{
			ID:     row.ParentID.String,
			Root:   row.RootID.String,
			Author: row.ParentAuthor.String,
		}
	}
	return n
}

func notesFromRows(rows []db.Note) []network.Note {
	notes := make([]network.Note, len(rows))
	for i, row := range rows {
		notes[i] = noteFromRow(row)
	}
	return notes
}

// --- Feed traction (ADR 0032) ---

// HotCommented is the comments axis of the hot list: kind:1 posts with
// at least minCount comments since the window opened, hottest first.
func (r *sqlNoteRepo) HotCommented(ctx context.Context, since int64, minCount, limit int) ([]repository.EngagementCount, error) {
	rows, err := r.q.HotCommentedPosts(ctx, db.HotCommentedPostsParams{
		Timestamp: since,
		Column2:   int64(minCount),
		Limit:     int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.EngagementCount, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.EngagementCount{PostID: row.PostID, Count: int(row.N)})
	}
	return out, nil
}

// commentCountsSQL is the batched per-root comment count, run raw rather
// than through sqlc: the analyzer does not resolve a bind parameter
// inside json_each() (the notesReferencingSQL shape). Feed-path only -
// it needs the pool, so it is not transaction-safe (the ReadSet
// discipline). The caller guards the empty-list edge case.
const commentCountsSQL = `SELECT root_id, COUNT(*) AS n FROM notes
WHERE kind = 1111 AND root_id IN (SELECT value FROM json_each(?))
GROUP BY root_id`

// CommentCounts returns how many comments each root carries. Roots
// with no comments are absent from the map (the CountForPosts
// convention: a missing key reads as zero). Empty in, empty out.
func (r *sqlNoteRepo) CommentCounts(ctx context.Context, rootIDs []string) (map[string]int, error) {
	out := make(map[string]int, len(rootIDs))
	ids := make([]string, 0, len(rootIDs))
	for _, id := range rootIDs {
		if id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	idsJSON, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	rows, err := r.pool.QueryContext(ctx, commentCountsSQL, string(idsJSON))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		out[id] = n
	}
	return out, rows.Err()
}

// CountCommentsByRootAuthor is the resurfacing interaction check: how
// many comments this author wrote on this root. A point lookup.
func (r *sqlNoteRepo) CountCommentsByRootAuthor(ctx context.Context, rootID, authorPubkey string) (int, error) {
	n, err := r.q.CountCommentsByRootAuthor(ctx, db.CountCommentsByRootAuthorParams{
		RootID:       sql.NullString{String: rootID, Valid: true},
		AuthorPubkey: authorPubkey,
	})
	return int(n), err
}
