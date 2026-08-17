package wiki

import (
	"context"
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

// SynthesizedRevision is one author's current head revision under a d-tag, scored by
// the reader's own Web of Trust.
type SynthesizedRevision struct {
	EventID   string
	DTag      string
	AuthorPub string
	Title     string
	Content   string
	WotScore  float64
	CreatedAt int64
}

// SynthesizedArticle is the ranked result of scoring every author's head revision
// under one d-tag.
type SynthesizedArticle struct {
	DTag      string
	Primary   *SynthesizedRevision  // highest WotScore; nil if no revisions exist
	Revisions []SynthesizedRevision // all authors' heads, sorted desc by WotScore
}

// maxCountedNetEndorsements bounds how much net endorsements (endorseCount -
// debunkCount) can move a revision's score, mirroring the frontend's
// radiusForEndorsements clamp (wiki_dag_style.dart) so a single wildly-endorsed
// revision can't dominate ranking any more than it dominates the DAG's visual sizing.
const maxCountedNetEndorsements = 10

// endorsementScoreWeight is the maximum +/- bonus applied on top of CalculateOverallWoT's
// 0-5 scale when net endorsements are at the clamp.
const endorsementScoreWeight = 1.0

// endorsementBonus turns net endorsements into a bounded +/-endorsementScoreWeight
// nudge. See Synthesize's doc comment for why this exists: without it, a reader with no
// personal trust evaluations for anyone gets a flat neutral score for every author, so
// "WoT-ranked" degrades to "most recent wins" — this gives such a reader a real
// community signal to fall back on instead.
func endorsementBonus(endorseCount, debunkCount int64) float64 {
	net := endorseCount - debunkCount
	if net > maxCountedNetEndorsements {
		net = maxCountedNetEndorsements
	}
	if net < -maxCountedNetEndorsements {
		net = -maxCountedNetEndorsements
	}
	return (float64(net) / maxCountedNetEndorsements) * endorsementScoreWeight
}

// Synthesize fetches every author's current head revision for dTag and scores each by
// combining trust.CalculateOverallWoT (direct trust only — NIP-54 articles have no
// natural per-tag category to hang a CalculateWoTScore call on) with a bounded net-
// endorsement bonus/penalty (see endorsementBonus), returning the full ranked set with
// Primary set to the top score. Ties are broken by CreatedAt desc.
//
// The endorsement term matters most for the common case CalculateOverallWoT alone
// handles badly: a reader who hasn't personally rated either author gets the same flat
// neutral score for both (CalculateOverallWoT's documented default), so without any
// other signal, ranking degrades to "whichever revision is newest" — not a meaningful
// WoT pick at all. Net endorsements (already visible to every reader via kind-1985
// labels, regardless of their own rating history) give a real community-trust fallback
// for exactly that case, while direct trust still dominates whenever the reader does
// have an opinion (the ±1.0 bonus can't overturn a real difference in
// CalculateOverallWoT scores wider than that).
func Synthesize(ctx context.Context, db *store.DB, trust *network.Service, dTag string) (*SynthesizedArticle, error) {
	heads, err := db.Q.ListWikiHeadsByDTag(ctx, dTag)
	if err != nil {
		return nil, fmt.Errorf("wiki: list heads for %q: %w", dTag, err)
	}

	revisions := make([]SynthesizedRevision, 0, len(heads))
	for _, h := range heads {
		score := trust.CalculateOverallWoT(ctx, h.AuthorPub)
		if counts, err := db.Q.CountWikiEndorsements(ctx, h.EventID); err == nil {
			score += endorsementBonus(asInt64(counts.EndorseCount), asInt64(counts.DebunkCount))
		}

		revisions = append(revisions, SynthesizedRevision{
			EventID:   h.EventID,
			DTag:      h.DTag,
			AuthorPub: h.AuthorPub,
			Title:     h.Title,
			Content:   h.Content,
			WotScore:  score,
			CreatedAt: h.CreatedAt,
		})
	}

	sort.Slice(revisions, func(i, j int) bool {
		if revisions[i].WotScore != revisions[j].WotScore {
			return revisions[i].WotScore > revisions[j].WotScore
		}
		return revisions[i].CreatedAt > revisions[j].CreatedAt
	})

	synth := &SynthesizedArticle{DTag: dTag, Revisions: revisions}
	if len(revisions) > 0 {
		synth.Primary = &revisions[0]
	}
	return synth, nil
}
