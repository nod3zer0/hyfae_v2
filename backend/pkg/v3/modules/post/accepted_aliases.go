package post

import (
	"context"
	"encoding/json"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func (p *Post) expandAcceptedTagSet(ctx context.Context, tags []string) ([]string, error) {
	seen := map[string]bool{}
	for _, tag := range tags {
		group, err := p.acceptedAliases(ctx, tag)
		if err != nil {
			return nil, err
		}
		for _, member := range group {
			seen[member] = true
		}
	}
	out := make([]string, 0, len(seen))
	for tag := range seen {
		out = append(out, tag)
	}
	sort.Strings(out)
	return out, nil
}

// mergeAcceptedTagCounts replaces literal alias rows with one read-only
// aggregate per accepted group. Unique event ids are counted once even when a
// post carries several members; the original note/tag rows remain untouched.
func (p *Post) mergeAcceptedTagCounts(ctx context.Context, rows []repository.TagCount) ([]repository.TagCount, error) {
	out := []repository.TagCount{}
	seen := map[string]bool{}
	for _, row := range rows {
		group, err := p.acceptedAliases(ctx, row.Tag)
		if err != nil {
			return nil, err
		}
		if len(group) <= 1 {
			out = append(out, row)
			continue
		}
		encoded, _ := json.Marshal(group)
		key := string(encoded)
		if seen[key] {
			continue
		}
		seen[key] = true
		ids := map[string]bool{}
		for _, member := range group {
			notes, err := p.notes.ListByTag(ctx, member, Kind)
			if err != nil {
				return nil, err
			}
			for _, note := range notes {
				ids[note.ID] = true
			}
		}
		aggregate := repository.TagCount{Tag: group[0], Count: len(ids), Members: append([]string(nil), group...)}
		if resolver, ok := p.aliases.(interface {
			AliasDisplayForGroup(context.Context, []string) (string, error)
		}); ok {
			aggregate.DisplayTag, err = resolver.AliasDisplayForGroup(ctx, group)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, aggregate)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Tag < out[j].Tag
	})
	return out, nil
}
