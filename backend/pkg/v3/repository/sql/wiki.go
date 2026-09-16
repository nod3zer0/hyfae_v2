package sql

import (
	"context"
	"database/sql"
	"errors"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlWikiRepo struct {
	pool *sql.DB
	q    *db.Queries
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

func (r *sqlWikiRepo) ListRevisions(ctx context.Context, authorPubkey, dTag string) ([]repository.WikiRevision, error) {
	var out []repository.WikiRevision
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.ListWikiRevisionsByArticle(ctx, db.ListWikiRevisionsByArticleParams{
			AuthorPubkey: authorPubkey,
			DTag:         dTag,
		})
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

func (r *sqlWikiRepo) ListMergeRequests(ctx context.Context, targetAuthorPubkey, targetDTag string) ([]repository.WikiMergeRequest, error) {
	rows, err := r.q.ListWikiMergeRequestsByTarget(ctx, db.ListWikiMergeRequestsByTargetParams{
		TargetAuthorPubkey: targetAuthorPubkey,
		TargetDTag:         targetDTag,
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
