// Package wot owns trust evaluation storage and Web-of-Trust scoring: the
// tag-scoped judgments a user records about other pubkeys, and the scores
// derived from them. It has no dependency on any content-type package
// (twitter, reddit, wiki) or on friendship's gift-wrap transport — those
// depend on wot, not the other way around, so any package can compute or
// look up trust without pulling in unrelated RPC surface.
package wot

import (
	"context"
	"database/sql"
	"strings"

	"github.com/google/uuid"

	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// Evaluation is a single tag-scoped trust judgment to record via Upsert.
type Evaluation struct {
	SubjectPub string
	Tag        string
	Weight     float64
	Agreement  *float64
	Source     string
	Note       string
}

// Upsert records a trust evaluation, ensuring the subject node exists first.
func Upsert(ctx context.Context, db *store.DB, e Evaluation) error {
	_ = db.Q.InsertNode(ctx, e.SubjectPub)

	var agreement sql.NullFloat64
	if e.Agreement != nil {
		agreement = sql.NullFloat64{Float64: *e.Agreement, Valid: true}
	}
	return db.Q.UpsertTrustEvaluation(ctx, dbgen.UpsertTrustEvaluationParams{
		ID:         uuid.New().String(),
		SubjectPub: e.SubjectPub,
		Tag:        e.Tag,
		Weight:     e.Weight,
		Agreement:  agreement,
		Source:     e.Source,
		Note:       sql.NullString{String: e.Note, Valid: e.Note != ""},
	})
}

// Get returns the exact stored evaluation for subjectPub+tag, if any exists.
func Get(ctx context.Context, db *store.DB, subjectPub, tag string) (dbgen.TrustEvaluation, bool) {
	eval, err := db.Q.GetTrustEvaluation(ctx, dbgen.GetTrustEvaluationParams{SubjectPub: subjectPub, Tag: tag})
	if err != nil {
		return dbgen.TrustEvaluation{}, false
	}
	return eval, true
}

// GetAllForSubject returns every tag-scoped evaluation recorded for subjectPub.
func GetAllForSubject(ctx context.Context, db *store.DB, subjectPub string) ([]dbgen.TrustEvaluation, error) {
	return db.Q.GetTrustEvaluationsBySubject(ctx, subjectPub)
}

// MyEvaluations returns every trust evaluation made by the local user, with
// optional post context (the post being reacted to, if any).
func MyEvaluations(ctx context.Context, db *store.DB) ([]dbgen.GetMyTrustEvaluationsRow, error) {
	return db.Q.GetMyTrustEvaluations(ctx)
}

// Weight returns the raw 0.0-1.0 trust weight for subjectPub on tag, walking
// up the tag hierarchy (e.g. "tech/programming/dart" -> "tech/programming" ->
// "tech") until an evaluation is found. Defaults to 0.5 (neutral) if none
// exists anywhere in the hierarchy.
func Weight(ctx context.Context, db *store.DB, subjectPub, tag string) float64 {
	if tag == "" {
		return 0.5
	}
	if eval, ok := Get(ctx, db, subjectPub, tag); ok {
		return eval.Weight
	}
	return Weight(ctx, db, subjectPub, parentTag(tag))
}

// Score computes a 0.0-5.0 WoT score for subjectPub on tag — the public API
// used by twitter/reddit/wiki to rank and gate content by trust.
func Score(ctx context.Context, db *store.DB, subjectPub, tag string) float64 {
	return Weight(ctx, db, subjectPub, tag) * 5.0
}

// Overall averages trust weights across all tags for subjectPub into a single
// 0.0-5.0 score. Deliberately uses only Weight (the quality axis), never
// Agreement: whether readers agree with someone's claims must not blend into
// how much the network trusts their quality — that decoupling is the entire
// point of splitting the two axes.
func Overall(ctx context.Context, db *store.DB, subjectPub string) float64 {
	evals, err := GetAllForSubject(ctx, db, subjectPub)
	if err != nil || len(evals) == 0 {
		return 2.5 // Neutral default
	}

	var sum float64
	for _, e := range evals {
		sum += e.Weight
	}
	return (sum / float64(len(evals))) * 5.0
}

// Agreement returns the raw -1.0..1.0 agreement value for subjectPub on tag,
// walking up the tag hierarchy like Weight, skipping rows whose agreement is
// unset (not every evaluation carries a stance — e.g. wiki accept-version trust
// bumps only ever mean quality). Defaults to 0.0 (neutral) if none exists
// anywhere in the hierarchy — 0.0, not 0.5 like Weight, since agreement's scale
// is centered on zero, not the 0-1 quality scale.
func Agreement(ctx context.Context, db *store.DB, subjectPub, tag string) float64 {
	if tag == "" {
		return 0.0
	}
	if eval, ok := Get(ctx, db, subjectPub, tag); ok && eval.Agreement.Valid {
		return eval.Agreement.Float64
	}
	return Agreement(ctx, db, subjectPub, parentTag(tag))
}

// OverallAgreement averages agreement across every tag row for subjectPub that
// carries one (rows with no stance are skipped, not treated as 0.0), defaulting
// to 0.0 (neutral) when none exist.
func OverallAgreement(ctx context.Context, db *store.DB, subjectPub string) float64 {
	evals, err := GetAllForSubject(ctx, db, subjectPub)
	if err != nil || len(evals) == 0 {
		return 0.0
	}

	var sum float64
	var n int
	for _, e := range evals {
		if e.Agreement.Valid {
			sum += e.Agreement.Float64
			n++
		}
	}
	if n == 0 {
		return 0.0
	}
	return sum / float64(n)
}

// parentTag extracts the parent tag from a hierarchical tag.
// e.g., "tech/programming/dart" -> "tech/programming"
func parentTag(tag string) string {
	idx := strings.LastIndex(tag, "/")
	if idx == -1 {
		return ""
	}
	return tag[:idx]
}
