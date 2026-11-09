package engine

import (
	"context"
	"sort"

	"github.com/nbd-wtf/go-nostr"
)

const maxAliasTagsPerFilter = 50

type acceptedTagGroupResolver interface {
	ResolveAliasGroup(context.Context, string) ([]string, error)
}

// expandAcceptedTagFilters widens only the t axis. Other letters and their
// values stay exactly intact, alternatives are split at a bounded size, and a
// missing/unavailable group retains the literal tag rather than dropping it.
func (e *Engine) expandAcceptedTagFilters(tags nostr.TagMap) []nostr.TagMap {
	requested := tags["t"]
	if len(requested) == 0 {
		return []nostr.TagMap{tags}
	}
	var resolver acceptedTagGroupResolver
	if mod, ok := e.instances["rating"]; ok {
		resolver, _ = mod.(acceptedTagGroupResolver)
	}
	expanded := map[string]bool{}
	for _, tag := range requested {
		group := []string{tag}
		if resolver != nil {
			if resolved, err := resolver.ResolveAliasGroup(context.Background(), tag); err == nil && len(resolved) > 0 {
				group = resolved
			}
		}
		for _, member := range group {
			expanded[member] = true
		}
	}
	members := make([]string, 0, len(expanded))
	for member := range expanded {
		members = append(members, member)
	}
	sort.Strings(members)
	out := []nostr.TagMap{}
	for start := 0; start < len(members); start += maxAliasTagsPerFilter {
		end := start + maxAliasTagsPerFilter
		if end > len(members) {
			end = len(members)
		}
		copyMap := nostr.TagMap{}
		for letter, values := range tags {
			copyMap[letter] = append([]string(nil), values...)
		}
		copyMap["t"] = append([]string(nil), members[start:end]...)
		out = append(out, copyMap)
	}
	return out
}
