package relay_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network/p2p/relay"
)

// TestRegisterAndDispatch verifies that filtersMatch correctly routes events to
// the right handler and ignores events that don't match.
func TestRegisterAndDispatch(t *testing.T) {
	received := []*nostr.Event{}

	registry := relay.NewRegistry()
	registry.Register(relay.Subscription{
		Name: "test/kind-9999",
		Filters: nostr.Filters{
			{Kinds: []int{9999}},
		},
		Handler: func(_ context.Context, ev *nostr.Event) {
			received = append(received, ev)
		},
	})

	matchingEvent := &nostr.Event{Kind: 9999, Content: "hello"}
	nonMatchingEvent := &nostr.Event{Kind: 1, Content: "not for me"}

	// Simulate what the dispatch loop does.
	for _, ev := range []*nostr.Event{matchingEvent, nonMatchingEvent} {
		registry.DispatchForTest(ev)
	}

	assert.Len(t, received, 1)
	assert.Equal(t, matchingEvent, received[0])
}
