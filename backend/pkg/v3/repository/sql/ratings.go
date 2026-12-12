package sql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlRatingRepo struct {
	// pool is nil in WithTx-scoped stores: withTx then reuses the
	// caller's transaction instead of starting a nested one.
	pool *sql.DB
	q    *db.Queries
	// aliasDB is the alias-ratings query seam (aliases.go): the same
	// pool in the plain store, the surrounding transaction in a
	// WithTx-scoped store.
	aliasDB aliasQueryDB
	pools   *sqlFeedPoolRepo
	asks    *sqlFeedAskRepo
}

func (r *sqlRatingRepo) Save(ctx context.Context, rt repository.Rating) error {
	source := rt.Source
	if source == "" {
		source = repository.RatingSourceCompass
	}
	// One transaction: the upsert and the co-rating legs it may flip are
	// one fact, and every consumer of the legs table reads it
	// materialized — a crash between the upsert and the rewrite must
	// never leave stale legs behind.
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		if err := q.UpsertRating(ctx, db.UpsertRatingParams{
			PostID:        rt.PostID,
			RaterPubkey:   rt.RaterPubkey,
			AuthorPubkey:  rt.AuthorPubkey,
			Agreement:     rt.Agreement,
			Quality:       rt.Quality,
			CreatedAt:     rt.CreatedAt,
			Source:        source,
			SourceEventID: sql.NullString{String: rt.SourceEventID, Valid: rt.SourceEventID != ""},
		}); err != nil {
			return err
		}
		// Ticket 09's refresh-on-ingest discipline: the upsert above may
		// have created a co-rating or flipped a pair's conflict on this
		// post, and every consumer of the legs table reads it
		// materialized, never recomputed.
		return refreshCoRaterQ(ctx, q, rt.PostID, rt.RaterPubkey)
	})
	if err == nil && r.pools != nil {
		r.pools.refreshAfterMutation(ctx)
	}
	return err
}

func (r *sqlRatingRepo) RefreshCoRater(ctx context.Context, postID, rater string) error {
	return refreshCoRaterQ(ctx, r.q, postID, rater)
}

func refreshCoRaterQ(ctx context.Context, q *db.Queries, postID, rater string) error {
	if err := q.DeleteCoRatingsForPostRater(ctx, db.DeleteCoRatingsForPostRaterParams{
		PostID: postID,
		RaterA: rater,
	}); err != nil {
		return err
	}
	return q.InsertCoRatingsForPostRater(ctx, db.InsertCoRatingsForPostRaterParams{
		PostID:      postID,
		RaterPubkey: rater,
	})
}

func (r *sqlRatingRepo) CoRatedStats(ctx context.Context, rater string) ([]repository.CoRatingStat, error) {
	rows, err := r.q.CoRatedStats(ctx, rater)
	if err != nil {
		return nil, err
	}
	out := make([]repository.CoRatingStat, 0, len(rows))
	for _, row := range rows {
		partner, _ := row.Partner.(string) // CASE over two TEXT columns
		conflicts, _ := row.Conflicts.(int64)
		out = append(out, repository.CoRatingStat{
			Partner:   partner,
			CoRated:   int(row.CoRated),
			Conflicts: int(conflicts),
		})
	}
	return out, nil
}

