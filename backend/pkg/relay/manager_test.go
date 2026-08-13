package relay_test

import (
	"context"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"

	"nod3zer0/hyfae-v2/backend/pkg/relay"
)

// TestSubscribedFilters_MergesAllHandlers guards against a regression where
// dynamically-added relays (rendezvous's IncrementalReselect) passed nil filters to
// ConnectRelay instead of the real subscribed set, silently preventing those relays
// from ever dispatching events to any handler.
func TestSubscribedFilters_MergesAllHandlers(t *testing.T) {
	mgr := relay.NewManager(context.Background(), nil, nil)

	mgr.SetHandlers([]relay.Subscription{
		{Name: "a", Filters: nostr.Filters{{Kinds: []int{1}}}},
		{Name: "b", Filters: nostr.Filters{{Kinds: []int{7}}, {Kinds: []int{6}}}},
	})

	merged := mgr.SubscribedFilters()
	assert.Len(t, merged, 3)
}

func TestSubscribedFilters_EmptyWhenNoHandlers(t *testing.T) {
	mgr := relay.NewManager(context.Background(), nil, nil)
	assert.Empty(t, mgr.SubscribedFilters())
}
