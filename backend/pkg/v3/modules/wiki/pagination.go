package wiki

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

const (
	defaultWikiPageLimit int32 = 50
	maxWikiPageLimit     int32 = 200
	wikiResolvePageLimit int32 = 200
)

func normalizeWikiPage(limit, offset int32) (int32, int32) {
	if limit <= 0 {
		limit = defaultWikiPageLimit
	}
	if limit > maxWikiPageLimit {
		limit = maxWikiPageLimit
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// trimWikiPage turns a limit+1 repository read into the public page and its
// exact continuation flag, avoiding an empty extra request at a page boundary.
func trimWikiPage[T any](rows []T, limit int32) ([]T, bool) {
	if len(rows) <= int(limit) {
		return rows, false
	}
	return rows[:limit], true
}

func reverseWikiRevisions(revisions []repository.WikiRevision) {
	for left, right := 0, len(revisions)-1; left < right; left, right = left+1, right-1 {
		revisions[left], revisions[right] = revisions[right], revisions[left]
	}
}

// readAllRevisions preserves resolveCurrent, blame, and merge-lineage correctness:
// those algorithms need every row, so they consume bounded newest-first pages
// instead of treating a display page as a complete history. This deliberately
// bounds each SQL result, not the total work of resolving an adversarially
// huge article; total stored evidence remains an ingestion-budget concern.
func readAllRevisions(ctx context.Context, store repository.WikiRepository, authorPubkey, dTag string) ([]repository.WikiRevision, error) {
	var all []repository.WikiRevision
	for offset := int32(0); ; {
		page, err := store.ListRevisions(ctx, authorPubkey, dTag, wikiResolvePageLimit, offset)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < int(wikiResolvePageLimit) {
			break
		}
		offset += int32(len(page))
	}
	reverseWikiRevisions(all)
	return all, nil
}

func readAllEndorsements(ctx context.Context, store repository.WikiRepository, authorPubkey, dTag string) ([]repository.WikiEndorsement, error) {
	var all []repository.WikiEndorsement
	for offset := int32(0); ; {
		page, err := store.ListEndorsementsByArticle(ctx, authorPubkey, dTag, wikiResolvePageLimit, offset)
		if err != nil {
			return nil, err
		}
		all = append(all, page...)
		if len(page) < int(wikiResolvePageLimit) {
			return all, nil
		}
		offset += int32(len(page))
	}
}
