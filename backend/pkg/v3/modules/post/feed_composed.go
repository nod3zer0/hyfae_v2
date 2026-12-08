package post

import (
	"context"
	"fmt"
	"sort"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// composedFeed reads the already-materialized projection once. Surface
// filtering stays a read-time concern; rating, trust, campaign, and posting
// rate computations belong to the write-time projection, not this path.
func (p *Post) composedFeed(ctx context.Context, candidates []network.Note, rank FeedRankParams, tags []string, authors map[string]struct{}, before *FeedCursor, limit int) (composedFeedPage, error) {
	rank.DisagreementZone = p.disagreementZone(ctx, rank, tags)
	poolStore, ok := any(p.ownerStore).(repository.FeedPoolStore)
	if !ok || poolStore.FeedPools() == nil {
		return composedFeedPage{}, fmt.Errorf("post: materialized feed pools are not configured")
	}
	selected := make(map[string]struct{}, len(candidates))
	for _, note := range candidates {
		selected[note.ID] = struct{}{}
	}
	stored, err := poolStore.FeedPools().List(ctx)
	if err != nil {
		return composedFeedPage{}, err
	}
	rows := make([]repository.FeedPoolRow, 0, min(len(stored), len(selected)))
	for _, row := range stored {
		if _, matches := selected[row.Note.ID]; matches {
			rows = append(rows, row)
		}
	}

	var asks []repository.FeedAsk
	if askStore, ok := any(p.ownerStore).(repository.FeedAskStore); ok && askStore.FeedAsks() != nil {
		unresolved, err := askStore.FeedAsks().ListUnresolved(ctx)
		if err != nil {
			return composedFeedPage{}, err
		}
		for _, ask := range unresolved {
			if !feedAskEligible(ask, tags, authors) {
				continue
			}
			asks = append(asks, ask)
		}
	}
	sort.SliceStable(asks, func(i, j int) bool {
		if asks[i].AskedAt != asks[j].AskedAt {
			return asks[i].AskedAt < asks[j].AskedAt
		}
		return asks[i].ID < asks[j].ID
	})
	return composeFeedPage(rows, asks, p.self, rank, before, limit), nil
}

// feedAskEligible keeps alias work on a relevant tag and person asks on
// their profile/author-intersection surface, while allowing Home/aggregate
// reads to present unanswered graph-input work. The pool cursor then holds
// the served-set so a broad ask cannot consume a slot on every next page.
func feedAskEligible(ask repository.FeedAsk, tags []string, authors map[string]struct{}) bool {
	if ask.Kind == "alias" {
		for _, wanted := range tags {
			if ask.TagA == wanted || ask.TagB == wanted {
				return true
			}
		}
		return len(tags) == 0
	}
	if len(authors) == 0 || ask.SubjectPubkey == "" {
		return true
	}
	_, ok := authors[ask.SubjectPubkey]
	return ok
}

// disagreementZone derives the 6c bridge-agreement visibility term's
// per-reader input from the reader's own alignment history: for each tag
// the read is scoped to, every endorser the reader has co-judged posts
// with decays to a matched-fraction of (prediction, truth) pairs; an
// endorser below neutral (fraction < 0.5) with two-plus pairs enters the
// reader's disagreement zone with weight (0.5 - fraction). Empty read
// scopes skip the term (fail-open: no tags, no zone), and an empty zone
// leaves the composition byte-identical.
//
// The pair aging mirrors the rating module's alignment recompute (one
// half-life from the pair's newer half; neutral predictions or truths
// are not trials; compass pairs full mass, derived pairs scrap mass) so
// the zone tracks the same evidence the alignment evidence rows carry.
func (p *Post) disagreementZone(ctx context.Context, rank FeedRankParams, tags []string) map[string]float64 {
	if len(tags) == 0 || p.self == "" || p.ratings == nil {
		return nil
	}
	if _, ok := any(p.ownerStore).(interface {
		ReaderAlignmentZones(ctx context.Context, self, tag string) ([]repository.EndorserAlignment, error)
	}); !ok {
		return nil
	}
	now := time.Now()
	type tally struct {
		mass, matched float64
	}
	byEndorser := map[string]*tally{}
	for _, tag := range tags {
		pairs, err := p.ratings.ReaderAlignmentZones(ctx, p.self, tag)
		if err != nil || len(pairs) == 0 {
			continue
		}
		for _, pair := range pairs {
			t := byEndorser[pair.EndorserPubkey]
			if t == nil {
				t = &tally{}
				byEndorser[pair.EndorserPubkey] = t
			}
			mass, matched := bridgePairEvidence(pair, now)
			t.mass += mass
			t.matched += matched
		}
	}
	if len(byEndorser) == 0 {
		return nil
	}
	zone := make(map[string]float64, len(byEndorser))
	for endorser, t := range byEndorser {
		if t.mass <= 0 || t.matched/t.mass >= 0.5 {
			continue
		}
		zone[endorser] = 0.5 - t.matched/t.mass
	}
	return zone
}

// bridgePairEvidence is the post-module view of one alignment pair,
// aged to now — the same rule the rating module's recompute applies
// (the zone must track the same evidence the trust engine does).
func bridgePairEvidence(p repository.EndorserAlignment, now time.Time) (mass, matched float64) {
	if p.EndorserAgreement == 0 || p.SelfQuality == 0.5 {
		return 0, 0
	}
	m := 0.25 // derived pair mass (rating's implicitPairMass)
	if p.EndorserSource == repository.RatingSourceCompass {
		m = 1.0 // stated pair mass (rating's implicitCompassPairMass)
	}
	at := p.EndorserCreatedAt
	if p.SelfCreatedAt > at {
		at = p.SelfCreatedAt
	}
	f := m * wot.DecayFactor(time.Unix(at, 0), now)
	if p.EndorserAgreement*(2*p.SelfQuality-1) > 0 {
		return f, f
	}
	return f, 0
}
