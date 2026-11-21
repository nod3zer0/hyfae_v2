package sql

import (
	"context"
	"fmt"
	"strings"

	"github.com/nbd-wtf/go-nostr/nip19"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// The block-and-report ticket 03 verdict set, implemented on the note
// repository: the author block (store tier for a person), the tag mute
// (reading tier for a topic), and the per-author tag cross of both
// tiers. Tier semantics are the two existing verdicts':
//
//   - block (blocked_tags, and now blocked_authors and the author-tag
//     cross): the standing ingest gate refuses arrivals, the op purges
//     what is already held, and a tombstone records each refused or
//     purged id for the rescue dialog.
//   - mute (blocked_people, and now muted_tags and the author-tag
//     cross): arrivals are refused without a tombstone, already-held
//     rows stay stored and the read paths exclude them, nothing is
//     purged, and an unmute is not lossy.
//
// The two tiers are deliberately different promises and the ops below
// keep them apart: a mute that quietly deleted the reader's stored
// history would be a block wearing a mute's label.

// Verdict tier spellings on the wire (author_tag_verdicts.verdict CHECK
// constraint and note_verdict_tombstones.verdict CHECK constraint name
// the same two words).
const (
	verdictBlock     = "block"
	verdictMute      = "mute"
	verdictAuthor    = "author"
	verdictAuthorTag = "author_tag"

	// tombstoneKindTag names the plain blocked-tag verdict inside
	// NoteTombstone.Kind, alongside the two note_verdict_tombstones
	// verdict spellings.
	tombstoneKindTag = "tag"
)

// ─── gate read halves ─────────────────────────────────────────────────────

// authorTagBlockFor returns the note's first tag the (author, tag)
// block verdict names, or "". Normalization matches noteFromEvent's
// ingest normalization (lowercase trim), so the comparison is exact.
// The own-content exception matches every store verdict.
func (r *sqlNoteRepo) authorTagBlockFor(ctx context.Context, tags []string, author string) (string, error) {
	if len(tags) == 0 || r.localPubkey == "" || author == r.localPubkey {
		return "", nil
	}
	for _, tag := range tags {
		t := normalizeVerdictTag(tag)
		if t == "" {
			continue
		}
		n, err := r.q.CountAuthorTagVerdict(ctx, db.CountAuthorTagVerdictParams{
			AuthorPubkey: author,
			Tag:          t,
			Verdict:      verdictBlock,
		})
		if err != nil {
			return "", err
		}
		if n > 0 {
			return t, nil
		}
	}
	return "", nil
}

// authorTagMutedFor reports whether the (author, tag) mute verdict
// covers any of the note's tags. Errors read as not-muted, the same
// fail-open direction the muted-author read uses.
func (r *sqlNoteRepo) authorTagMutedFor(ctx context.Context, tags []string, author string) bool {
	if len(tags) == 0 || r.localPubkey == "" || author == r.localPubkey {
		return false
	}
	for _, tag := range tags {
		t := normalizeVerdictTag(tag)
		if t == "" {
			continue
		}
		n, err := r.q.CountAuthorTagVerdict(ctx, db.CountAuthorTagVerdictParams{
			AuthorPubkey: author,
			Tag:          t,
			Verdict:      verdictMute,
		})
		if err == nil && n > 0 {
			return true
		}
	}
	return false
}

// mutedTagFor returns the note's first muted tag, or "". Same idiom and
// normalization as blockedTagFor, with the same own-content exception:
// this device's own posts are not collateral of one's own verdict.
func (r *sqlNoteRepo) mutedTagFor(ctx context.Context, tags []string, author string) (string, error) {
	if len(tags) == 0 || r.localPubkey == "" || author == r.localPubkey {
		return "", nil
	}
	for _, tag := range tags {
		t := normalizeVerdictTag(tag)
		if t == "" {
			continue
		}
		n, err := r.q.IsTagMuted(ctx, t)
		if err != nil {
			return "", err
		}
		if n > 0 {
			return t, nil
		}
	}
	return "", nil
}

// authorBlockFor reports whether author is under a standing block
// verdict. The own-content exception is the same one every store
// verdict keeps; a blocked-author verdict arriving by any path must
// never silence this device's own posts.
func (r *sqlNoteRepo) authorBlockFor(ctx context.Context, author string) bool {
	if author == "" || r.localPubkey == "" || author == r.localPubkey {
		return false
	}
	n, err := r.q.IsAuthorBlocked(ctx, author)
	return err == nil && n > 0
}

// authorVerdictGate runs the author-scoped store verdicts, after the
// tag gate and before the mute gates: the narrower verdict wins the
// tombstone, so an author-tag block names itself rather than hiding
// behind the plain author verdict. A tombstone records every refused
// id (note_verdict_tombstones), the rescue-dialog fact for a dead
// reference under a person verdict. Returns repository.ErrBlockedAuthor
// when a verdict fires; nil means no author-scoped block applies.
func (r *sqlNoteRepo) authorVerdictGate(ctx context.Context, note network.Note) error {
	author := note.Author.Node.Pubkey
	if r.localPubkey == "" || author == r.localPubkey {
		return nil
	}
	tag, err := r.authorTagBlockFor(ctx, note.Tags, author)
	if err != nil {
		return fmt.Errorf("author-tag gate: %w", err)
	}
	if tag != "" {
		if err := r.q.SaveVerdictTombstone(ctx, db.SaveVerdictTombstoneParams{
			NoteID:  note.ID,
			Verdict: verdictAuthorTag,
			Author:  author,
			Tag:     tag,
		}); err != nil {
			return fmt.Errorf("record author-tag tombstone: %w", err)
		}
		return repository.ErrBlockedAuthor
	}
	if r.authorBlockFor(ctx, author) {
		if err := r.q.SaveVerdictTombstone(ctx, db.SaveVerdictTombstoneParams{
			NoteID:  note.ID,
			Verdict: verdictAuthor,
			Author:  author,
		}); err != nil {
			return fmt.Errorf("record author tombstone: %w", err)
		}
		return repository.ErrBlockedAuthor
	}
	return nil
}

// muteGate runs the reading-tier verdicts after the store verdicts: a
// mute refuses the arrival without a tombstone (a mute is not a topic
// verdict, the rescue-dialog flow must not apply), mirroring the
// muted-author gate's position and contract. Returns
// repository.ErrMutedTag when one fires; nil otherwise.
func (r *sqlNoteRepo) muteGate(ctx context.Context, note network.Note) error {
	if muted, err := r.mutedTagFor(ctx, note.Tags, note.Author.Node.Pubkey); err != nil {
		return fmt.Errorf("muted-tag gate: %w", err)
	} else if muted != "" {
		return repository.ErrMutedTag
	}
	if r.authorTagMutedFor(ctx, note.Tags, note.Author.Node.Pubkey) {
		return repository.ErrMutedTag
	}
	return nil
}

// normalizeVerdictTag is the ingest normalization every verdict row is
// written through (lowercase trim), so gate comparisons stay exact.
func normalizeVerdictTag(tag string) string {
	return strings.ToLower(strings.TrimSpace(tag))
}

// normalizeVerdictPubkey accepts hex or npub (the follow module's
// accept-both idiom): a pasted npub and a held hex key must name the
// same verdict. Empty on an unparseable input — the module layer
// validates and returns the user-facing error.
func normalizeVerdictPubkey(pubkey string) string {
	if pubkey == "" {
		return ""
	}
	if len(pubkey) == 64 {
		return pubkey
	}
	if strings.HasPrefix(pubkey, "npub1") {
		if _, data, err := nip19.Decode(pubkey); err == nil {
			if hexKey, ok := data.(string); ok {
				return hexKey
			}
		}
	}
	return ""
}

// ─── author blocks ────────────────────────────────────────────────────────

// BlockAuthor records the verdict and purges what it covers: the
// author's held notes (comment trees included, own content excepted),
// each deleted note tombstoned under the author verdict.
func (r *sqlNoteRepo) BlockAuthor(ctx context.Context, pubkey string) (int, error) {
	p := normalizeVerdictPubkey(pubkey)
	if p == "" {
		return 0, fmt.Errorf("block author: pubkey is required")
	}
	if p == r.localPubkey {
		return 0, fmt.Errorf("block author: cannot block yourself")
	}
	if err := r.q.BlockAuthor(ctx, p); err != nil {
		return 0, err
	}
	return r.PurgeBlockedAuthor(ctx, p)
}

// PurgeBlockedAuthor deletes every held note by author — comment trees
// included, own content excepted — and tombstones each deleted note
// under the author verdict. Runs in one transaction, the same
// half-purge-is-half-verdict rule PurgeBlockedTag states.
func (r *sqlNoteRepo) PurgeBlockedAuthor(ctx context.Context, pubkey string) (int, error) {
	var deleted int
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListNotesByAuthor(ctx, pubkey)
		if err != nil {
			return err
		}
		deleted, err = r.purgeWalk(ctx, q, rows, db.SaveVerdictTombstoneParams{
			Verdict: verdictAuthor,
			Author:  pubkey,
		})
		return err
	})
	return deleted, err
}

