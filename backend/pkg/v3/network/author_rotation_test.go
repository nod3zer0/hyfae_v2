package network

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func authorRotationHarness(t *testing.T, follows []string) (*Backfill, *seedDialer) {
	manager, dialer, _ := seedSetup(t)
	store := NewNoteStore(len(follows) + 1)
	b := NewBackfill(manager, store, store, social.Contact{Node: social.NewNode("self", "")}, nil)
	b.followSource = func() []string { return follows }
	b.SweepInterval = defaultBackfillSweepInterval
	b.now = func() time.Time { return time.Unix(1_800_000_000, 0) }
	return b, dialer
}

func totalDialCalls(dialer *seedDialer) int {
	total := 0
	for _, count := range dialer.calls {
		total += count
	}
	return total
}

func TestAuthorRotation_AllDayZeroTerminatesWithoutDuplicateWork(t *testing.T) {
	b, dialer := authorRotationHarness(t, []string{"alice", "bob", "carol", "dave"})
	b.rotateAuthorFreshness()
	assert.Len(t, dialer.calls, len(DefaultBootstrapRelays), "all day-zero authors get one bounded fallback read, not a spin loop")
	assert.Equal(t, 0, b.freshnessCursor)
	assert.Empty(t, b.wantTrackPublished, "ordinary pool maintenance uses direct relay reads, not fresh open-want editions")
}

func TestAuthorRotation_SmallerRosterVisitsOnlyDeficits(t *testing.T) {
	b, dialer := authorRotationHarness(t, []string{"fresh-author", "quiet-author"})
	b.sink.Put(Note{ID: "fresh-representative", Kind: KindTextNote, Timestamp: b.now(),
		Author: social.Contact{Node: social.NewNode("fresh-author", "")}})
	b.rotateAuthorFreshness()
	assert.Positive(t, totalDialCalls(dialer), "the deficit author must be asked even when its neighbour already has a fresh representative")
	for _, seed := range DefaultBootstrapRelays {
		assert.LessOrEqual(t, dialer.calls[seed.ID], 1, "a bounded cold read must not replay a source that already answered")
	}
	assert.Equal(t, 0, b.freshnessCursor)
}

func TestAuthorRotation_ThousandAuthorsCompleteOneFairCyclePerHour(t *testing.T) {
	follows := make([]string, 1000)
	for i := range follows {
		follows[i] = fmt.Sprintf("author-%04d", i)
	}
	b, dialer := authorRotationHarness(t, follows)
	for range 30 {
		b.rotateAuthorFreshness()
	}
	assert.Equal(t, 0, b.freshnessCursor, "ceil(1000/34) covers the entire roster over 30 two-minute turns")
	assert.Equal(t, len(DefaultBootstrapRelays), totalDialCalls(dialer), "one thousand fair turns reuse the warm relay pool instead of opening per-author connections")
	assert.Empty(t, b.wantTrackPublished, "there are no per-author open-want handles left accumulating")
}

func TestAuthorRotation_OneQuietCandidateIsEnough(t *testing.T) {
	b, dialer := authorRotationHarness(t, []string{"quiet"})
	b.sink.Put(Note{ID: "old-held", Kind: KindTextNote, Timestamp: b.now().Add(-2 * time.Hour),
		Author: social.Contact{Node: social.NewNode("quiet", "")}})
	post := Note{ID: "fresh-candidate", Kind: KindTextNote, Timestamp: b.now().Add(-30 * time.Minute),
		Author: social.Contact{Node: social.NewNode("quiet", "")}}
	for _, conn := range dialer.conns {
		conn.notes = []Note{post}
	}
	b.rotateAuthorFreshness()
	require.True(t, b.store.Has("fresh-candidate"))
	assert.Empty(t, b.wantTrackPublished)
}
