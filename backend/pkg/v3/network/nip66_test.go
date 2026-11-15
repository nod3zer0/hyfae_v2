package network

import (
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Network-pooling ticket 02: NIP-66 monitor ingestion — parse, the
// multi-source consensus rule (two independent monitors, or one trusted),
// the single-monitor-does-nothing guarantee, and the publish-plan kind gate.

func monitorNote(monitor string, createdAt time.Time, tags nostr.Tags) Note {
	n := Note{
		Kind:      KindRelayDiscovery,
		Author:    contact(monitor),
		Timestamp: createdAt,
		ExtraTags: tags,
	}
	return n
}

func TestNIP66_ParseMonitorFact(t *testing.T) {
	payment := true
	note := monitorNote("monitor-1", time.Unix(1730000000, 0), nostr.Tags{
		{"d", "wss://relay.example/"},
		{"n", "clearnet"},
		{"N", "11"}, {"N", "65"},
		{"k", "!30008"}, {"k", "!21003"}, {"k", "1"},
		{"R", "auth"}, {"R", "!payment"},
		{"t", "go"}, {"t", "nostr"},
	})
	fact, ok := ParseMonitorFact(note)
	require.True(t, ok)
	assert.Equal(t, "wss://relay.example/", fact.RelayURL)
	assert.Equal(t, "monitor-1", fact.Monitor)
	assert.Equal(t, "clearnet", fact.NetworkType)
	assert.Equal(t, []int{11, 65}, fact.SupportedNIPs)
	assert.Equal(t, []int{30008, 21003}, fact.RejectedKinds, "only !-prefixed kinds are refusals; a listed kind is not a refusal")
	assert.Equal(t, []string{"go", "nostr"}, fact.Topics)
	require.NotNil(t, fact.AuthRequired)
	assert.True(t, *fact.AuthRequired)
	require.NotNil(t, fact.PaymentRequired)
	assert.False(t, *fact.PaymentRequired, "!payment is a declared-free relay, not an absent one")
	_ = payment

	// Wrong kind and missing d coordinate are rejects, never partial facts.
	_, ok = ParseMonitorFact(Note{Kind: KindWantList, ExtraTags: nostr.Tags{{"d", "x"}}})
	assert.False(t, ok)
	_, ok = ParseMonitorFact(monitorNote("m", time.Now(), nostr.Tags{{"t", "go"}}))
	assert.False(t, ok, "no relay to talk about")
}

func TestNIP66_SingleMonitorEstablishesNothing(t *testing.T) {
	v := NewNetworkView()
	v.SetTransportUsable(TransportWSS, true)

	fact, ok := ParseMonitorFact(monitorNote("monitor-1", time.Now(), nostr.Tags{
		{"d", "wss://relay.example/"},
		{"k", "!30008"},
		{"R", "payment"},
	}))
	require.True(t, ok)
	v.RecordMonitorFact(fact)

	// One monitor, no trust oracle: no consensus on any field.
	_, established := v.MonitorConsensus("wss://relay.example/")
	assert.False(t, established, "a single untrusted monitor establishes nothing")
	assert.True(t, v.RelayAcceptsKind("wss://relay.example/", KindWantList),
		"no consensus, no refusal — unknown is accepting")

	// And no plan change: with the relay as the author's own outbox, the
	// publish plan for a want still names it — the fact changed nothing.
	v.SetRelayList("self", []Relay{relayA("wss://relay.example/", RelayOutbox)})
	r := NewRendezvous(v, "self", nil)
	want := Note{Kind: KindWantList, Author: contact("self")}
	assert.Equal(t, []string{"wss://relay.example/"}, endpointIDs(r.GetPublishRelays(want)),
		"no consensus means the relay stays a target")
}

func TestNIP66_TwoMonitorsAgreeingEstablishConsensus(t *testing.T) {
	v := NewNetworkView()
	for _, monitor := range []string{"monitor-1", "monitor-2"} {
		fact, ok := ParseMonitorFact(monitorNote(monitor, time.Now(), nostr.Tags{
			{"d", "wss://relay.example/"},
			{"k", "!30008"},
			{"R", "payment"},
			{"t", "go"},
		}))
		require.True(t, ok)
		v.RecordMonitorFact(fact)
	}

	consensus, ok := v.MonitorConsensus("wss://relay.example/")
	require.True(t, ok)
	assert.True(t, consensus.PaymentRequired)
	assert.Equal(t, []int{KindWantList}, consensus.RejectedKinds)
	assert.Equal(t, []string{"go"}, consensus.Topics)
	assert.False(t, v.RelayAcceptsKind("wss://relay.example/", KindWantList))
	assert.True(t, v.RelayAcceptsKind("wss://relay.example/", KindTextNote), "only the refused kind is refused")
}

func TestNIP66_TrustedSingleMonitorEstablishesConsensus(t *testing.T) {
	v := NewNetworkView()
	v.SetTrustOracle(staticOracle{"monitor-1": 1.0}, 0.6)

	fact, ok := ParseMonitorFact(monitorNote("monitor-1", time.Now(), nostr.Tags{
		{"d", "wss://relay.example/"},
		{"k", "!30008"},
	}))
	require.True(t, ok)
	v.RecordMonitorFact(fact)

	consensus, ok := v.MonitorConsensus("wss://relay.example/")
	require.True(t, ok, "one trusted monitor is the single-source exemption")
	assert.Equal(t, []int{KindWantList}, consensus.RejectedKinds)

	// Untrusted single monitor with an oracle installed: still nothing.
	v2 := NewNetworkView()
	v2.SetTrustOracle(staticOracle{}, 0.6)
	v2.RecordMonitorFact(fact)
	_, ok = v2.MonitorConsensus("wss://relay.example/")
	assert.False(t, ok, "one untrusted monitor with an oracle establishes nothing")
}

func TestNIP66_DisagreeingMonitorsEstablishNothing(t *testing.T) {
	v := NewNetworkView()
	a, _ := ParseMonitorFact(monitorNote("monitor-1", time.Now(), nostr.Tags{
		{"d", "wss://relay.example/"}, {"R", "payment"},
	}))
	b, _ := ParseMonitorFact(monitorNote("monitor-2", time.Now(), nostr.Tags{
		{"d", "wss://relay.example/"}, {"R", "!payment"},
	}))
	v.RecordMonitorFact(a)
	v.RecordMonitorFact(b)

	consensus, ok := v.MonitorConsensus("wss://relay.example/")
	assert.False(t, ok, "two monitors asserting different values establish nothing — absence, never resolution")
	_ = consensus
}

func TestNIP66_PublishPlanSkipsKindRefusingRelay(t *testing.T) {
	v := NewNetworkView()
	v.SetTransportUsable(TransportWSS, true)
	v.SetRelayList("self", []Relay{
		relayA("wss://refusing.example/", RelayOutbox),
		relayA("wss://accepting.example/", RelayOutbox),
	})
	for _, monitor := range []string{"monitor-1", "monitor-2"} {
		fact, ok := ParseMonitorFact(monitorNote(monitor, time.Now(), nostr.Tags{
			{"d", "wss://refusing.example/"},
			{"k", "!30008"},
		}))
		require.True(t, ok)
		v.RecordMonitorFact(fact)
	}

	r := NewRendezvous(v, "self", nil)
	// A want (kind 30008) must not be published to the refusing relay.
	got := endpointIDs(r.GetPublishRelays(Note{Kind: KindWantList, Author: contact("self")}))
	assert.Equal(t, []string{"wss://accepting.example/"}, got,
		"consensus-refusing relay is skipped for the refused kind")

	// An ordinary note is unaffected: the refusal is kind-scoped.
	got = endpointIDs(r.GetPublishRelays(Note{Kind: 1, Author: contact("self")}))
	assert.Len(t, got, 2, "kind 1 goes to both relays")
}

// staticOracle is a fixed trust map for the single-source exemption tests.
type staticOracle map[string]float64

func (o staticOracle) Trust(pubkey string) float64 { return o[pubkey] }
