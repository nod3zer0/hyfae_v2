package moderation

import (
	"context"
	"sort"
)

// cwSeenStore is an optional repository capability, not another method
// on the complete NoteRepository surface. Only real SQL-backed stores
// currently implement it; lightweight test/storage doubles simply give
// the picker its starter categories.
type cwSeenStore interface {
	ListLabelValueCounts(ctx context.Context, prefix string, limit int) (map[string]int, error)
}

type CwCategoryCount struct {
	Value string `json:"value"`
	Count int    `json:"count"`
}

type CwCategoriesResponse struct {
	Categories []CwCategoryCount `json:"categories"`
}

// handleCwCategories answers only labels HELD ON THIS NODE, not a
// pretend network-wide vocabulary or scoring claim. Frequency selects
// useful recently-seen categories; starter categories are pinned in the
// UI, not assumed to be stored here.
func (m *Moderation) handleCwCategories(ctx context.Context, _ struct{}) (
	CwCategoriesResponse, error,
) {
	out := CwCategoriesResponse{Categories: []CwCategoryCount{}}
	lookup, ok := m.notes.(cwSeenStore)
	if !ok {
		return out, nil
	}
	counts, err := lookup.ListLabelValueCounts(ctx, cwPrefix, 16)
	if err != nil {
		return out, err
	}
	for value, count := range counts {
		out.Categories = append(out.Categories, CwCategoryCount{
			Value: value, Count: count,
		})
	}
	sort.Slice(out.Categories, func(i, j int) bool {
		if out.Categories[i].Count != out.Categories[j].Count {
			return out.Categories[i].Count > out.Categories[j].Count
		}
		return out.Categories[i].Value < out.Categories[j].Value
	})
	return out, nil
}
