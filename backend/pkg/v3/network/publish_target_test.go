package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestPublishTargetRecordsNewest proves the canary's probe input: the
// view remembers, per relay, the newest of-our-own note successfully
// published there — a later publish to the same relay replaces the
// target, and the relay set is enumerable.
func TestPublishTargetRecordsNewest(t *testing.T) {
	v := NewNetworkView()

	// Day-zero: no relays carry anything of ours.
	assert.Empty(t, v.PublishTargetRelays())

	v.RecordPublishTarget("r-1", "n1", time.Now())
	v.RecordPublishTarget("r-2", "n2", time.Now())

	ids := v.PublishTargetRelays()
	assert.ElementsMatch(t, []string{"r-1", "r-2"}, ids)

	id, _, ok := v.PublishTarget("r-1")
	assert.True(t, ok)
	assert.Equal(t, "n1", id)

	// A newer publish to r-1 replaces the target — the canary wants the
	// newest note, so a relay that prunes old events but keeps new ones
	// is not falsely convicted.
	later := time.Now().Add(time.Hour)
	v.RecordPublishTarget("r-1", "n3", later)
	id, at, ok := v.PublishTarget("r-1")
	assert.True(t, ok)
	assert.Equal(t, "n3", id)
	assert.Equal(t, later, at)

	// An older publish does not regress the target (races in publish
	// fan-out can record out of order).
	v.RecordPublishTarget("r-1", "n0", later.Add(-2*time.Hour))
	id, _, _ = v.PublishTarget("r-1")
	assert.Equal(t, "n3", id, "an out-of-order older publish must not regress the probe target")

	// An unknown relay reads absent, not zero-valued.
	_, _, ok = v.PublishTarget("r-x")
	assert.False(t, ok)
}
