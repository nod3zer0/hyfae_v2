package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSurfaceLegsReplanAuthorsAddsLateOutboxWithoutUnrelatedChurn(t *testing.T) {
	view := NewNetworkView()
	view.SetTransportUsable(TransportWSS, true)
	outboxRelay(view, "alice", "old-outbox", "wss://old.example")
	manager := NewConnectionManager(NewRendezvous(view, "viewer", nil), view)
	var plans []Filter
	var cancelled int
	surfaces := NewSurfaceLegs(func(filter Filter) (*Subscription, error) {
		plans = append(plans, filter)
		ids := manager.StandRelays(filter)
		return &Subscription{Filter: filter, Relays: ids, Notes: make(chan Note, 2)}, nil
	}, func(*Subscription) { cancelled++ })

	initial := Filter{Kinds: []int{1}, Authors: []string{"alice"}, Since: time.Unix(100, 0)}
	_, err := surfaces.Stand("profile:alice", initial, func(Note) {})
	require.NoError(t, err)
	_, err = surfaces.Stand("profile:bob", Filter{Kinds: []int{1}, Authors: []string{"bob"}}, func(Note) {})
	require.NoError(t, err)

	unregister := view.OnRelayListChanged(func(author string) {
		surfaces.ReplanAuthors(author, func(string) func(Note) { return func(Note) {} }, manager.StandRelays)
	})
	defer unregister()

	outboxRelay(view, "alice", "new-outbox", "wss://new.example")
	require.Len(t, plans, 3, "only alice's newly learned source re-stands")
	assert.Equal(t, initial.Since, plans[2].Since, "the surface cursor survives the source replacement")
	assert.Equal(t, []string{"new-outbox"}, manager.StandRelays(plans[2]))
	assert.Equal(t, 1, cancelled, "the old matching surface is released exactly once")

	// Replaying the identical list must not stand another REQ or rewrite cursor.
	outboxRelay(view, "alice", "new-outbox", "wss://new.example")
	assert.Len(t, plans, 3, "an unchanged fresh endpoint set is a no-op")
}
