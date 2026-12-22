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
		"peerShareSenders": 3,  // art, dee, fay; Bea's vector was the retired fact-check vote
		"notifications":    7,  // the counts the wiki-less scenario still produces
		"feedRows":         65, // the original 12 scenario cards plus 47 ordinary social posts plus the objects chapter's 6
		"reposts":          10, // original showcase/find cards plus eight reposted everyday cards
		"repostedBySelf":   1,  // still only demo's repost of dee's original find
		"labeledPosts":     2,  // cay's original misinformation post and gus's original spam post
		"dmConversations":  1,  // the fay thread
		"linkPosts":        3,  // the shared baking chart (x2) and fay's starter long-read
		"mediaPosts":       3,  // the workshop, kingfisher, and shelf photo posts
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
