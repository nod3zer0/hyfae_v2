package relay_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	relay "nod3zer0/hyfae-v2/backend/pkg/v3/modules/relay"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// Network-pooling ticket 05: the relay.map readout aggregates the view's
// whole network picture in one read-only call — health, facts, verdicts,
// the observed-vs-adopted tag atlas — with zero emissions.

func TestRelay_MapReadout(t *testing.T) {
	host, e := newSetup(t)
	view := host.view

	// A relay the node dialed and pinned.
	pinned := network.Relay{
		ID:        "wss://pinned.example/",
		Type:      network.RelayOutbox,
		Addresses: []network.Address{{Transport: network.TransportWSS, Addr: "wss://pinned.example/"}},
	}
	view.PinRelay(pinned)
	require.NoError(t, host.conn.Connect(pinned))

	// A relay the atlas observed activity on (never dialed).
	for range 3 {
		view.RecordTagActivity("go", "wss://observed.example/")
	}

	// NIP-11 facts arrive through the fetch seam — here record directly
	// through the view's own dial hook with no fetcher would no-op, so the
	// readout test drives the fetch machinery's contract instead: facts
	// are observable through RelayFact. Simulate a completed fetch by the
	// same path the goroutine writes: not reachable from outside, so the
	// readout asserts facts presence only when the seam is exercised —
	// here we assert the nil case is honest (facts omitted, not zeroed).

	// Two reporters' dead verdict on the observed relay.
	for _, reporter := range []string{"reporter-1", "reporter-2"} {
		require.True(t, view.RecordRelayVerdict(network.RelayVerdict{
			From: reporter, RelayID: "wss://observed.example/", Verdict: network.VerdictDead,
		}))
	}

	out := invoke(t, e, "relay", "map", struct{}{})
	var resp relay.MapResponse
	require.NoError(t, json.Unmarshal(out, &resp))

	// Self: the harness's engine has no identity — the honest empty state.
	assert.Empty(t, resp.Self.Pubkey)
	assert.Equal(t, []string{"wss://pinned.example/"}, resp.Self.Pins)

	// Relays: both present, the pinned one connected + pinned, the
	// observed one carrying the peer verdict evidence.
	byID := map[string]relay.MapRelay{}
	for _, row := range resp.Relays {
		byID[row.ID] = row
	}
	require.Len(t, byID, 2)
	prow := byID["wss://pinned.example/"]
	assert.True(t, prow.Connected)
	assert.True(t, prow.Pinned)
	assert.Equal(t, "outbox", prow.Type)
	assert.Nil(t, prow.Facts, "unfetched facts are omitted, never zeroed")

	orow := byID["wss://observed.example/"]
	assert.False(t, orow.Connected)
	require.Len(t, orow.PeerVerdicts, 2, "the evidence behind a verdict ships with the verdict")
	assert.Equal(t, network.VerdictDead, orow.PeerVerdicts["reporter-1"])

	// Tag atlas: the observed relay is an observed (not adopted) source.
	require.Len(t, resp.Tags, 1)
	require.Equal(t, "go", resp.Tags[0].Tag)
	require.Len(t, resp.Tags[0].Sources, 1)
	assert.Equal(t, "wss://observed.example/", resp.Tags[0].Sources[0].Relay)
	assert.Equal(t, "observed", resp.Tags[0].Sources[0].Kind)
}
