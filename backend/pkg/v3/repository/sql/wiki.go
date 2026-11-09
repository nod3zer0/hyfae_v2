package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlWikiRepo struct {
	pool      *sql.DB
	q         *db.Queries
	retention repository.RetentionController
}

// SaveRevision persists rev and its tags in one transaction, the same
// atomic-tag-set pattern notes.go's Save uses — a reader must never
// observe a revision row without its tags. The revision row itself is
// insert-or-ignore (a revision's content never changes once assigned an
// ID), but its tag set is always cleared and reinserted from rev.Tags
// regardless: an insert-or-ignore on the row alone would let tags only
// ever accumulate across repeated saves of the same ID, never shrink or
// correct, if this were ever called twice for one ID with a different tag
// set.
func (r *sqlWikiRepo) SaveRevision(ctx context.Context, rev repository.WikiRevision) error {
	if r.retention != nil {
		decision, err := r.retention.AdmitWikiRevision(ctx, rev, repository.AdmissionBackground)
		if err != nil {
			return err
		}
		if !decision.Allowed {
			return &repository.RetainSkipError{Reason: decision.Reason, Scope: decision.Scope}
		}
	}
	var forkOf sql.NullString
	if rev.ForkOf != "" {
		forkOf = sql.NullString{String: rev.ForkOf, Valid: true}
	}
	return withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		if err := q.SaveWikiRevision(ctx, db.SaveWikiRevisionParams{
			ID:           rev.ID,
			DTag:         rev.DTag,
			Title:        rev.Title,
			Content:      rev.Content,
			AuthorPubkey: rev.AuthorPubkey,
			CreatedAt:    rev.CreatedAt,
			ForkOf:       forkOf,
			RawEvent:     rev.RawEvent,
		}); err != nil {
			return err
		}
		if err := q.DeleteWikiRevisionTags(ctx, rev.ID); err != nil {
			return err
		}
		for _, tag := range rev.Tags {
			if err := q.AddWikiRevisionTag(ctx, db.AddWikiRevisionTagParams{RevisionID: rev.ID, Tag: tag}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *sqlWikiRepo) GetRevision(ctx context.Context, id string) (repository.WikiRevision, error) {
	var rev repository.WikiRevision
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		row, err := q.GetWikiRevision(ctx, id)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return repository.ErrNotFound
			}
			return err
		}
		tags, err := q.ListTagsForWikiRevision(ctx, id)
		if err != nil {
			return err
		}
		rev = wikiRevisionFromRow(row)
		rev.Tags = tags
		return nil
	})
	if err != nil {
		return repository.WikiRevision{}, err
	}
	return rev, nil
}

func (r *sqlWikiRepo) ListRevisions(ctx context.Context, authorPubkey, dTag string, limit, offset int32) ([]repository.WikiRevision, error) {
	var out []repository.WikiRevision
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListWikiRevisionsByArticle(ctx, db.ListWikiRevisionsByArticleParams{
			AuthorPubkey: authorPubkey,
			DTag:         dTag,
			Limit:        int64(limit),
			Offset:       int64(offset),
		})
		if err != nil {
			return err
		}
		out, err = attachTagsToAllRevisions(ctx, q, rows)
		return err
	})
	return out, err
}

func (r *sqlWikiRepo) ListByDTag(ctx context.Context, dTag string) ([]repository.WikiRevision, error) {
	var out []repository.WikiRevision
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListWikiRevisionsByDTag(ctx, dTag)
		if err != nil {
			return err
		}
		out, err = attachTagsToAllRevisions(ctx, q, rows)
		return err
	})
	return out, err
}

func (r *sqlWikiRepo) ListByTag(ctx context.Context, tag string) ([]repository.WikiRevision, error) {
	var out []repository.WikiRevision
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListWikiRevisionsByTag(ctx, tag)
		if err != nil {
			return err
		}
		out, err = attachTagsToAllRevisions(ctx, q, rows)
		return err
	})
	return out, err
}

func (r *sqlWikiRepo) SaveMergeRequest(ctx context.Context, m repository.WikiMergeRequest) error {
	return r.q.SaveWikiMergeRequest(ctx, db.SaveWikiMergeRequestParams{
		ID:                 m.ID,
		TargetAuthorPubkey: m.TargetAuthorPubkey,
		TargetDTag:         m.TargetDTag,
		BaseRevisionID:     m.BaseRevisionID,
		ProposedRevisionID: m.ProposedRevisionID,
		Message:            m.Message,
		ProposerPubkey:     m.ProposerPubkey,
		CreatedAt:          m.CreatedAt,
	})
}

