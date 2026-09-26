package sql

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlRatingRepo struct {
	q *db.Queries
}

func (r *sqlRatingRepo) Save(ctx context.Context, rt repository.Rating) error {
	source := rt.Source
	if source == "" {
		source = repository.RatingSourceCompass
	}
	return r.q.UpsertRating(ctx, db.UpsertRatingParams{
		PostID:       rt.PostID,
		RaterPubkey:  rt.RaterPubkey,
		AuthorPubkey: rt.AuthorPubkey,
		Agreement:    rt.Agreement,
		Quality:      rt.Quality,
		CreatedAt:    rt.CreatedAt,
		Source:       source,
	})
}

func (r *sqlRatingRepo) Get(ctx context.Context, postID, raterPubkey string) (repository.Rating, error) {
	row, err := r.q.GetRating(ctx, db.GetRatingParams{PostID: postID, RaterPubkey: raterPubkey})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.Rating{}, repository.ErrNotFound
		}
		return repository.Rating{}, err
	}
	return ratingFromRow(row), nil
}

func (r *sqlRatingRepo) AverageQualityForAuthorTag(ctx context.Context, rater, author, tag string) (float64, int, error) {
	row, err := r.q.AverageQualityForAuthorTag(ctx, db.AverageQualityForAuthorTagParams{
		RaterPubkey:  rater,
		AuthorPubkey: author,
		Tag:          tag,
	})
	if err != nil {
		return 0, 0, err
	}
	if row.N == 0 || !row.AvgQuality.Valid {
		return 0, 0, nil
	}
	return row.AvgQuality.Float64, int(row.N), nil
}

// SummaryForPosts batches one RatingSummaryForPost query per id. At the
// scale of a single local user's feed (the only consumer), looping is
// simpler than building a dynamic IN-clause per call — and every query
// inside the loop is a COUNT/AVG against the same indexed post_id.
func (r *sqlRatingRepo) SummaryForPosts(ctx context.Context, postIDs []string) (map[string]repository.RatingSummary, error) {
	out := make(map[string]repository.RatingSummary, len(postIDs))
	for _, id := range postIDs {
		row, err := r.q.RatingSummaryForPost(ctx, id)
		if err != nil {
			return nil, err
		}
		if row.NumRaters == 0 {
			continue
		}
		s := repository.RatingSummary{NumRaters: int(row.NumRaters)}
		if row.AvgQuality.Valid {
			s.AvgQuality = row.AvgQuality.Float64
		}
		if row.AvgAgreement.Valid {
			s.AvgAgreement = row.AvgAgreement.Float64
		}
		out[id] = s
	}
	return out, nil
}

func ratingFromRow(row db.Rating) repository.Rating {
	return repository.Rating{
		PostID:       row.PostID,
		RaterPubkey:  row.RaterPubkey,
		AuthorPubkey: row.AuthorPubkey,
		Agreement:    row.Agreement,
		Quality:      row.Quality,
		CreatedAt:    row.CreatedAt,
		Source:       row.Source,
	}
}

// ListByRater returns rater's own rating history, newest first, optionally
// filtered to one ratee (lvp-finishing ticket 03), each row joined with
// the rated post's excerpt and tags for one-round-trip rendering.
func (r *sqlRatingRepo) ListByRater(ctx context.Context, rater, person string, limit int) ([]repository.RatingHistoryItem, error) {
	rows, err := r.q.ListRatingsByRater(ctx, db.ListRatingsByRaterParams{
		RaterPubkey:  rater,
		Column2:      person,
		AuthorPubkey: person,
		Limit:        int64(limit),
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.RatingHistoryItem, len(rows))
	for i, row := range rows {
		out[i] = repository.RatingHistoryItem{
			Rating: repository.Rating{
				PostID:       row.PostID,
				RaterPubkey:  row.RaterPubkey,
				AuthorPubkey: row.AuthorPubkey,
				Agreement:    row.Agreement,
				Quality:      row.Quality,
				CreatedAt:    row.CreatedAt,
				Source:       row.Source,
			},
			Excerpt: row.Excerpt,
			Tags:    strings.Fields(row.Tags),
		}
	}
	return out, nil
}

// --- tag aliases (shelf-mentions) ---

// SaveAlias persists the declaration as given: canonical (sorted) pair
// order is the module's responsibility, the repo treats rows verbatim
// the way every other sql*Repo maps domain onto rows without re-judging.
func (r *sqlRatingRepo) SaveAlias(ctx context.Context, a repository.TagAlias) error {
	return r.q.SaveTagAlias(ctx, db.SaveTagAliasParams{
		TagA:           a.TagA,
		TagB:           a.TagB,
		DeclarerPubkey: a.DeclarerPubkey,
		CreatedAt:      a.CreatedAt,
	})
}

// ListAliases returns every declaration touching tag, newest first. The
// row set is deliberately not trust-filtered: the reader weights or
// discards by its own view of each declarer.
func (r *sqlRatingRepo) ListAliases(ctx context.Context, tag string) ([]repository.TagAlias, error) {
	rows, err := r.q.ListTagAliasesFor(ctx, db.ListTagAliasesForParams{TagA: tag, TagB: tag})
	if err != nil {
		return nil, err
	}
	out := make([]repository.TagAlias, len(rows))
	for i, row := range rows {
		out[i] = repository.TagAlias{
			TagA:           row.TagA,
			TagB:           row.TagB,
			DeclarerPubkey: row.DeclarerPubkey,
			CreatedAt:      row.CreatedAt,
		}
	}
	return out, nil
}
