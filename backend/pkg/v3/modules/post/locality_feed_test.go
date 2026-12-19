package post

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func widerLocalityRow(id, author string, second int64) repository.FeedPoolRow {
	row := poolTestRow(id, author, second, false, 0)
	row.InGraph, row.Unknown, row.Rated, row.Trust = false, true, true, 0.5
	return row
}

func exploreLocalityRow(id, author string, second int64) repository.FeedPoolRow {
	row := widerLocalityRow(id, author, second)
	row.Rated = false
	return row
}

func localityNoteIDs(notes []network.Note) []string {
	ids := make([]string, len(notes))
	for i, note := range notes {
		ids[i] = note.ID
	}
	return ids
}

func localityCounts(page composedFeedPage) map[string]int {
	counts := map[string]int{}
	for _, note := range page.notes {
		counts[page.locality[note.ID]]++
	}
	return counts
}

func TestLocalityDefaultAllocatesNearWiderAndExploreExposure(t *testing.T) {
	rows := make([]repository.FeedPoolRow, 0, 22)
	for i := range 12 {
		rows = append(rows, poolTestRow("near-"+string(rune('a'+i)), "near-author", int64(i+1), true, 0))
	}
	for i := range 6 {
		rows = append(rows, widerLocalityRow("wider-"+string(rune('a'+i)), "wider-author", int64(i+30)))
	}
	for i := range 4 {
		rows = append(rows, exploreLocalityRow("explore-"+string(rune('a'+i)), "new-author", int64(i+40)))
	}
	page := composeFeedPage(rows, nil, "viewer", FeedRankParams{ExploreSeed: "2026-12-19"}, nil, 20)
	require.Len(t, page.notes, 20)
	assert.Equal(t, map[string]int{LocalityNear: 12, LocalityWider: 5, LocalityExplore: 3}, localityCounts(page))
	for _, note := range page.notes {
		assert.NotEmpty(t, page.locality[note.ID], "every composed card needs its locality reason")
	}
}

func TestLocalityRepostsOrderOnlyWiderLane(t *testing.T) {
	nearHub := poolTestRow("near-hub", "hub", 1, true, 0)
	nearQuiet := poolTestRow("near-quiet", "quiet", 2, true, 0)
	plainNear := composeFeedPage([]repository.FeedPoolRow{nearHub, nearQuiet}, nil, "", FeedRankParams{}, nil, 2)
	nearHub.Reposts = 1000
	popularNear := composeFeedPage([]repository.FeedPoolRow{nearHub, nearQuiet}, nil, "", FeedRankParams{}, nil, 2)
	require.Equal(t, localityNoteIDs(plainNear.notes), localityNoteIDs(popularNear.notes), "global reposts must not reorder Near")

	widerHub := widerLocalityRow("wider-hub", "hub", 1)
	widerQuiet := widerLocalityRow("wider-quiet", "quiet", 2)
	widerHub.Reposts = 1000
	wider := composeFeedPage([]repository.FeedPoolRow{widerHub, widerQuiet}, nil, "", FeedRankParams{}, nil, 2)
	require.Len(t, wider.notes, 2)
	assert.Equal(t, "wider-hub", wider.notes[0].ID, "bounded popularity may order Wider")
}

func TestLocalityExploreIsDeterministicAndSeedRotates(t *testing.T) {
	rows := make([]repository.FeedPoolRow, 0, 10)
	for i := range 10 {
		rows = append(rows, exploreLocalityRow("new-"+string(rune('a'+i)), "new-author", int64(i+1)))
	}
	first := composeFeedPage(rows, nil, "viewer", FeedRankParams{ExploreSeed: "day-one"}, nil, 10)
	repeat := composeFeedPage(rows, nil, "viewer", FeedRankParams{ExploreSeed: "day-one"}, nil, 10)
	rotated := composeFeedPage(rows, nil, "viewer", FeedRankParams{ExploreSeed: "day-two"}, nil, 10)
	assert.Equal(t, localityNoteIDs(first.notes), localityNoteIDs(repeat.notes))
	assert.NotEqual(t, localityNoteIDs(first.notes), localityNoteIDs(rotated.notes))
}

func TestLocalityCursorCoversAllLanesWithoutRepeats(t *testing.T) {
	rows := make([]repository.FeedPoolRow, 0, 14)
	for i := range 6 {
		rows = append(rows, poolTestRow("near-"+string(rune('a'+i)), "near", int64(i+1), true, 0))
	}
	for i := range 4 {
		rows = append(rows, widerLocalityRow("wider-"+string(rune('a'+i)), "wider", int64(i+10)))
		rows = append(rows, exploreLocalityRow("new-"+string(rune('a'+i)), "new", int64(i+20)))
	}
	first := composeFeedPage(rows, nil, "viewer", FeedRankParams{ExploreSeed: "fixed"}, nil, 10)
	require.NotNil(t, first.cursor)
	second := composeFeedPage(rows, nil, "viewer", FeedRankParams{ExploreSeed: "fixed"}, first.cursor, 10)
	seen := map[string]bool{}
	for _, note := range append(first.notes, second.notes...) {
		assert.False(t, seen[note.ID], "duplicate across locality pages: %s", note.ID)
		seen[note.ID] = true
	}
	assert.Len(t, seen, len(rows))
}

func TestLocalitySparseLanesAreNamedWhilePageBackfills(t *testing.T) {
	rows := make([]repository.FeedPoolRow, 0, 12)
	for i := range 12 {
		rows = append(rows, poolTestRow("near-"+string(rune('a'+i)), "near", int64(i+1), true, 0))
	}
	page := composeFeedPage(rows, nil, "", FeedRankParams{}, nil, 10)
	assert.Equal(t, map[string]int{LocalityNear: 10}, localityCounts(page))
	assert.ElementsMatch(t, []string{LocalityWider, LocalityExplore}, page.sparseLocality)
}

func TestLocalityUnknownRatedAuthorBelongsToWider(t *testing.T) {
	row := widerLocalityRow("rated-stranger", "stranger", 1)
	page := composeFeedPage([]repository.FeedPoolRow{row}, nil, "", FeedRankParams{}, nil, 1)
	require.Len(t, page.notes, 1)
	assert.Equal(t, LocalityWider, page.locality["rated-stranger"])
}

func TestExplicitEvidenceQuotasKeepLegacyComposition(t *testing.T) {
	row := poolTestRow("followed", "alice", 1, true, 0)
	page := composeFeedPage([]repository.FeedPoolRow{row}, nil, "", FeedRankParams{
		Quotas: map[string]float64{repository.PoolTrusted: 1},
	}, nil, 1)
	require.Len(t, page.notes, 1)
	assert.Nil(t, page.locality)
}