// GetMergeRequest is respondMerge's keyed lookup by merge-request
// event id; ErrNotFound distinguishes "no such proposal" from a storage
// error.
func (r *sqlWikiRepo) GetMergeRequest(ctx context.Context, id string) (repository.WikiMergeRequest, error) {
	row, err := r.q.GetWikiMergeRequest(ctx, id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.WikiMergeRequest{}, repository.ErrNotFound
		}
		return repository.WikiMergeRequest{}, err
	}
	return repository.WikiMergeRequest{
		ID:                 row.ID,
		TargetAuthorPubkey: row.TargetAuthorPubkey,
		TargetDTag:         row.TargetDTag,
		BaseRevisionID:     row.BaseRevisionID,
		ProposedRevisionID: row.ProposedRevisionID,
		Message:            row.Message,
		ProposerPubkey:     row.ProposerPubkey,
		CreatedAt:          row.CreatedAt,
	}, nil
}

func (r *sqlWikiRepo) ListMergeRequests(ctx context.Context, targetAuthorPubkey, targetDTag string, limit, offset int32) ([]repository.WikiMergeRequest, error) {
	rows, err := r.q.ListWikiMergeRequestsByTarget(ctx, db.ListWikiMergeRequestsByTargetParams{
		TargetAuthorPubkey: targetAuthorPubkey,
		TargetDTag:         targetDTag,
		Limit:              int64(limit),
		Offset:             int64(offset),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.WikiMergeRequest, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.WikiMergeRequest{
			ID:                 row.ID,
			TargetAuthorPubkey: row.TargetAuthorPubkey,
			TargetDTag:         row.TargetDTag,
			BaseRevisionID:     row.BaseRevisionID,
			ProposedRevisionID: row.ProposedRevisionID,
			Message:            row.Message,
			ProposerPubkey:     row.ProposerPubkey,
			CreatedAt:          row.CreatedAt,
		})
	}
	return out, nil
}

// SaveMergeResponse applies the latest-per-(merge request, responder)
// upsert; see UpsertWikiMergeResponse's own query comment for the
// stale-replay guard.
func (r *sqlWikiRepo) SaveMergeResponse(ctx context.Context, resp repository.WikiMergeResponse) error {
	return r.q.UpsertWikiMergeResponse(ctx, db.UpsertWikiMergeResponseParams{
		MergeRequestID:  resp.MergeRequestID,
		ResponderPubkey: resp.ResponderPubkey,
		Verdict:         resp.Verdict,
		CreatedAt:       resp.CreatedAt,
	})
}

// MergeResponse is the keyed lookup the (merge request, responder) pair
// makes natural: the wiki module always asks for exactly the target
// author's verdict, so a list-shaped read would force it to guess which
// row is the one that counts. ErrNotFound when responder has not
// responded — a real "no verdict yet" signal the module renders as
// pending, distinct from a storage error.
func (r *sqlWikiRepo) MergeResponse(ctx context.Context, mergeRequestID, responderPubkey string) (repository.WikiMergeResponse, error) {
	row, err := r.q.GetWikiMergeResponse(ctx, db.GetWikiMergeResponseParams{
		MergeRequestID:  mergeRequestID,
		ResponderPubkey: responderPubkey,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.WikiMergeResponse{}, repository.ErrNotFound
		}
		return repository.WikiMergeResponse{}, err
	}
	return repository.WikiMergeResponse{
		MergeRequestID:  mergeRequestID,
		ResponderPubkey: responderPubkey,
		Verdict:         row.Verdict,
		CreatedAt:       row.CreatedAt,
	}, nil
}

// ListMergeRequestsTargetingAuthor backs the inbox's incoming half.
func (r *sqlWikiRepo) ListMergeRequestsTargetingAuthor(ctx context.Context, authorPubkey string, limit, offset int32) ([]repository.WikiMergeRequest, error) {
	rows, err := r.q.ListWikiMergeRequestsTargetingAuthor(ctx, db.ListWikiMergeRequestsTargetingAuthorParams{
		TargetAuthorPubkey: authorPubkey,
		Limit:              int64(limit),
		Offset:             int64(offset),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.WikiMergeRequest, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.WikiMergeRequest{
			ID:                 row.ID,
			TargetAuthorPubkey: row.TargetAuthorPubkey,
			TargetDTag:         row.TargetDTag,
			BaseRevisionID:     row.BaseRevisionID,
			ProposedRevisionID: row.ProposedRevisionID,
			Message:            row.Message,
			ProposerPubkey:     row.ProposerPubkey,
			CreatedAt:          row.CreatedAt,
		})
	}
	return out, nil
}

