package main

// netstate_peers_test.go covers the net.peers op (relays-as-trackers ticket
// 10's UI half): the peer plane's address book crossing the ABI, read off the
// same view the dialer would act on. The seed is harness-side for the same
// excuse seedOutbox documents in hyfsim: the production path — a stranger's
// kind 11003 arriving over a subscription, our own echo coming back off a
// relay — ends at the same view write, and the wire-level discovery that
// produces the fact is hyfsim's TestPeerCapabilityFabricDiscovery.

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

func TestNetPeers_OpAnswersTheAddressBook(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	require.NotEmpty(t, selfPubkey, "the boot installs the identity before the book can be read")
	now := time.Now().UTC()
	// A stranger's fresh announcement, naming the relay it reads — one row for
	// the list, the relay spelled out, transport spelled "webrtc".
	netView.SetPeerCapability(network.PeerCapability{From: "aa-peer", Version: network.PeerCapabilityVersion, Listen: []string{"wss://relay-a.example"}}, now)
	// Our own announcement: the view holds it by design (netview.go), and the
	// who-can-I-ask read is the one that must drop it.
	netView.SetPeerCapability(network.PeerCapability{From: selfPubkey, Version: network.PeerCapabilityVersion, Listen: []string{"wss://home.example"}}, now)
	// Past the freshness floor: held, not acted on.
	netView.SetPeerCapability(network.PeerCapability{From: "bb-stale", Version: network.PeerCapabilityVersion, Listen: []string{"wss://relay-b.example"}}, now.Add(-network.ReferralFreshnessFloor-time.Hour))

	req := EngineRequest{RequestID: 4715, Module: "net", Operation: "peers", Type: "query",
		Payload: json.RawMessage(`{}`)}
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	EnqueueRequest(string(raw))
	evt := waitForRequest(t, ch, 4715, 5*time.Second)

	var answer struct {
		Peers []struct {
			Peer      string `json:"peer"`
			Transport string `json:"transport"`
			Addr      string `json:"addr"`
		} `json:"peers"`
	}
	require.NoError(t, json.Unmarshal(evt.Payload, &answer), "the op answers the address book over the envelope")
	assert.Equal(t, []struct {
		Peer      string `json:"peer"`
		Transport string `json:"transport"`
		Addr      string `json:"addr"`
	}{
		{Peer: "aa-peer", Transport: "webrtc", Addr: "wss://relay-a.example"},
	}, answer.Peers,
		"self and the stale claim stay out of a who-can-I-ask list; the fresh one carries the dial payload words")
}

// TestNetPeers_EmptyBookIsAPresentList is the no-plane posture: a node that
// has heard no announcement answers [] — a true statement the panel can
// render — with the key present, so a client never rereads an ack-as-no-data
// as loading (EngineHelper's rule, and netstate_host.go's).
func TestNetPeers_EmptyBookIsAPresentList(t *testing.T) {
	ch, _ := setupTestEngine(t)
	defer ShutdownEngine()

	req := EngineRequest{RequestID: 4716, Module: "net", Operation: "peers", Type: "query",
		Payload: json.RawMessage(`{}`)}
	raw, err := json.Marshal(req)
	require.NoError(t, err)
	EnqueueRequest(string(raw))
	evt := waitForRequest(t, ch, 4716, 5*time.Second)

	var payload map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(evt.Payload, &payload))
	peers, present := payload["peers"]
	require.True(t, present, "the key must be present on the empty book — absence is the ack shape, which reads as loading")
	var rows []json.RawMessage
	require.NoError(t, json.Unmarshal(peers, &rows))
	assert.Empty(t, rows)
}

// TestNetPeers_NilStateIsTheEmptyBook pins the handler against a bootless or
// post-shutdown read: net.rendezvous's op must not panic on a nil NetState the
// way net.state does not.
func TestNetPeers_NilStateIsTheEmptyBook(t *testing.T) {
	saved := netState
	netState = nil
	t.Cleanup(func() { netState = saved })

	answer, err := handlePeerBook(context.Background(), struct{}{})
	require.NoError(t, err)
	assert.Empty(t, answer.Peers)
	assert.NotNil(t, answer.Peers, "the empty answer is a present list, marshaling as [] rather than null")
}
