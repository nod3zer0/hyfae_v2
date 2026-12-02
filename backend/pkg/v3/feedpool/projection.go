// Package feedpool contains the domain primitives shared by materialized-pool
// writes and composed-feed reads. It deliberately has no storage dependencies:
// SQL owns persistence, while the post module owns surface eligibility.
package feedpool

import (
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

const QualityPriorMass = 2.0

type QualityProjection struct {
	P         float64
	Qualified bool
	Mass      float64
	Raters    int
}

// ProjectQuality fuses external quality ratings using the viewer's confidence
// in each rater under the post's own tags. Unknown raters are unqualified, not
// negative evidence; a self-rating is never external validation.
func ProjectQuality(rows []repository.QualityRating, engine *wot.WoTEngine, tags []string, postAuthor string) QualityProjection {
	var r, w float64
	contributors := 0
	for _, row := range rows {
		if row.RaterPubkey == postAuthor {
			continue
		}
		confidence := RaterConfidence(engine, tags, row.RaterPubkey)
		if confidence <= 0 {
			continue
		}
		evidence := wot.FromLean(row.Quality, 1)
		r += confidence * evidence.R
		w += confidence * evidence.W
		contributors++
	}
	if contributors == 0 {
		return QualityProjection{P: 0.5}
	}
	total := r + w + QualityPriorMass
	return QualityProjection{
		P: r/total + 0.5*(QualityPriorMass/total), Qualified: true,
		Mass: r + w, Raters: contributors,
	}
}

func RaterConfidence(engine *wot.WoTEngine, tags []string, rater string) float64 {
	if engine == nil {
		return 0
	}
	bestP, bestU := -1.0, 0.0
	found := false
	for _, tag := range tags {
		if p, u, ok := engine.GetOpinion(tag, rater); ok && (!found || p > bestP) {
			bestP, bestU, found = p, u, true
		}
	}
	if found {
		return 1 - bestU
	}
	if _, u, ok := engine.GetOpinion("", rater); ok {
		return 1 - u
	}
	return 0
}

// AuthorTrust resolves trust over the post's own tags, falling back to the
// overall opinion. Absence from the graph is neutral 0.5, never false zero.
func AuthorTrust(engine *wot.WoTEngine, tags []string, pubkey string) float64 {
	if engine == nil {
		return 0.5
	}
	best, found := 0.0, false
	for _, tag := range tags {
		if score, ok := engine.GetScore(tag, pubkey); ok && (!found || score > best) {
			best, found = score, true
		}
	}
	if found {
		return best
	}
	if score := engine.OverallScore(pubkey); score > 0 {
		return score
	}
	if engine.Known(pubkey) {
		return 0
	}
	return 0.5
}

// CampaignKey is the normalized 80-rune prefix used only to suppress the same
// campaign when it is restated by DIFFERENT authors.
func CampaignKey(content string) string {
	var b strings.Builder
	lastSpace := false
	n := 0
	for _, r := range strings.ToLower(content) {
		if n >= 80 {
			break
		}
		switch {
		case r == ' ' || r == '\t' || r == '\n':
			if !lastSpace {
				b.WriteByte(' ')
				n++
			}
			lastSpace = true
		case r == ',' || r == '.' || r == '!' || r == '?' || r == ';' || r == ':' ||
			r == '"' || r == '\'' || r == '-' || r == '(' || r == ')':
			lastSpace = false
		default:
			b.WriteRune(r)
			n++
			lastSpace = false
		}
	}
	return b.String()
}