// ListMergeRequestsByProposer backs the inbox's outgoing half.
func (r *sqlWikiRepo) ListMergeRequestsByProposer(ctx context.Context, proposerPubkey string, limit, offset int32) ([]repository.WikiMergeRequest, error) {
	rows, err := r.q.ListWikiMergeRequestsByProposer(ctx, db.ListWikiMergeRequestsByProposerParams{
		ProposerPubkey: proposerPubkey,
		Limit:          int64(limit),
		Offset:         int64(offset),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.WikiMergeRequest, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.WikiMergeRequest{
			ID:                 row.ID,
			TargetAuthorPubkey: row.TargetAuthorPubkey,
			TargetDTag:         row.TargetDTag,
			BaseRevisionID:     row.BaseRevisionID,
			ProposedRevisionID: row.ProposedRevisionID,
			Message:            row.Message,
			ProposerPubkey:     row.ProposerPubkey,
			CreatedAt:          row.CreatedAt,
		})
	}
	return out, nil
}

func attachTagsToAllRevisions(ctx context.Context, q *db.Queries, rows []db.WikiRevision) ([]repository.WikiRevision, error) {
	out := make([]repository.WikiRevision, 0, len(rows))
	for _, row := range rows {
		tags, err := q.ListTagsForWikiRevision(ctx, row.ID)
		if err != nil {
			return nil, err
		}
		rev := wikiRevisionFromRow(row)
		rev.Tags = tags
		out = append(out, rev)
	}
	return out, nil
}

func wikiRevisionFromRow(row db.WikiRevision) repository.WikiRevision {
	rev := repository.WikiRevision{
		ID:           row.ID,
		DTag:         row.DTag,
		Title:        row.Title,
		Content:      row.Content,
		AuthorPubkey: row.AuthorPubkey,
		CreatedAt:    row.CreatedAt,
		RawEvent:     row.RawEvent,
	}
	if row.ForkOf.Valid {
		rev.ForkOf = row.ForkOf.String
	}
	return rev
}