// UnblockAuthor removes the verdict and its tombstones. Lossy by the
// same decision as UnblockTag: nothing arrived or stayed during the
// block, so the author starts cold and refills through the ordinary
// machinery.
func (r *sqlNoteRepo) UnblockAuthor(ctx context.Context, pubkey string) error {
	p := normalizeVerdictPubkey(pubkey)
	if p == "" {
		return fmt.Errorf("unblock author: pubkey is required")
	}
	if err := r.q.UnblockAuthor(ctx, p); err != nil {
		return err
	}
	return r.q.DeleteVerdictTombstonesForAuthor(ctx, p)
}

func (r *sqlNoteRepo) BlockedAuthors(ctx context.Context) ([]string, error) {
	return r.q.ListBlockedAuthors(ctx)
}

func (r *sqlNoteRepo) BlockedAuthorVerdicts(ctx context.Context) ([]repository.AuthorBlockVerdict, error) {
	rows, err := r.q.ListBlockedAuthorVerdicts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.AuthorBlockVerdict, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.AuthorBlockVerdict{
			Pubkey:     row.Pubkey,
			BlockedAt:  row.BlockedAt,
			Tombstones: int(row.Tombstones),
		})
	}
	return out, nil
}

// ─── tag mutes ────────────────────────────────────────────────────────────

