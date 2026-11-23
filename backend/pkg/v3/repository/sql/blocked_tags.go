package sql

import (
	"context"
	"fmt"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// blockedTagFor returns the tag in note's tag set that this store's
// blocked-tags verdict names, or "" when none does. It is the gate's
// read half: the caller (Save/SaveDiscoveryNote) writes the tombstone
// with the note id in hand and returns ErrBlockedTag. Normalized the
// same way noteFromEvent normalizes on ingest (lowercase trim): the
// verdict rows are written through the same normalization, so the
// comparison is exact — blocked-tag matching is by exact tag string
// (ticket 03's map note), not alias resolution.
func (r *sqlNoteRepo) blockedTagFor(ctx context.Context, tags []string, author string) (string, error) {
	if len(tags) == 0 || r.localPubkey == "" {
		return "", nil
	}
	// The own-content exception: this device's user's notes are never
	// gated — one's own posts are not collateral of one's own verdict.
	if author == r.localPubkey {
		return "", nil
	}
	// The one-query idiom (no IN list, per the repository's own
	// convention): a note's tag set is small — one count per tag is
	// cheaper than the shape an IN clause would force through sqlc.
	for _, tag := range tags {
		t := strings.ToLower(strings.TrimSpace(tag))
		if t == "" {
			continue
		}
		n, err := r.q.IsTagBlocked(ctx, t)
		if err != nil {
			return "", err
		}
		if n > 0 {
			return t, nil
		}
	}
	return "", nil
}

// BlockTag records the verdict and purges what it covers (see the
// repository interface's own doc comment for the semantics).
func (r *sqlNoteRepo) BlockTag(ctx context.Context, tag string) (int, error) {
	t := strings.ToLower(strings.TrimSpace(tag))
	if t == "" {
		return 0, fmt.Errorf("block tag: empty tag")
	}
	if err := r.q.BlockTag(ctx, t); err != nil {
		return 0, err
	}
	return r.PurgeBlockedTag(ctx, t)
}

// UnblockTag removes the verdict and its tombstones.
func (r *sqlNoteRepo) UnblockTag(ctx context.Context, tag string) error {
	t := strings.ToLower(strings.TrimSpace(tag))
	if err := r.q.UnblockTag(ctx, t); err != nil {
		return err
	}
	return r.q.DeleteTombstonesForTag(ctx, t)
}

// ListBlockedTags returns every blocked tag, most recently blocked
// first.
func (r *sqlNoteRepo) ListBlockedTags(ctx context.Context) ([]string, error) {
	return r.q.ListBlockedTags(ctx)
}

// ListBlockedTagVerdicts joins each standing tag verdict to the tombstones it
// still owns. Unblock removes both sides, so the log cannot drift into listing
// a tombstone whose verdict has already been reversed.
func (r *sqlNoteRepo) ListBlockedTagVerdicts(ctx context.Context) ([]repository.BlockedTagVerdict, error) {
	rows, err := r.q.ListBlockedTagVerdicts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.BlockedTagVerdict, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.BlockedTagVerdict{
			Tag:        row.Tag,
			BlockedAt:  row.BlockedAt,
			Tombstones: int(row.Tombstones),
		})
	}
	return out, nil
}

