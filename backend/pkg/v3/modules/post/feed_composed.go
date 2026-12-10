package post

import (
	"context"
	"fmt"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

// composedFeed reads the already-materialized projection once. Surface
// filtering stays a read-time concern; rating, trust, campaign, and posting
// rate computations belong to the write-time projection, not this path.
func (p *Post) composedFeed(ctx context.Context, candidates []network.Note, rank FeedRankParams, tags []string, authors map[string]struct{}, before *FeedCursor, limit int) (composedFeedPage, error) {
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
