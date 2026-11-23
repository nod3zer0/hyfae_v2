package moderation_test

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/moderation"
	"nod3zer0/hyfae-v2/backend/pkg/v3/modules/post"
)

// seedDisagreeingPair gives two personas the pair history the
// cross-camp gate (network-resilience ticket 03) demands of a
// habitually-disagreeing believer pair. CoFlagStats reads the flag
// stock: two labelers who have both flagged at least five of the same
// posts clear the history floor, and the Laplace-smoothed conflict
// rate must reach one half — three conflicting values of five shared
// flags give (3+1)/(5+2) = 0.571. The same rate also sits near the
// independence heuristic's sweet spot, so the pair's voices do not
// attenuate each other into a sub-apply tally. The posts are authored
// by a fresh throwaway persona so neither member of the pair flags
// their own content. Both members must then flag or vote the target
// with the same value for the row's believers to contain the pair.
func seedDisagreeingPair(t *testing.T, net testNet, a, b *user) {
	t.Helper()
	author := newUser(t, net, true, true)
	// Five posts: the pair conflicts on the first three values and
	// agrees on the last two — distinct values everywhere, so no
	// (labeler, value) dedup in any store can collapse the history.
	values := [5][2]string{
		{"alpha", "beta"}, {"gamma", "theta"}, {"delta", "kappa"},
		{"epsilon", "epsilon"}, {"zeta", "zeta"},
	}
	for i := range values {
		var created post.CreateResponse
		author.handle(t, "post", "create", post.CreateRequest{
			Content: "pair-history seed post", Tags: []string{"pair-seed"},
		}, &created)
		a.handle(t, "moderation", "flag", moderation.FlagRequest{
			PostID: created.Note.ID, Namespace: "ugc", Value: values[i][0], Reason: "pair history",
		}, nil)
		b.handle(t, "moderation", "flag", moderation.FlagRequest{
			PostID: created.Note.ID, Namespace: "ugc", Value: values[i][1], Reason: "pair history",
		}, nil)
	}
}
