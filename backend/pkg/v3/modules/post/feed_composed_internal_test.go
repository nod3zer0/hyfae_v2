package post

import (
	"context"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// stubPoolStore is the composedFeed unit test's projection: rows for
// exactly the ids its held map carries. A candidate outside it is the
// "the projection missed this one" shape — the drain deferred, the
// classification dropped the row — with no real store round trip.
type stubPoolStore struct {
	repository.Store
	rows map[string]repository.FeedPoolRow
}

func (s *stubPoolStore) FeedPools() repository.FeedPoolRepository {
	return stubPoolRepo(s.rows)
}

type stubPoolRepo map[string]repository.FeedPoolRow

func (r stubPoolRepo) List(context.Context) ([]repository.FeedPoolRow, error) {
	out := make([]repository.FeedPoolRow, 0, len(r))
	for _, row := range r {
		out = append(out, row)
	}
	return out, nil
}
func (stubPoolRepo) Rebuild(context.Context) error { return nil }

// TestPost_ComposedFeedBackfillsMissingProjection pins the full-feed
// fallback: a candidate the projection has no row for still reaches
// the page — the composed answer never goes thin while the read's own
// candidate set holds more (ADR 0032's "full feed beats pure
// composition"). The gap's posts arrive in recency order behind the
// composed ones.
func TestPost_ComposedFeedBackfillsMissingProjection(t *testing.T) {
	fixed := time.Unix(int64(nostr.Now())-120, 0)
	rated := network.Note{ID: "rated", Kind: Kind, Timestamp: fixed, Tags: []string{"golang"}, Author: social.Contact{Node: social.NewNode("alice", "")}}
	unrated := network.Note{ID: "unrated", Kind: Kind, Timestamp: fixed.Add(30 * time.Second), Tags: []string{"golang"}, Author: social.Contact{Node: social.NewNode("bob", "")}}
	dropped := network.Note{ID: "dropped", Kind: Kind, Timestamp: fixed.Add(60 * time.Second), Tags: []string{"golang"}, Author: social.Contact{Node: social.NewNode("carol", "")}}

	store := &stubPoolStore{rows: map[string]repository.FeedPoolRow{
		// Only the first two materialized: "dropped" has no row — the
		// projection's miss. The rated one composes into Rated; the
		// unrated stranger lands in BoD.
		"rated":   {Note: rated, Trust: 0.8, InGraph: true, Rated: true, Quality: 0.9},
		"unrated": {Note: unrated, Unknown: true},
	}}

	var rank FeedRankParams
	page, err := (&Post{ownerStore: store, self: "self"}).composedFeed(
		context.Background(),
		[]network.Note{rated, unrated, dropped}, rank, []string{"golang"}, nil, nil, 30,
	)
	if err != nil {
		t.Fatalf("composedFeed: %v", err)
	}
	seen := map[string]bool{}
	for _, n := range page.notes {
		seen[n.ID] = true
	}
	for _, id := range []string{"rated", "unrated", "dropped"} {
		if !seen[id] {
			t.Fatalf("candidate %q missing from the composed page — the gap backfill did not run (got %d notes)", id, len(page.notes))
		}
	}
	// The composed members lead (the composition owns the page's
	// head); the gap's contribution follows in recency order —
	// dropped (newest of the three) first among the backfilled.
	if page.notes[len(page.notes)-1].ID != "dropped" {
		t.Fatalf("last note = %q, want the backfilled candidate trailing", page.notes[len(page.notes)-1].ID)
	}
}