func (r *sqlWikiRepo) Trending(ctx context.Context, limit int32) ([]repository.WikiArticleSummary, error) {
	var out []repository.WikiArticleSummary
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListWikiArticleTrending(ctx, int64(limit))
		if err != nil {
			return err
		}
		// Per-article latest revision, resolved the same house idiom as the
		// post module's per-id repo calls (no IN-list / sqlc.slice): one
		// query per article row, fine for a bounded trending page.
		for _, row := range rows {
			latest, err := q.GetWikiLatestRevisionForArticle(ctx, db.GetWikiLatestRevisionForArticleParams{
				AuthorPubkey: row.AuthorPubkey,
				DTag:         row.DTag,
			})
			if err != nil {
				return err
			}
			rev := wikiRevisionFromRow(latest)
			out = append(out, repository.WikiArticleSummary{
				AuthorPubkey: row.AuthorPubkey,
				DTag:         row.DTag,
				Revision:     rev,
				WoTScore:     row.WotScore,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []repository.WikiArticleSummary{}
	}
	return out, nil
}

func (r *sqlWikiRepo) SaveLibraryEntry(ctx context.Context, authorPubkey, dTag string, savedAt int64) error {
	return r.q.SaveWikiLibraryEntry(ctx, db.SaveWikiLibraryEntryParams{
		AuthorPubkey: authorPubkey,
		DTag:         dTag,
		SavedAt:      savedAt,
	})
}

func (r *sqlWikiRepo) DeleteLibraryEntry(ctx context.Context, authorPubkey, dTag string) error {
	return r.q.DeleteWikiLibraryEntry(ctx, db.DeleteWikiLibraryEntryParams{
		AuthorPubkey: authorPubkey,
		DTag:         dTag,
	})
}

func (r *sqlWikiRepo) ListLibrarySaved(ctx context.Context) ([]repository.WikiLibraryEntry, error) {
	rows, err := r.q.ListWikiLibrarySaved(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.WikiLibraryEntry, 0, len(rows))
	for _, row := range rows {
		entry := repository.WikiLibraryEntry{
			AuthorPubkey: row.AuthorPubkey,
			DTag:         row.DTag,
			SavedAt:      row.SavedAt,
		}
		// A saved article this node has no revision for yet lists with a
		// nil Revision rather than dropping out (the LEFT JOIN's nulls).
		if row.ID.Valid {
			rev := repository.WikiRevision{
				ID:           row.ID.String,
				DTag:         row.DTag,
				AuthorPubkey: row.AuthorPubkey,
			}
			if row.Title.Valid {
				rev.Title = row.Title.String
			}
			if row.Content.Valid {
				rev.Content = row.Content.String
			}
			if row.CreatedAt.Valid {
				rev.CreatedAt = row.CreatedAt.Int64
			}
			if row.ForkOf.Valid {
				rev.ForkOf = row.ForkOf.String
			}
			rev.RawEvent = row.RawEvent
			entry.Revision = &rev
		}
		out = append(out, entry)
	}
	return out, nil
}

func (r *sqlWikiRepo) ListLibraryAuthored(ctx context.Context, selfPubkey string) ([]repository.WikiLibraryEntry, error) {
	var out []repository.WikiLibraryEntry
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListWikiArticlesAuthored(ctx, selfPubkey)
		if err != nil {
			return err
		}
		for _, row := range rows {
			latest, err := q.GetWikiLatestRevisionForArticle(ctx, db.GetWikiLatestRevisionForArticleParams{
				AuthorPubkey: row.AuthorPubkey,
				DTag:         row.DTag,
			})
			if err != nil {
				return err
			}
			rev := wikiRevisionFromRow(latest)
			savedAt, _ := row.LatestAt.(int64)
			out = append(out, repository.WikiLibraryEntry{
				AuthorPubkey: row.AuthorPubkey,
				DTag:         row.DTag,
				SavedAt:      savedAt,
				Revision:     &rev,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []repository.WikiLibraryEntry{}
	}
	return out, nil
}

// ─── endorsements (ticket 19 group B) ────────────────────────────────────────

// SaveEndorsement upserts labeler's verdict on a revision, guarded by
// created_at so a stale replay cannot flip a newer verdict back — the
// same one-row-per-judge guard the pre-v3 wiki_endorsement_head table
// established (an endorse→debunk flip replaces, never double-counts).
func (r *sqlWikiRepo) SaveEndorsement(ctx context.Context, e repository.WikiEndorsement) error {
	return r.q.UpsertWikiEndorsement(ctx, db.UpsertWikiEndorsementParams{
		RevisionID:    e.RevisionID,
		LabelerPubkey: e.LabelerPubkey,
		Verdict:       e.Verdict,
		Reason:        e.Reason,
		StartLine:     int64(e.StartLine),
		EndLine:       int64(e.EndLine),
		CreatedAt:     e.CreatedAt,
	})
}

// Endorsement returns one current verdict including its durable line scope.
func (r *sqlWikiRepo) Endorsement(ctx context.Context, revisionID, labelerPubkey string) (repository.WikiEndorsement, error) {
	row, err := r.q.GetWikiEndorsement(ctx, db.GetWikiEndorsementParams{
		RevisionID:    revisionID,
		LabelerPubkey: labelerPubkey,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return repository.WikiEndorsement{}, repository.ErrNotFound
	}
	if err != nil {
		return repository.WikiEndorsement{}, err
	}
	return repository.WikiEndorsement{
		RevisionID:    row.RevisionID,
		LabelerPubkey: row.LabelerPubkey,
		Verdict:       row.Verdict,
		Reason:        row.Reason,
		StartLine:     int(row.StartLine),
		EndLine:       int(row.EndLine),
		CreatedAt:     row.CreatedAt,
	}, nil
}

// EndorsementCounts tallies the current whole-revision verdicts on one revision.
func (r *sqlWikiRepo) EndorsementCounts(ctx context.Context, revisionID string) (repository.WikiEndorsementCounts, error) {
	row, err := r.q.CountWikiEndorsements(ctx, revisionID)
	if err != nil {
		return repository.WikiEndorsementCounts{}, err
	}
	return repository.WikiEndorsementCounts{
		Endorse: asInt(row.EndorseCount),
		Debunk:  asInt(row.DebunkCount),
	}, nil
}

// ListEndorsementsByArticle returns every current verdict on every
// revision of one article, oldest first — the resolveCurrent read: the
// resolver needs each labeler's pubkey to weigh them in the viewer's
// trust graph, not just the per-revision tallies.
func (r *sqlWikiRepo) ListEndorsementsByArticle(ctx context.Context, authorPubkey, dTag string, limit, offset int32) ([]repository.WikiEndorsement, error) {
	rows, err := r.q.ListWikiEndorsementsByArticle(ctx, db.ListWikiEndorsementsByArticleParams{
		AuthorPubkey: authorPubkey,
		DTag:         dTag,
		Limit:        int64(limit),
		Offset:       int64(offset),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.WikiEndorsement, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.WikiEndorsement{
			RevisionID:    row.RevisionID,
			LabelerPubkey: row.LabelerPubkey,
			Verdict:       row.Verdict,
			Reason:        row.Reason,
			StartLine:     int(row.StartLine),
			EndLine:       int(row.EndLine),
			CreatedAt:     row.CreatedAt,
		})
	}
	return out, nil
}

func (r *sqlWikiRepo) ListEndorsementAdoptions(ctx context.Context, contributor string) ([]repository.ContributionAdoption, error) {
	rows, err := r.q.ListWikiEndorsementAdoptions(ctx, contributor)
	if err != nil {
		return nil, err
	}
	out := make([]repository.ContributionAdoption, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.ContributionAdoption{
			Kind:          "wiki",
			TargetID:      row.RevisionID,
			Value:         "endorse",
			LabelerPubkey: row.LabelerPubkey,
		})
	}
	return out, nil
}

// SaveResolution records the resolver's currently honored revision,
// guarded so only a change (and a newer event) writes — the
// publish-on-change rule's storage half. Callers compare
// GetResolution first to decide whether a kind 8822 event is due.
func (r *sqlWikiRepo) SaveResolution(ctx context.Context, res repository.WikiResolution) error {
	return r.q.UpsertWikiResolution(ctx, db.UpsertWikiResolutionParams{
		ResolverPubkey: res.ResolverPubkey,
		AuthorPubkey:   res.AuthorPubkey,
		DTag:           res.DTag,
		RevisionID:     res.RevisionID,
		ResolvedAt:     res.ResolvedAt,
	})
}

// GetResolution is the keyed "what does this viewer currently honor"
// read — ErrNotFound when they never resolved the article.
func (r *sqlWikiRepo) GetResolution(ctx context.Context, resolver, authorPubkey, dTag string) (repository.WikiResolution, error) {
	row, err := r.q.GetWikiResolution(ctx, db.GetWikiResolutionParams{
		ResolverPubkey: resolver,
		AuthorPubkey:   authorPubkey,
		DTag:           dTag,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.WikiResolution{}, repository.ErrNotFound
		}
		return repository.WikiResolution{}, err
	}
	return repository.WikiResolution{
		ResolverPubkey: resolver,
		AuthorPubkey:   authorPubkey,
		DTag:           dTag,
		RevisionID:     row.RevisionID,
		ResolvedAt:     row.ResolvedAt,
	}, nil
}

// ListResolutionsByArticle is the DAG's "graph of what others trust"
// read: every resolver's current honored revision for the article,
// most recently resolved first.
func (r *sqlWikiRepo) ListResolutionsByArticle(ctx context.Context, authorPubkey, dTag string, limit, offset int32) ([]repository.WikiResolution, error) {
	rows, err := r.q.ListWikiResolutionsByArticle(ctx, db.ListWikiResolutionsByArticleParams{
		AuthorPubkey: authorPubkey,
		DTag:         dTag,
		Limit:        int64(limit),
		Offset:       int64(offset),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.WikiResolution, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.WikiResolution{
			ResolverPubkey: row.ResolverPubkey,
			AuthorPubkey:   authorPubkey,
			DTag:           dTag,
			RevisionID:     row.RevisionID,
			ResolvedAt:     row.ResolvedAt,
		})
	}
	return out, nil
}

// SaveRead records the viewer's last read of the article — latest wins
// unconditionally (re-reading clears the changed-since badge, so a
// guard would be exactly backwards).
func (r *sqlWikiRepo) SaveRead(ctx context.Context, read repository.WikiRead) error {
	return r.q.UpsertWikiRead(ctx, db.UpsertWikiReadParams{
		ViewerPubkey: read.ViewerPubkey,
		AuthorPubkey: read.AuthorPubkey,
		DTag:         read.DTag,
		RevisionID:   read.RevisionID,
		ReadAt:       read.ReadAt,
	})
}

// GetRead is the keyed last-read lookup — ErrNotFound when the viewer
// never read the article.
func (r *sqlWikiRepo) GetRead(ctx context.Context, viewer, authorPubkey, dTag string) (repository.WikiRead, error) {
	row, err := r.q.GetWikiRead(ctx, db.GetWikiReadParams{
		ViewerPubkey: viewer,
		AuthorPubkey: authorPubkey,
		DTag:         dTag,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.WikiRead{}, repository.ErrNotFound
		}
		return repository.WikiRead{}, err
	}
	return repository.WikiRead{
		ViewerPubkey: viewer,
		AuthorPubkey: authorPubkey,
		DTag:         dTag,
		RevisionID:   row.RevisionID,
		ReadAt:       row.ReadAt,
	}, nil
}

// HasArticleStake is the wiki.revised trigger: saved, authored or
// proposed on, commented on, or attached — one query over the four
// stake tables, endorsement deliberately absent.
func (r *sqlWikiRepo) HasArticleStake(ctx context.Context, selfPubkey, authorPubkey, dTag string) (bool, error) {
	// sqlc names both author-binding parameters after the column: ?1
	// (self) is AuthorPubkey, ?2 (the article's author) AuthorPubkey_2.
	v, err := r.q.HasWikiArticleStake(ctx, db.HasWikiArticleStakeParams{
		AuthorPubkey:   selfPubkey,
		AuthorPubkey_2: authorPubkey,
		DTag:           dTag,
	})
	if err != nil {
		return false, err
	}
	// SQLite has no boolean column type: the driver hands back the
	// EXISTS result as 0/1 (int64 on most drivers, bool on some).
	switch val := v.(type) {
	case bool:
		return val, nil
	case int64:
		return val != 0, nil
	default:
		return false, fmt.Errorf("wiki: stake query returned %T, want bool or int64", v)
	}
}

// SaveMute sets the article's mute switches. The flags travel as Go
// bools and land as SQLite 0/1 integers, the same no-boolean-type
// conversion HasArticleStake handles from the read side.
func (r *sqlWikiRepo) SaveMute(ctx context.Context, m repository.WikiMute) error {
	return r.q.UpsertWikiMute(ctx, db.UpsertWikiMuteParams{
		AuthorPubkey:    m.AuthorPubkey,
		DTag:            m.DTag,
		MuteRevisions:   boolToInt(m.MuteRevisions),
		HideAttachments: boolToInt(m.HideAttachments),
	})
}

// DeleteMute removes the mute row outright — the wiki.unmute op's
// "both switches off" is a delete, not an all-false upsert, so the
// mutes list stays only articles with some switch still set.
func (r *sqlWikiRepo) DeleteMute(ctx context.Context, authorPubkey, dTag string) error {
	return r.q.DeleteWikiMute(ctx, db.DeleteWikiMuteParams{AuthorPubkey: authorPubkey, DTag: dTag})
}

// GetMute returns the article's current switches, ErrNotFound when
// never muted — the errors.Is mapping every :one getter here carries.
func (r *sqlWikiRepo) GetMute(ctx context.Context, authorPubkey, dTag string) (repository.WikiMute, error) {
	row, err := r.q.GetWikiMute(ctx, db.GetWikiMuteParams{AuthorPubkey: authorPubkey, DTag: dTag})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.WikiMute{}, repository.ErrNotFound
		}
		return repository.WikiMute{}, err
	}
	return repository.WikiMute{
		AuthorPubkey:    authorPubkey,
		DTag:            dTag,
		MuteRevisions:   row.MuteRevisions != 0,
		HideAttachments: row.HideAttachments != 0,
	}, nil
}

// ListMutes returns every muted article with both switches.
func (r *sqlWikiRepo) ListMutes(ctx context.Context) ([]repository.WikiMute, error) {
	rows, err := r.q.ListWikiMutes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.WikiMute, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.WikiMute{
			AuthorPubkey:    row.AuthorPubkey,
			DTag:            row.DTag,
			MuteRevisions:   row.MuteRevisions != 0,
			HideAttachments: row.HideAttachments != 0,
		})
	}
	return out, nil
}

