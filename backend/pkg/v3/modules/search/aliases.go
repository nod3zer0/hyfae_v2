package search

import (
	"context"
	"encoding/json"
	"sort"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func (s *Search) acceptedTagGroup(ctx context.Context, tag string) ([]string, error) {
	if s.aliases == nil {
		return []string{tag}, nil
	}
	return s.aliases.ResolveAliasGroup(ctx, tag)
}

func (s *Search) mergedTagHits(ctx context.Context, counts []repository.TagCount, blocked map[string]struct{}) ([]TagHit, error) {
	out := []TagHit{}
	seenGroups := map[string]bool{}
	for _, count := range counts {
		group, err := s.acceptedTagGroup(ctx, count.Tag)
		if err != nil {
			return nil, err
		}
		excluded := false
		for _, member := range group {
			_, excluded = blocked[member]
			if excluded {
				break
			}
		}
		if excluded {
			continue // any blocked member blocks the whole accepted group
		}
		encoded, _ := json.Marshal(group)
		key := string(encoded)
		if seenGroups[key] {
			continue
		}
		seenGroups[key] = true
		if len(group) <= 1 {
			out = append(out, TagHit{Tag: count.Tag, Count: count.Count})
			continue
		}
		ids := map[string]bool{}
		for _, member := range group {
			notes, err := s.notes.ListByTag(ctx, member, 1)
			if err != nil {
				return nil, err
			}
			for _, note := range notes {
				ids[note.ID] = true
			}
		}
		hit := TagHit{Tag: group[0], Count: len(ids), Members: append([]string(nil), group...)}
		if resolver, ok := s.aliases.(interface {
			AliasDisplayForGroup(context.Context, []string) (string, error)
		}); ok {
			hit.DisplayTag, err = resolver.AliasDisplayForGroup(ctx, group)
			if err != nil {
				return nil, err
			}
		}
		out = append(out, hit)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Tag < out[j].Tag
	})
	return out, nil
}