func (r *sqlRatingRepo) RebuildCoRatings(ctx context.Context) error {
	if err := r.q.DeleteAllCoRatings(ctx); err != nil {
		return err
	}
	return r.q.InsertAllCoRatings(ctx)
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

func (r *sqlRatingRepo) QualityHistoryForAuthorTag(ctx context.Context, rater, author, tag string) ([]repository.QualityPoint, error) {
	rows, err := r.q.QualityHistoryForAuthorTag(ctx, db.QualityHistoryForAuthorTagParams{
		RaterPubkey:  rater,
		AuthorPubkey: author,
		Tag:          tag,
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.QualityPoint, len(rows))
	for i, row := range rows {
		out[i] = repository.QualityPoint{Quality: row.Quality, CreatedAt: row.CreatedAt}
	}
	return out, nil
}

// SummaryForPosts batches one RatingSummaryForPost query per id. At the
// scale of a single local user's feed (the only consumer), looping is
// simpler than building a dynamic IN-clause per call — and every query
// inside the loop is a COUNT/AVG against the same indexed post_id.
// RatingsForPost returns the per-rater rows behind the crowd summary
// (subjective-logic ticket 15): the fold happens in Go because the
// viewer's WoT confidence per rater is not a quantity SQL can see.
func (r *sqlRatingRepo) RatingsForPost(ctx context.Context, postID string) ([]repository.QualityRating, error) {
	rows, err := r.q.ListRatingsByPost(ctx, postID)
	if err != nil {
		return nil, err
	}
	out := make([]repository.QualityRating, len(rows))
	for i, row := range rows {
		out[i] = repository.QualityRating{
			PostID: postID, RaterPubkey: row.RaterPubkey,
			AuthorPubkey: row.AuthorPubkey, Quality: row.Quality,
		}
	}
	return out, nil
}

// RatingsForPosts is the batched per-rater read behind the crowd
// summaries (the sweep's performance M1, ticket 12): one json_each
// pass over the page's rated ids replaces the per-note
// RatingsForPost loop the engagement walk otherwise pays. The pool
// runs it directly (the attachTagsBatched shape) — the in-tx scopes
// have no ratings batch caller, so the single-connection deadlock
// never arises here.
func (r *sqlRatingRepo) RatingsForPosts(ctx context.Context, postIDs []string) (map[string][]repository.QualityRating, error) {
	out := make(map[string][]repository.QualityRating, len(postIDs))
	if len(postIDs) == 0 {
		return out, nil
	}
	idsJSON, err := json.Marshal(postIDs)
	if err != nil {
		return nil, fmt.Errorf("marshal post ids: %w", err)
	}
	const ratingsQuery = `SELECT r.post_id, r.rater_pubkey, r.author_pubkey, r.quality
FROM ratings r
WHERE r.post_id IN (SELECT value FROM json_each(?))
ORDER BY r.post_id ASC, r.rater_pubkey ASC`
	rows, err := r.aliasDB.QueryContext(ctx, ratingsQuery, string(idsJSON))
	if err != nil {
		return nil, fmt.Errorf("batch post ratings: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var postID, rater, author string
		var quality float64
		if err := rows.Scan(&postID, &rater, &author, &quality); err != nil {
			return nil, fmt.Errorf("scan post rating: %w", err)
		}
		out[postID] = append(out[postID], repository.QualityRating{
			PostID: postID, RaterPubkey: rater,
			AuthorPubkey: author, Quality: quality,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate post ratings: %w", err)
	}
	return out, nil
}

func (r *sqlRatingRepo) SummaryForPosts(ctx context.Context, postIDs []string) (map[string]repository.RatingSummary, error) {
	out := make(map[string]repository.RatingSummary, len(postIDs))
	// One read snapshot across the whole batch, exactly as the query's
	// comment prescribes (sqlc's sqlite engine has no slice/IN-list
	// support, so the batch is N queries inside a single transaction): a
	// concurrent rating write can never interleave between two posts'
	// aggregates and tear the read.
	err := withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		for _, id := range postIDs {
			row, err := q.RatingSummaryForPost(ctx, id)
			if err != nil {
				return err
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
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func ratingFromRow(row db.Rating) repository.Rating {
	return repository.Rating{
		PostID:        row.PostID,
		RaterPubkey:   row.RaterPubkey,
		AuthorPubkey:  row.AuthorPubkey,
		Agreement:     row.Agreement,
		Quality:       row.Quality,
		CreatedAt:     row.CreatedAt,
		Source:        row.Source,
		SourceEventID: row.SourceEventID.String,
	}
}

// GetBySourceEvent is the NIP-09 retraction lookup: which derived row
// came from this wire event. Compass rows never match.
func (r *sqlRatingRepo) GetBySourceEvent(ctx context.Context, sourceEventID string) (repository.Rating, error) {
	row, err := r.q.GetRatingBySourceEvent(ctx, sql.NullString{String: sourceEventID, Valid: true})
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return repository.Rating{}, repository.ErrNotFound
		}
		return repository.Rating{}, err
	}
	return ratingFromRow(row), nil
}

// DeleteBySourceEvent retracts the derived row a NIP-09 deletion named.
func (r *sqlRatingRepo) DeleteBySourceEvent(ctx context.Context, sourceEventID string) (int64, error) {
	return r.q.DeleteRatingBySourceEvent(ctx, sql.NullString{String: sourceEventID, Valid: true})
}

// EndorserAlignmentForTag returns every (endorser lean, self quality,
// endorser source) pair over posts carrying tag that both parties have
// judged — mechanism A's material.
// ReaderAlignmentZones implements the 6c per-reader material: the same
// alignment rows EndorserAlignmentForTag returns, aggregated across all
// endorsers the reader has co-judged with under the tag.
func (r *sqlRatingRepo) ReaderAlignmentZones(ctx context.Context, self, tag string) ([]repository.EndorserAlignment, error) {
	rows, err := r.q.ReaderAlignmentZones(ctx, db.ReaderAlignmentZonesParams{
		RaterPubkey:   self,
		RaterPubkey_2: self,
		Tag:           tag,
	})
	if err != nil {
		return nil, fmt.Errorf("ratings: reader alignment zones for tag %q: %w", tag, err)
	}
	out := make([]repository.EndorserAlignment, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.EndorserAlignment{
			EndorserPubkey:    row.EndorserPubkey,
			EndorserAgreement: row.EndorserAgreement,
			SelfQuality:       row.SelfQuality,
			EndorserSource:    row.EndorserSource,
			EndorserCreatedAt: row.EndorserCreatedAt,
			SelfCreatedAt:     row.SelfCreatedAt,
		})
	}
	return out, nil
}

func (r *sqlRatingRepo) EndorserAlignmentForTag(ctx context.Context, endorser, self, tag string) ([]repository.EndorserAlignment, error) {
	rows, err := r.q.EndorserAlignmentForTag(ctx, db.EndorserAlignmentForTagParams{
		RaterPubkey:   endorser,
		RaterPubkey_2: self,
		Tag:           tag,
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.EndorserAlignment, len(rows))
	for i, row := range rows {
		out[i] = repository.EndorserAlignment{
			EndorserAgreement: row.EndorserAgreement,
			SelfQuality:       row.SelfQuality,
			EndorserSource:    row.EndorserSource,
			EndorserCreatedAt: row.EndorserCreatedAt,
			SelfCreatedAt:     row.SelfCreatedAt,
		}
	}
	return out, nil
}

// ListRatersOfPost returns every rater of a post except exclude, all
// sources — see the interface doc for why the old derived-only filter
// is gone.
func (r *sqlRatingRepo) ListRatersOfPost(ctx context.Context, postID, exclude string) ([]string, error) {
	rows, err := r.q.ListRatersOfPost(ctx, db.ListRatersOfPostParams{
		PostID:      postID,
		RaterPubkey: exclude,
	})
	if err != nil {
		return nil, err
	}
	out := make([]string, len(rows))
	for i, row := range rows {
		out[i] = row
	}
	return out, nil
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
				PostID:        row.PostID,
				RaterPubkey:   row.RaterPubkey,
				AuthorPubkey:  row.AuthorPubkey,
				Agreement:     row.Agreement,
				Quality:       row.Quality,
				CreatedAt:     row.CreatedAt,
				Source:        row.Source,
				SourceEventID: row.SourceEventID.String,
			},
			Excerpt: row.Excerpt,
			Tags:    strings.Fields(row.Tags),
		}
	}
	return out, nil
}

// AvgAgreementByTagAuthor is the feed builder's stance model, per-tag
// tier (ADR 0033): self's own average stated agreement with each rated
// author PER TAG. Viewer-local by construction -- it aggregates only
// ratings this node itself stated, and its only consumer is ordering
// this viewer's own feed: never rendered, never propagated, never an
// input to trust (ADR 0009's amendment, quoted in the query).
func (r *sqlRatingRepo) AvgAgreementByTagAuthor(ctx context.Context, rater string) (map[string]map[string]float64, error) {
	rows, err := r.q.AvgAgreementByTagAuthor(ctx, rater)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]float64, len(rows))
	for _, row := range rows {
		if !row.AvgAgreement.Valid {
			continue
		}
		if out[row.Tag] == nil {
			out[row.Tag] = map[string]float64{}
		}
		out[row.Tag][row.AuthorPubkey] = row.AvgAgreement.Float64
	}
	return out, nil
}

// AvgAgreementByAuthor is the network map's agreement axis: self's own
// explicit (compass) agreement averaged per rated author. Derived rows
// (repost/reaction) are filtered out in the query — their agreement is
// the wire's implicit lean, not a value this node stated, and averaging
// the two would blur what the axis claims to show. ADR 0009 holds:
// this is a display aggregate of rater's own stated values, never an
// input to trust.
func (r *sqlRatingRepo) AvgAgreementByAuthor(ctx context.Context, rater string) (map[string]float64, error) {
	rows, err := r.q.AvgAgreementByAuthor(ctx, rater)
	if err != nil {
		return nil, err
	}
	out := make(map[string]float64, len(rows))
	for _, row := range rows {
		if !row.AvgAgreement.Valid {
			continue
		}
		out[row.AuthorPubkey] = row.AvgAgreement.Float64
	}
	return out, nil
}

// --- tag aliases (shelf-mentions) ---

// SaveAlias persists the declaration as given: canonical (sorted) pair
// order is the module's responsibility, the repo treats rows verbatim
// the way every other sql*Repo maps domain onto rows without re-judging.
func (r *sqlRatingRepo) saveLegacyAlias(ctx context.Context, a repository.TagAlias) error {
	return r.q.SaveTagAlias(ctx, db.SaveTagAliasParams{
		TagA:           a.TagA,
		TagB:           a.TagB,
		DeclarerPubkey: a.DeclarerPubkey,
		CreatedAt:      a.CreatedAt,
	})
}

// HotRated is the ratings axis of ADR 0032's hot list: posts with at
// least minCount ratings since the window opened, hottest first.
// Derived rows (source repost/reaction) count too - an endorsement is
// engagement whether stated or implied.
func (r *sqlRatingRepo) HotRated(ctx context.Context, since int64, minCount, limit int) ([]repository.EngagementCount, error) {
	rows, err := r.q.HotRatedPosts(ctx, db.HotRatedPostsParams{
		CreatedAt: since,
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
