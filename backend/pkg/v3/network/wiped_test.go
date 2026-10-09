package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// TestWipedVerdictMark proves the canary's landing zone in NetworkView:
// a wiped relay reads as wiped (with the verdict's timestamp), a hit
// clears the mark entirely, and an unmarked relay reads zero — the same
// write pattern SetCongested established for liveness observations.
func TestWipedVerdictMark(t *testing.T) {
	v := NewNetworkView()

	// Day-zero: nothing is wiped.
	at, wiped := v.WipedAt("r-1")
	assert.False(t, wiped)
	assert.True(t, at.IsZero(), "an unmarked relay has no verdict timestamp")

	// Three misses: the verdict lands with a timestamp.
	marked := time.Now()
	v.MarkWiped("r-1")
	at, wiped = v.WipedAt("r-1")
	assert.True(t, wiped)
	assert.False(t, at.Before(marked), "the verdict records when it was set")

	// A single hit resets the counter's consequence: the relay is no
	// longer wiped (the miss counter itself lives in the Healer, not
	// the view — the view only holds the current verdict).
	v.ClearWiped("r-1")
	_, wiped = v.WipedAt("r-1")
	assert.False(t, wiped)

	// Clearing an unmarked relay is a no-op, not a panic.
	v.ClearWiped("r-1")
	_, wiped = v.WipedAt("r-1")
	assert.False(t, wiped)
}

// TestWipedVerdictsSurviveUnrelatedWrites proves the verdict shares the
// liveness map's write path without clobbering it: marking a relay
// wiped, then recording latency, leaves both observations readable —
// a wiped-but-fast relay is a coherent state (the relay is alive, our
// content just is not on it).
func TestWipedVerdictsSurviveUnrelatedWrites(t *testing.T) {
	v := NewNetworkView()
	v.MarkWiped("r-1")
	v.RecordLatency("r-1", 42)

	_, wiped := v.WipedAt("r-1")
	assert.True(t, wiped, "a latency write must not clear the verdict")
	h := v.Health("r-1")
	assert.Equal(t, 42, h.LatencyMS, "the verdict must not clobber liveness")

	// And a wiped verdict does not touch other relays.
	v.MarkWiped("r-1")
	_, other := v.WipedAt("r-2")
	assert.False(t, other)
}
