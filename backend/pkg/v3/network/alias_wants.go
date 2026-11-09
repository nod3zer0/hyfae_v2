package network

import (
	"context"
	"fmt"
	"sort"
)

const maxAliasTagsPerWant = 50

// RequestKindsBackfill performs one bounded relay catch-up for public signed
// kinds. Acquired events follow the ordinary note sink/module dispatch path.
func (b *Backfill) RequestKindsBackfill(kinds []int, limit int) {
	if b == nil || b.conn == nil || len(kinds) == 0 {
		return
	}
	if limit <= 0 {
		limit = 500
	}
	if limit > 1000 {
		limit = 1000
	}
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		b.fetchLiteral(Filter{Kinds: append([]int(nil), kinds...), Mode: QueryHistorical, Limit: limit})
	}()
}

// expandAcceptedTagWants preserves every non-tag WantList field and the first
// request's original handle. Additional bounded requests get deterministic
// sibling handles; no member is truncated and non-tag wants remain unchanged.
func (b *Backfill) expandAcceptedTagWants(w WantList) []WantList {
	if len(w.Tags) == 0 {
		return []WantList{w}
	}
	b.mu.Lock()
	expander := b.tagExpander
	b.mu.Unlock()
	if expander == nil {
		return []WantList{w}
	}
	members := map[string]bool{}
	for _, tag := range w.Tags {
		group, err := expander(context.Background(), tag)
		if err != nil || len(group) == 0 {
			group = []string{tag}
		}
		for _, member := range group {
			members[member] = true
		}
	}
	tags := make([]string, 0, len(members))
	for tag := range members {
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	baseHandle := w.Handle
	if baseHandle == "" && len(tags) > maxAliasTagsPerWant {
		baseHandle = b.newHandle()
	}
	out := []WantList{}
	for start := 0; start < len(tags); start += maxAliasTagsPerWant {
		end := start + maxAliasTagsPerWant
		if end > len(tags) {
			end = len(tags)
		}
		expanded := w
		expanded.Tags = append([]string(nil), tags[start:end]...)
		if baseHandle != "" && start > 0 {
			expanded.Handle = fmt.Sprintf("%s-alias-%d", baseHandle, start/maxAliasTagsPerWant+1)
		} else if baseHandle != "" {
			expanded.Handle = baseHandle
		}
		out = append(out, expanded)
	}
	return out
}