// PurgeBlockedTag deletes every held note carrying tag — comment
// trees included, own content excepted — and tombstones each deleted
// note. Runs in one transaction: a purge that stopped halfway would
// leave the tag half-blocked, the feed's read exclusion and the
// storage gate disagreeing about the same verdict.
func (r *sqlNoteRepo) PurgeBlockedTag(ctx context.Context, tag string) (int, error) {
	var deleted int
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesForTag(ctx, tag)
		if err != nil {
			return err
		}
		// A comment whose own author is this device's user survives the
		// purge of its parent tree (the same own-content exception),
		// but its root is then gone — the thread it hangs from no
		// longer exists, so it is an orphan the reads skip anyway.
		// Keeping it (rather than cascading past the exception) is the
		// decision: the exception is about the user's own acts, and a
		// reply is one.
		isOwn := func(id, fallback string) bool {
			if r.localPubkey == "" {
				return false
			}
			if id == fallback {
				return false // resolved by the caller's row already
			}
			owner, err := q.GetNoteAuthor(ctx, id)
			return err == nil && owner == r.localPubkey
		}
		for _, row := range rows {
			// The own-content exception on the tagged note itself.
			if r.localPubkey != "" && row.AuthorPubkey == r.localPubkey {
				continue
			}
			// The comment tree hangs off the note: comments carry
			// their root's tags in storage, so a plain tag lookup would
			// already catch most of them, but a comment saved through a
			// window where the root itself was not yet held (relay
			// ordering during backfill) carries no tag linkage — the
			// recursive tree walk catches those too.
			tree, err := q.ListNoteTree(ctx, row.ID)
			if err != nil {
				return err
			}
			seen := make(map[string]struct{}, len(tree))
			for _, id := range tree {
				if _, dup := seen[id]; dup {
					continue
				}
				seen[id] = struct{}{}
				// Own content inside a purged tree survives with the
				// same exception — deleting the user's own comment
				// because someone else's root carried the tag is
				// exactly the collateral the exception forbids.
				if id != row.ID && isOwn(id, row.ID) {
					continue
				}
				if err := q.SaveTombstone(ctx, db.SaveTombstoneParams{
					NoteID:     id,
					BlockedTag: tag,
				}); err != nil {
					return err
				}
				if err := q.DeleteNote(ctx, id); err != nil {
					return err
				}
				deleted++
			}
		}
		return nil
	})
	return deleted, err
}

// TombstonesFor reports the tombstoned blocked tag for noteID and
// whether the verdict still stands.
func (r *sqlNoteRepo) TombstonesFor(ctx context.Context, noteID string) (string, bool, bool) {
	ts, err := r.q.GetTombstone(ctx, noteID)
	if err != nil {
		return "", false, false
	}
	n, err := r.q.IsTagBlocked(ctx, ts.BlockedTag)
	if err != nil {
		return ts.BlockedTag, true, true
	}
	return ts.BlockedTag, n > 0, true
}

// VerdictTombstonesFor is the rescue dialog's read across BOTH
// tombstone tables (block-and-report ticket 03): the plain blocked-tag
// table first, then the author / author-tag verdict tombstones. A note
// is tombstoned in exactly one of the two (the gate's first firing
// verdict wins), so the first hit is the note's one explanation.
// StillBlocked mirrors TombstonesFor's rule: a tombstone whose verdict
// has been reversed is a stale row the caller treats as not-found.
func (r *sqlNoteRepo) VerdictTombstonesFor(ctx context.Context, noteID string) (repository.NoteTombstone, bool) {
	if tag, still, ok := r.TombstonesFor(ctx, noteID); ok {
		return repository.NoteTombstone{Kind: tombstoneKindTag, Tag: tag, StillBlocked: still}, true
	}
	vt, err := r.q.GetVerdictTombstone(ctx, noteID)
	if err != nil {
		return repository.NoteTombstone{}, false
	}
	var still bool
	switch vt.Verdict {
	case verdictAuthor:
		n, err := r.q.IsAuthorBlocked(ctx, vt.Author)
		still = err != nil || n > 0
	case verdictAuthorTag:
		n, err := r.q.CountAuthorTagVerdict(ctx, db.CountAuthorTagVerdictParams{
			AuthorPubkey: vt.Author,
			Tag:          vt.Tag,
			Verdict:      verdictBlock,
		})
		still = err != nil || n > 0
	default:
		still = true
	}
	return repository.NoteTombstone{
		Kind:         vt.Verdict,
		Author:       vt.Author,
		Tag:          vt.Tag,
		StillBlocked: still,
	}, true
}

// TombstoneBlockedTag records the (note, tag) tombstone.
func (r *sqlNoteRepo) TombstoneBlockedTag(ctx context.Context, noteID, tag string) error {
	return r.q.SaveTombstone(ctx, db.SaveTombstoneParams{NoteID: noteID, BlockedTag: tag})
}

// ClearTombstone drops noteID's tombstone.
func (r *sqlNoteRepo) ClearTombstone(ctx context.Context, noteID string) error {
	return r.q.DeleteTombstone(ctx, noteID)
}
