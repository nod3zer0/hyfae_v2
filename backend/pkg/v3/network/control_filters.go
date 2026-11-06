package network

import "github.com/nbd-wtf/go-nostr"

// FiltersWithTagConstraints preserves each kind's declared tag constraints
// while retaining one broad REQ for every untagged kind. An ingest pump that
// collapses module filters to kinds would otherwise turn a namespace check
// into a local-only filter. An untagged consumer of a kind makes that kind's
// whole request broad: sending only other consumers' narrower requests would
// drop its events. Callers still need the modules' own local Filter checks.
func FiltersWithTagConstraints(kinds []int, tags map[int][]nostr.TagMap) []Filter {
	out := make([]Filter, 0, len(kinds))
	var broad []int
	flushBroad := func() {
		if len(broad) > 0 {
			out = append(out, Filter{Kinds: append([]int(nil), broad...)})
			broad = nil
		}
	}
	for _, kind := range kinds {
		alternatives, declared := tags[kind]
		broadKind := !declared || len(alternatives) == 0
		for _, tags := range alternatives {
			if len(tags) == 0 {
				broadKind = true
				break
			}
		}
		if broadKind {
			broad = append(broad, kind)
			continue
		}
		flushBroad()
		for _, tags := range alternatives {
			out = append(out, Filter{Kinds: []int{kind}, TagValues: tags})
		}
	}
	flushBroad()
	return out
}
