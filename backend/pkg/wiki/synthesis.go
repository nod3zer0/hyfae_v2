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

// Synthesize fetches every author's current head revision for dTag and scores each via
// trust.CalculateOverallWoT (direct trust only — NIP-54 articles have no natural
// per-tag category to hang a CalculateWoTScore call on), returning the full ranked set
// with Primary set to the top score. Ties are broken by CreatedAt desc.
func Synthesize(ctx context.Context, db *store.DB, trust *network.Service, dTag string) (*SynthesizedArticle, error) {
	heads, err := db.Q.ListWikiHeadsByDTag(ctx, dTag)
	if err != nil {
		return nil, fmt.Errorf("wiki: list heads for %q: %w", dTag, err)
	}

	revisions := make([]SynthesizedRevision, 0, len(heads))
	for _, h := range heads {
		revisions = append(revisions, SynthesizedRevision{
			EventID:   h.EventID,
			DTag:      h.DTag,
			AuthorPub: h.AuthorPub,
			Title:     h.Title,
			Content:   h.Content,
			WotScore:  trust.CalculateOverallWoT(ctx, h.AuthorPub),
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