func (r *sqlNoteRepo) MuteTag(ctx context.Context, tag string) error {
	t := normalizeVerdictTag(tag)
	if t == "" {
		return fmt.Errorf("mute tag: tag is required")
	}
	return r.q.MuteTag(ctx, t)
}

func (r *sqlNoteRepo) UnmuteTag(ctx context.Context, tag string) error {
	t := normalizeVerdictTag(tag)
	if t == "" {
		return fmt.Errorf("unmute tag: tag is required")
	}
	return r.q.UnmuteTag(ctx, t)
}

func (r *sqlNoteRepo) MutedTags(ctx context.Context) ([]string, error) {
	return r.q.ListMutedTags(ctx)
}

func (r *sqlNoteRepo) MutedTagDetails(ctx context.Context) ([]repository.MutedTagVerdict, error) {
	rows, err := r.q.ListMutedTagVerdicts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.MutedTagVerdict, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.MutedTagVerdict{Tag: row.Tag, MutedAt: row.MutedAt})
	}
	return out, nil
}

// ─── the (author, tag) cross ──────────────────────────────────────────────

// BlockTagFrom records the (author, tag) block and purges the author's
// held notes carrying the tag (trees included, own content excepted).
// A standing mute row for the same cross is untouched — the mute stays
// doing its reading-tier job while the block does the store-tier one.
func (r *sqlNoteRepo) BlockTagFrom(ctx context.Context, author, tag string) (int, error) {
	p := normalizeVerdictPubkey(author)
	t := normalizeVerdictTag(tag)
	if p == "" {
		return 0, fmt.Errorf("block tag from: pubkey is required")
	}
	if t == "" {
		return 0, fmt.Errorf("block tag from: tag is required")
	}
	if p == r.localPubkey {
		return 0, fmt.Errorf("block tag from: cannot target yourself")
	}
	if err := r.q.SaveAuthorTagVerdict(ctx, db.SaveAuthorTagVerdictParams{
		AuthorPubkey: p,
		Tag:          t,
		Verdict:      verdictBlock,
	}); err != nil {
		return 0, err
	}
	return r.PurgeAuthorTag(ctx, p, t)
}

// PurgeAuthorTag deletes the author's held notes carrying tag (trees
// included, own content excepted), tombstoning each under the
// author-tag verdict.
func (r *sqlNoteRepo) PurgeAuthorTag(ctx context.Context, author, tag string) (int, error) {
	var deleted int
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListAuthorNotesForTag(ctx, db.ListAuthorNotesForTagParams{
			AuthorPubkey: author,
			Tag:          tag,
		})
		if err != nil {
			return err
		}
		deleted, err = r.purgeWalk(ctx, q, rows, db.SaveVerdictTombstoneParams{
			Verdict: verdictAuthorTag,
			Author:  author,
			Tag:     tag,
		})
		return err
	})
	return deleted, err
}

