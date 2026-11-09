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
		"peerShareSenders": 4,  // art, dee, fay, and cay; ordinary posts and demo's wiki endorsements add no sender
		"notifications":    16, // original 7 + 4 coffee merge requests + 4 coffee comments + bee's third revision
		"feedRows":         52, // the original 12 scenario cards plus 40 distinct ordinary social posts
		"reposts":          10, // original showcase/find cards plus eight reposted everyday cards
		"repostedBySelf":   1,  // still only demo's repost of dee's original find
		"labeledPosts":     2,  // cay's original misinformation post and gus's original spam post
		"dmConversations":  1,  // the fay thread
		"wikiRevisions":    3,  // bee's original, rewrite, and collaborative synthesis
		"attachedChecks":   2,  // immutable attached check cards remain the original two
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
