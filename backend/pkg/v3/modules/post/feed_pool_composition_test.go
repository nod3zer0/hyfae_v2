package post

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func poolTestRow(id, author string, second int64, followed bool, rate float64) repository.FeedPoolRow {
	return repository.FeedPoolRow{
		Note: network.Note{ID: id, Kind: 1, Timestamp: time.Unix(second, 0),
			Author: social.Contact{Node: social.NewNode(author, "")}},
		Followed: followed, InGraph: true, Trust: 0.8, Quality: 0.8, Rated: true,
		PostingRatePerDay: rate,
	}
}

func TestComposedCursorCoversEveryPostWithoutRepeats(t *testing.T) {
	rows := []repository.FeedPoolRow{
		poolTestRow("a1", "alice", 1, true, 0), poolTestRow("b1", "bob", 2, true, 0),
		poolTestRow("a2", "alice", 3, true, 0), poolTestRow("b2", "bob", 4, true, 0),
	}
	page := composeFeedPage(rows, nil, "", FeedRankParams{Quotas: map[string]float64{repository.PoolTrusted: 1}}, nil, 2)
	require.Len(t, page.notes, 2)
	assert.True(t, page.hasMore)
	require.NotNil(t, page.cursor)

	second := composeFeedPage(rows, nil, "", FeedRankParams{Quotas: map[string]float64{repository.PoolTrusted: 1}}, page.cursor, 2)
	require.Len(t, second.notes, 2)
	assert.False(t, second.hasMore)
	assert.Nil(t, second.cursor)
	seen := map[string]bool{}
	for _, note := range append(page.notes, second.notes...) {
		assert.False(t, seen[note.ID], "duplicate across composed pages: %s", note.ID)
		seen[note.ID] = true
	}
	assert.Len(t, seen, len(rows))
}

func TestQuietAuthorPrecedesFirehoseSurplus(t *testing.T) {
	rows := []repository.FeedPoolRow{
		poolTestRow("loud-1", "loud", 3, true, 80),
		poolTestRow("quiet", "quiet", 1, true, 0.1),
		poolTestRow("loud-2", "loud", 2, true, 80),
	}
	page := composeFeedPage(rows, nil, "", FeedRankParams{Quotas: map[string]float64{repository.PoolTrusted: 1}}, nil, 3)
	require.Len(t, page.notes, 3)
	assert.Equal(t, "quiet", page.notes[0].ID, "an occasional poster's candidate precedes the frequent poster's surplus")
	assert.Equal(t, "loud", page.notes[1].Author.Node.Pubkey)
	assert.Equal(t, "loud", page.notes[2].Author.Node.Pubkey)
}

func TestNeutralStrangerIsBoDNotTrusted(t *testing.T) {
	row := poolTestRow("stranger", "unknown", 1, false, 0)
	row.InGraph, row.Unknown, row.Rated, row.Trust = false, true, false, 0.5
	assert.Equal(t, repository.PoolBoD, row.Pool(0.4, 0.15), "neutral 0.5 is not earned WoT trust")
}

func TestAgreementAlternatesFromActualCurrentRatios(t *testing.T) {
	rows := make([]poolCandidate, 0, 4)
	for _, id := range []string{"a1", "d1", "a2", "d2"} {
		rows = append(rows, poolCandidate{leanAgree: id[0] == 'a', row: poolTestRow(id, "external", 0, false, 0)})
	}
	ordered := alternateAgreement(rows, 0.5)
	require.Len(t, ordered, 4)
	for i, candidate := range ordered {
		assert.Equal(t, i%2 == 0, candidate.leanAgree, "position %d broke the even agreement rhythm", i)
	}
}

func TestComposedCursorServesAskOnceAcrossPages(t *testing.T) {
	asks := []repository.FeedAsk{{ID: "ask-old", Kind: "person_flag", ReferenceID: "flag", AskedAt: 1}}
	rows := []repository.FeedPoolRow{poolTestRow("post-1", "alice", 1, true, 0), poolTestRow("post-2", "bob", 2, true, 0)}
	page := composeFeedPage(rows, asks, "", FeedRankParams{Quotas: map[string]float64{repository.PoolTrusted: 1}}, nil, 2)
	require.NotNil(t, page.ask)
	require.Len(t, page.notes, 1)
	second := composeFeedPage(rows, asks, "", FeedRankParams{Quotas: map[string]float64{repository.PoolTrusted: 1}}, page.cursor, 2)
	assert.Nil(t, second.ask)
	require.Len(t, second.notes, 1)
	assert.Equal(t, "post-1", second.notes[0].ID)
}

func TestBridgeAgreementVisibilityBonus(t *testing.T) {
	rows := []repository.FeedPoolRow{{
		Note:  network.Note{ID: "p1", Tags: []string{"go"}},
		Rated: true, Quality: 0.6, CrowdQuality: 0.6, Lean: 0.5,
		Trust: 0.2, InGraph: true,
		RaterPubkeys: []string{"campB"},
	}}
	zone := map[string]float64{"campB": 0.4}
	withZone := composeFeedPage(rows, nil, "", FeedRankParams{
		Quotas:           map[string]float64{repository.PoolRated: 1},
		DisagreementZone: zone,
	}, nil, 2)
	if len(withZone.notes) != 1 {
		t.Fatalf("expected the post served, got %d", len(withZone.notes))
	}
	plain := composeFeedPage(rows, nil, "", FeedRankParams{
		Quotas: map[string]float64{repository.PoolRated: 1},
	}, nil, 2)
	if len(plain.notes) != 1 {
		t.Fatalf("expected the post served without a zone, got %d", len(plain.notes))
	}
	// The bonus is rank-only: same post, both served; assert the bonus
	// raises the within-pool score by re-running poolScore directly.
	got := poolScore(rows[0], repository.PoolRated, nil, zone)
	want := poolScore(rows[0], repository.PoolRated, nil, nil) + 0.2
	if math.Abs(got-want) > 1e-9 {
		t.Fatalf("zone weight 0.4 should saturate to the 0.2 cap: got %v want %v", got, want)
	}
	// Empty zone is an exact no-op (fail-open).
	if math.Abs(poolScore(rows[0], repository.PoolRated, nil, nil)-poolScore(rows[0], repository.PoolRated, nil, map[string]float64{})) > 1e-9 {
		t.Fatal("empty zone changed the score")
	}
}