// UnblockTagFrom removes the (author, tag) block verdict and its
// tombstones. Lossy like every store verdict's reversal.
func (r *sqlNoteRepo) UnblockTagFrom(ctx context.Context, author, tag string) error {
	p := normalizeVerdictPubkey(author)
	t := normalizeVerdictTag(tag)
	if p == "" || t == "" {
		return fmt.Errorf("unblock tag from: author and tag are required")
	}
	if err := r.q.DeleteAuthorTagVerdict(ctx, db.DeleteAuthorTagVerdictParams{
		AuthorPubkey: p,
		Tag:          t,
		Verdict:      verdictBlock,
	}); err != nil {
		return err
	}
	return r.q.DeleteVerdictTombstonesForAuthorTag(ctx, db.DeleteVerdictTombstonesForAuthorTagParams{
		Author: p,
		Tag:    t,
	})
}

// MuteTagFrom records the (author, tag) reading verdict. Arrivals are
// refused, held rows read-excluded, nothing purged.
func (r *sqlNoteRepo) MuteTagFrom(ctx context.Context, author, tag string) error {
	p := normalizeVerdictPubkey(author)
	t := normalizeVerdictTag(tag)
	if p == "" {
		return fmt.Errorf("mute tag from: pubkey is required")
	}
	if t == "" {
		return fmt.Errorf("mute tag from: tag is required")
	}
	if p == r.localPubkey {
		return fmt.Errorf("mute tag from: cannot target yourself")
	}
	return r.q.SaveAuthorTagVerdict(ctx, db.SaveAuthorTagVerdictParams{
		AuthorPubkey: p,
		Tag:          t,
		Verdict:      verdictMute,
	})
}

// UnmuteTagFrom removes the (author, tag) mute verdict. Not lossy:
// held rows never left, so they re-appear with the unmute. A standing
// block row for the same cross is untouched.
func (r *sqlNoteRepo) UnmuteTagFrom(ctx context.Context, author, tag string) error {
	p := normalizeVerdictPubkey(author)
	t := normalizeVerdictTag(tag)
	if p == "" || t == "" {
		return fmt.Errorf("unmute tag from: author and tag are required")
	}
	return r.q.DeleteAuthorTagVerdict(ctx, db.DeleteAuthorTagVerdictParams{
		AuthorPubkey: p,
		Tag:          t,
		Verdict:      verdictMute,
	})
}

func (r *sqlNoteRepo) AuthorTagVerdicts(ctx context.Context) ([]repository.AuthorTagVerdictRow, error) {
	rows, err := r.q.ListAuthorTagVerdicts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.AuthorTagVerdictRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.AuthorTagVerdictRow{
			AuthorPubkey: row.AuthorPubkey,
			Tag:          row.Tag,
			Verdict:      row.Verdict,
			CreatedAt:    row.CreatedAt,
		})
	}
	return out, nil
}

// ─── the shared purge walk ────────────────────────────────────────────────

// purgeWalk deletes rows' comment trees (each row's tree included),
// tombstoning every deleted note under the verdict params name, and
// returns how many notes it deleted. The own-content exception is
// PurgeBlockedTag's: the local user's own content is never the
// collateral of one's own verdict — a reply is an own act, a parent's
// verdict is not.
//
// The verdict tombstone is written before the delete, the same order
// the tag purge uses, so a crash between the two leaves a tombstone
// for a note the next pass will delete, never a deleted note with no
// explanation.
func (r *sqlNoteRepo) purgeWalk(ctx context.Context, q *db.Queries, rows []db.Note, verdict db.SaveVerdictTombstoneParams) (int, error) {
	deleted := 0
	isOwn := func(id string) bool {
		if r.localPubkey == "" {
			return false
		}
		owner, err := q.GetNoteAuthor(ctx, id)
		return err == nil && owner == r.localPubkey
	}
	for _, row := range rows {
		// The own-content exception on the note itself.
		if r.localPubkey != "" && row.AuthorPubkey == r.localPubkey {
			continue
		}
		tree, err := q.ListNoteTree(ctx, row.ID)
		if err != nil {
			return deleted, err
		}
		seen := make(map[string]struct{}, len(tree))
		for _, id := range tree {
			if _, dup := seen[id]; dup {
				continue
			}
			seen[id] = struct{}{}
			// Own content inside a purged tree survives with the same
			// exception.
			if id != row.ID && isOwn(id) {
				continue
			}
			verdict.NoteID = id
			if err := q.SaveVerdictTombstone(ctx, verdict); err != nil {
				return deleted, err
			}
			if err := q.DeleteNote(ctx, id); err != nil {
				return deleted, err
			}
			deleted++
		}
	}
	return deleted, nil
}

var _ repository.VerdictRepository = (*sqlNoteRepo)(nil)
