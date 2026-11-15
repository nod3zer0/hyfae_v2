package topic_test

import (
	"context"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine/enginetest"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Network-pooling ticket 02, module tier: a NIP-66 kind-30166 report from
// a monitor the reader trusts adopts its (relay, topic) pairs through the
// exact same machinery a peer's kind-30002 signal rides — and an unknown
// monitor adopts nothing, because an unknown signaler weighs zero.

const (
	trustedMonitorPubkey = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	unknownMonitorPubkey = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func monitorDiscoveryEvent(t *testing.T, monitor, relay string, topics ...string) nostr.Event {
	t.Helper()
	tags := nostr.Tags{{"d", relay}}
	for _, topic := range topics {
		tags = append(tags, nostr.Tag{"t", topic})
	}
	return nostr.Event{
		PubKey:    monitor,
		Kind:      network.KindRelayDiscovery,
		CreatedAt: nostr.Now(),
		Tags:      tags,
	}
}

func TestTopic_MonitorDiscoveryAdoptsThroughTrust(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	// Alice trusts the monitor under the very tag the report carries — the
	// per-tag weight a 30002 signaler needs, applied to the monitor.
	trustIn(t, alice, "go", trustedMonitorPubkey, 0.9)

	require.NoError(t, net.Publish(context.Background(),
		monitorDiscoveryEvent(t, trustedMonitorPubkey, "wss://monitor-relay.example/", "go")))

	assert.Eventually(t, func() bool {
		for _, relay := range alice.view.DiscoveredRelaysByTag("go", 10) {
			if relay.ID == "wss://monitor-relay.example/" {
				return true
			}
		}
		return false
	}, 2*time.Second, 10*time.Millisecond, "trusted monitor's topic pair adopted as a discovered relay")
}

func TestTopic_MonitorDiscoveryUnknownMonitorAdoptsNothing(t *testing.T) {
	net := &recordingNet{FakeNetwork: &enginetest.FakeNetwork{}}
	alice := newUser(t, net)

	// No trust edge to this monitor: its report changes nothing, the same
	// posture an unknown peer's 30002 carries.
	require.NoError(t, net.Publish(context.Background(),
		monitorDiscoveryEvent(t, unknownMonitorPubkey, "wss://stranger-relay.example/", "rust")))

	time.Sleep(100 * time.Millisecond)
	assert.Empty(t, alice.view.DiscoveredRelaysByTag("rust", 10),
		"unknown monitor weighs zero — no adoption, ever")
}
