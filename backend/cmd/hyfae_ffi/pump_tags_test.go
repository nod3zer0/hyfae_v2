package main

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

// Network-pooling ticket 11's consumer (bug 01): the tags-scoped REQ —
// the continuous mode's other half. A stranger's post carrying a
// followed tag arrives through this sub as an ORDINARY row input (the
// engine's dispatch — the post module's own subscription ingests it),
// never the ring: the ring's discovered=1 exclusion is exactly what
// made a zero-follow node's home stay empty.

func TestStartEventPump_TagsSubStandsAndRoutesOrdinary(t *testing.T) {
	ch := make(chan []byte, 100)
	eventSink = func(b []byte) { ch <- b }
	t.Cleanup(func() { eventSink = nil })

	tags := []string{"mycology"}
	h := newPumpHarnessWithTags(t, func(localPubkey string) map[string]module.ModuleInfo {
		return map[string]module.ModuleInfo{
			"notifier": (notifierModule{localPubkey: localPubkey}).HyfaeModule(),
		}
	}, tags)

	// The tags REQ was stood: posts and calendar events, the subscribed tag,
	// no author constraint (strangers are the point), a since cutoff like
	// every sub.
	found := false
	for _, f := range h.conn.subFms {
		if len(f.Tags) == 1 && f.Tags[0] == "mycology" {
			found = true
			require.Len(t, f.Kinds, 2)
			assert.Contains(t, f.Kinds, 1)
			assert.Contains(t, f.Kinds, 31923)
			assert.Nil(t, f.Authors)
			assert.False(t, f.Since.IsZero(), "the tags REQ carries its own since cutoff")
		}
	}
	require.True(t, found, "the tags-scoped REQ was stood")

	// A stranger's tagged post arriving on the tags sub routes to the
	// ENGINE — the ordinary-row input the post module's subscription
	// ingests — observable through the notifier fixture. The ring never
	// sees it (the discovery-sub detection requires an unconstrained
	// filter; this one carries the tag).
	stranger := signedNote(t, 1)
	stranger.Tags = []string{"mycology"}
	h.conn.feed <- stranger

	require.Eventually(t, func() bool {
		select {
		case raw := <-ch:
			var evt EngineEvent
			if err := json.Unmarshal(raw, &evt); err != nil {
				return false
			}
			return evt.Type == "notification"
		default:
			return false
		}
	}, 5*time.Second, 10*time.Millisecond, "the stranger's tagged post reached the engine as ordinary input")
}
