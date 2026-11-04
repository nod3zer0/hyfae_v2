package demoseed

// The Result.Counters contract: the flat table the FFI response (and
// every "is this surface populated" question) reads. Exact pins, not
// floors - the scenario is deterministic, so a drifted counter means
// a scenario change, and this file is where that surfaces.

import (
	"testing"
)

func TestSeededCountersMatchScript(t *testing.T) {
	_, res := seedAndBoot(t)
	want := map[string]int{
		"peerShareSenders": 4,  // art, dee, fay, and cay since ticket 08's follow
		"notifications":    8,  // dm, friendship, commented, mentioned, rated x3, wiki.revised
		"feedRows":         12, // the original seven posts, ticket 07's four radar posts, ticket 09's ceps post
		"reposts":          2,  // dee + fay resurfaced the showcase post
		"repostedBySelf":   1,  // demo resurfaced dee's find
		"labeledPosts":     2,  // cay's misinformation (applied), gus's spam (prompt)
		"dmConversations":  1,  // the fay thread
		"wikiRevisions":    2,  // bee's original + rewrite (the counter is that one article's history)
		"attachedChecks":   2,  // bee's article on the showcase post, dee's own on her foraging find (ticket 11)
	}
	for k, v := range want {
		if got := res.Counters[k]; got != v {
			t.Errorf("counter %s = %d, want %d", k, got, v)
		}
	}
	if len(res.Counters) != len(want) {
		t.Errorf("counters table has %d keys, want exactly %d (a new counter needs a pin here): %v",
			len(res.Counters), len(want), res.Counters)
	}
}
