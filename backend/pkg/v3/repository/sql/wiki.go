package sql

import (
	"context"
	"database/sql"
	"errors"
	"strings"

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

// Search wraps the caller's term in LIKE wildcards and delegates to the
// generated query (ticket 19 group A). LIKE over title/content rather than
// an FTS5 virtual table: mattn/go-sqlite3 compiles FTS5 only behind the
// sqlite_fts5 build tag every consumer (tests, cmd/hyfae_ffi's Makefile,
// cmd/apidocgen) would have to remember forever, and a title/content
// substring match is honest for the node-local, bounded corpus a wiki
// library actually is. The trimmed-empty short-circuit keeps an all-space
// query from widening into a %-matches-everything scan; a multi-word query
// is one pattern ('foo bar' matches the literal phrase, not words in
// either order — good enough for a v1 search bar, narrower than FTS would
// ever return).
func (r *sqlWikiRepo) Search(ctx context.Context, query string, limit int32) ([]repository.WikiRevision, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return []repository.WikiRevision{}, nil
	}
	pattern := "%" + query + "%"

	var out []repository.WikiRevision
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		rows, err := q.SearchWikiRevisions(ctx, db.SearchWikiRevisionsParams{
			Title:   pattern,
			Content: pattern,
			Limit:   int64(limit),
		})
		if err != nil {
			return err
		}
		r, err := attachTagsToAllRevisions(ctx, q, rows)
		if err != nil {
			return err
		}
		out = r
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []repository.WikiRevision{}
	}
	return out, nil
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
