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
	// The background drain's freshness bridge: notes the materialized
	// table does not hold yet (created inside the drain's debounce
	// window) project as provisional rows, so a just-created post is
	// feed-visible on the very next read — the contract
	// TestPost_CreateThenFeedFindsItByTag pins — without any foreground
	// rebuild. Provisioned ids re-select against the candidate set; the
	// drain's full pass then replaces them with materialized rows.
	if provisioner, ok := poolStore.FeedPools().(repository.FeedPoolProvisioner); ok {
		missing := make([]string, 0, len(selected)-len(rows))
		seen := make(map[string]struct{}, len(rows))
		for _, row := range rows {
			seen[row.Note.ID] = struct{}{}
		}
		for id := range selected {
			if _, held := seen[id]; !held {
				missing = append(missing, id)
			}
		}
		if len(missing) > 0 {
			provisional, err := provisioner.Provisional(ctx, missing)
			if err == nil && len(provisional) > 0 {
				for _, row := range provisional {
					if _, matches := selected[row.Note.ID]; matches {
						rows = append(rows, row)
					}
				}
			}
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
	page := composeFeedPage(rows, asks, p.self, rank, before, limit)
	// The full-feed fallback (ADR 0032's own doctrine: a full page of
	// mixed composition beats a thin one): the composed page fills
	// from the POOL PROJECTION's rows — a candidate the projection
	// has not materialized (the drain defers during foreground ops,
	// or its classification dropped the row) never entered the pools
	// at all, and a quota mix that under-serves the surviving
	// classes thins the page further. Whatever the composition left
	// unserved of the read's own candidate set backfills the page in
	// recency order, deduped against what was served. The Read flag
	// and the cursor's served-set ride unchanged — the gap's posts
	// are first-class members of this read's answer, not a separate
	// tier.
	if len(page.notes) < limit && len(candidates) > len(page.notes) {
		served := make(map[string]struct{}, len(page.notes))
		for _, n := range page.notes {
			served[n.ID] = struct{}{}
		}
		gap := make([]network.Note, 0, len(candidates)-len(page.notes))
		for _, n := range candidates {
			if _, done := served[n.ID]; done {
				continue
			}
			served[n.ID] = struct{}{}
			gap = append(gap, n)
		}
		if len(gap) > 0 {
			sort.SliceStable(gap, func(i, j int) bool {
				if !gap[i].Timestamp.Equal(gap[j].Timestamp) {
					return gap[i].Timestamp.After(gap[j].Timestamp)
				}
				return gap[i].ID > gap[j].ID
			})
			room := limit - len(page.notes)
			if room > 0 {
				if room > len(gap) {
					room = len(gap)
				}
				page.notes = append(page.notes, gap[:room]...)
				if page.locality != nil {
					rowsByID := make(map[string]repository.FeedPoolRow, len(rows))
					for _, row := range rows {
						rowsByID[row.Note.ID] = row
					}
					for _, note := range gap[:room] {
						row, ok := rowsByID[note.ID]
						if !ok {
							row = repository.FeedPoolRow{Note: note, Unknown: true}
						}
						page.locality[note.ID] = classifyLocality(row, p.self)
					}
				}
				if page.hasMore || len(gap) > room {
					page.hasMore = true
				}
			}
		}
	}
	return page, nil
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