// ListHiddenAttachmentMutes returns just the hide-attachments
// coordinates — only the hidden half, so the post module's set stays
// as small as the preference allows.
func (r *sqlWikiRepo) ListHiddenAttachmentMutes(ctx context.Context) ([]repository.WikiMute, error) {
	rows, err := r.q.ListWikiHiddenAttachmentMutes(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]repository.WikiMute, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.WikiMute{
			AuthorPubkey:    row.AuthorPubkey,
			DTag:            row.DTag,
			HideAttachments: true,
		})
	}
	return out, nil
}

// boolToInt is the 0/1 land-half of the SQLite has-no-boolean rule.
func boolToInt(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

// Backlinks lists the articles referencing (authorPubkey, dTag): forks
// of any of its revisions (by other authors) and other articles whose
// content carries an Obsidian-style [[dTag]] wikilink. One entry per
// referencing article, the fork entries before the wikilink entries.
func (r *sqlWikiRepo) Backlinks(ctx context.Context, authorPubkey, dTag string) ([]repository.WikiBacklink, error) {
	out := []repository.WikiBacklink{}

	forks, err := r.q.ListForkBacklinks(ctx, db.ListForkBacklinksParams{
		AuthorPubkey: authorPubkey,
		DTag:         dTag,
	})
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool, len(forks))
	for _, f := range forks {
		// The forker's own article, not the target's author linking back
		// to themselves.
		if f.AuthorPubkey == authorPubkey {
			continue
		}
		seen[f.AuthorPubkey+"|"+f.DTag] = true
		out = append(out, repository.WikiBacklink{
			AuthorPubkey: f.AuthorPubkey, DTag: f.DTag, Title: f.Title, Kind: "fork",
		})
	}

	links, err := r.q.ListWikilinkBacklinks(ctx, dTag)
	if err != nil {
		return nil, err
	}
	for _, l := range links {
		key := l.AuthorPubkey + "|" + l.DTag
		if seen[key] {
			continue // already a fork backlink; one entry per article
		}
		seen[key] = true
		out = append(out, repository.WikiBacklink{
			AuthorPubkey: l.AuthorPubkey, DTag: l.DTag, Title: l.Title, Kind: "wikilink",
		})
	}
	return out, nil
}

