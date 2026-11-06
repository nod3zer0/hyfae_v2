package main

import (
	"sort"
	"strconv"
	"strings"
)

// meanAttrs are the per-act numbers that still mean something once a pair's acts
// are one edge: what this persona's acts toward that one averaged out to.
var meanAttrs = []string{"agreement", "quality"}

// collapsePairs folds the per-act edge list into one edge per directed pair:
// Weight becomes the number of acts that pair exchanged, Start the turn of their
// first, End the turn their record runs to.
//
// It exists because Gephi's graph model holds one edge per ordered node pair.
// Hand it two acts between the same pair and it does not draw two arrows: it
// merges them, unions their intervals, keeps one of their attribute sets, and
// logs "Cannot completely merge overlapping interval sets" for every act past the
// first - some 600 lines of WARNING for a 100-persona run, over a result it
// reaches anyway. Collapsing here means the file says what Gephi will show, and
// the act count survives as `Weight` instead of being discarded on the way in.
//
// What a pair edge cannot carry is the per-act detail - which post the act named,
// what verdict it carried - so `edges.csv` and `content_edges.csv` stay one row
// per act, and the README points there for it.
func collapsePairs(edges []*edge, family string) []*edge {
	type key struct{ src, dst string }
	groups := map[key][]*edge{}
	for _, e := range edges {
		groups[key{e.src, e.dst}] = append(groups[key{e.src, e.dst}], e)
	}

	keys := make([]key, 0, len(groups))
	for k := range groups {
		keys = append(keys, k)
	}
	// Sorted, so a regeneration of the same run writes a byte-identical file
	// instead of reshuffling every edge id.
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].src != keys[j].src {
			return keys[i].src < keys[j].src
		}
		return keys[i].dst < keys[j].dst
	})

	out := make([]*edge, 0, len(keys))
	for i, k := range keys {
		members := groups[k]
		merged := &edge{
			id:     family + strconv.Itoa(i+1),
			src:    k.src,
			dst:    k.dst,
			srcHub: members[0].srcHub,
			dstHub: members[0].dstHub,
			t0:     members[0].t0,
			t1:     members[0].t1,
			weight: float64(len(members)),
			attrs:  map[string]string{},
		}
		families := map[string]bool{}
		sums := map[string]float64{}
		counts := map[string]int{}
		for _, e := range members {
			if e.t0 < merged.t0 {
				merged.t0 = e.t0
			}
			if e.t1 > merged.t1 {
				merged.t1 = e.t1
			}
			families[e.kind] = true
			// crosshub is the one per-act attribute that is a fact about the pair
			// rather than about the act: both endpoints hold one home hub for the
			// whole run, so every member agrees on it.
			if v := e.attrs["crosshub"]; v != "" {
				merged.attrs["crosshub"] = v
			}
			for _, name := range meanAttrs {
				if v, err := strconv.ParseFloat(e.attrs[name], 64); err == nil {
					sums[name] += v
					counts[name]++
				}
			}
		}
		// A pair that did two different things is not one action family, and
		// inventing the dominant one would misreport the act mix.
		merged.kind = joinFamilies(families)
		if len(families) > 1 {
			merged.kind = "mixed"
		}
		merged.attrs["action"] = merged.kind
		merged.attrs["actions"] = joinFamilies(families)
		for _, name := range meanAttrs {
			if counts[name] > 0 {
				merged.attrs[name] = strconv.FormatFloat(sums[name]/float64(counts[name]), 'f', 2, 64)
			}
		}
		out = append(out, merged)
	}
	return out
}

// joinFamilies lists the action families a pair edge covers, sorted, joined by
// "+" so the cell needs no CSV quoting and still reads as a list.
func joinFamilies(families map[string]bool) string {
	names := make([]string, 0, len(families))
	for name := range families {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, "+")
}
