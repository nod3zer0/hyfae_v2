package wot

import (
	"context"
	"database/sql"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// RecordPostRating stores the local user's own two-axis rating of a specific
// post, then recomputes and caches the affected author+tag trust_evaluation
// rows as the average of every post_rating for that author's posts carrying
// that tag. trust_evaluation stays an O(1) indexed lookup for every existing
// wot.Weight/Score/Overall caller (twitter/wiki feed rendering calls these
// per-post, per-tag) — this recomputes on write instead of joining live on read.
//
// Returns the recomputed per-tag aggregates (author + tag + new weight/agreement)
// so callers can log or broadcast each affected tag — a single post can carry
// several tags, each getting its own updated trust_evaluation row.
func RecordPostRating(ctx context.Context, db *store.DB, postEventID string, weight float64, agreement *float64, source string) ([]Evaluation, error) {
	var agreementSQL sql.NullFloat64
	if agreement != nil {
		agreementSQL = sql.NullFloat64{Float64: *agreement, Valid: true}
	}
	if err := db.Q.UpsertPostRating(ctx, dbgen.UpsertPostRatingParams{
		PostEventID: postEventID,
		Weight:      weight,
		Agreement:   agreementSQL,
		Source:      source,
	}); err != nil {
		return nil, err
	}

	post, err := db.Q.GetPostById(ctx, postEventID)
	if err != nil {
		return nil, err
	}

	tags, err := db.Q.GetPostTags(ctx, postEventID)
	if err != nil {
		return nil, err
	}

	var updated []Evaluation
	for _, t := range tags {
		avg, err := db.Q.GetAuthorTagRatingAverage(ctx, dbgen.GetAuthorTagRatingAverageParams{
			AuthorPub: post.AuthorPub,
			TagName:   t.TagName,
		})
		if err != nil || avg.N == 0 || !avg.AvgWeight.Valid {
			continue
		}

		eval := Evaluation{
			SubjectPub: post.AuthorPub,
			Tag:        t.TagName,
			Weight:     avg.AvgWeight.Float64,
			Source:     "post-aggregate",
		}
		if avg.AvgAgreement.Valid {
			a := avg.AvgAgreement.Float64
			eval.Agreement = &a
		}
		if err := Upsert(ctx, db, eval); err != nil {
			return updated, err
		}
		updated = append(updated, eval)
	}

	return updated, nil
}