// ForkDescendants lists every fork revision descending from any revision
// of the article, oldest first — same join as Backlinks' fork half, but
// returning full revision rows for the DAG page rather than one summary
// per forking article.
func (r *sqlWikiRepo) ForkDescendants(ctx context.Context, authorPubkey, dTag string, limit, offset int32) ([]repository.WikiRevision, error) {
	var out []repository.WikiRevision
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListWikiForkDescendants(ctx, db.ListWikiForkDescendantsParams{
			AuthorPubkey: authorPubkey,
			DTag:         dTag,
			Limit:        int64(limit),
			Offset:       int64(offset),
		})
		if err != nil {
			return err
		}
		out, err = attachTagsToAllRevisions(ctx, q, rows)
		return err
	})
	return out, err
}

// asInt widens sqlc's interface{} SUM scan into an int — SQLite's SUM
// returns INTEGER or NULL (for no rows), and go-sqlite3 surfaces the
// driver's choice as any rather than a concrete numeric type. The
// pre-v3 engine's wiki service carried the same helper for the same
// query shape.
func asInt(v interface{}) int {
	switch n := v.(type) {
	case int64:
		return int(n)
	case int:
		return n
	case float64:
		return int(n)
	default:
		return 0
	}
}

// LatestRevision returns the article's newest revision this node holds,
// ErrNotFound when it holds none. The marker's revised-recency read: a
// store fact, never a "current version" claim (ADR 0034's resolveCurrent
// owns that).
func (r *sqlWikiRepo) LatestRevision(ctx context.Context, authorPubkey, dTag string) (repository.WikiRevision, error) {
	row, err := r.q.GetWikiLatestRevisionForArticle(ctx, db.GetWikiLatestRevisionForArticleParams{
		AuthorPubkey: authorPubkey, DTag: dTag,
	})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.WikiRevision{}, repository.ErrNotFound
		}
		return repository.WikiRevision{}, err
	}
	return wikiRevisionFromRow(row), nil
}
