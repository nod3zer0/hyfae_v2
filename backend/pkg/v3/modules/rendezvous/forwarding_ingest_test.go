package rendezvous

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// fwdEvent builds a fake wire event of the given kind authored by pubkey,
// carrying payload as content JSON — enough for the parse-only ingest path
// (signature verification happens upstream of module handlers).
func fwdEvent(t *testing.T, pubkey string, kind int, payload any) *nostr.Event {
	t.Helper()
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	return &nostr.Event{PubKey: pubkey, Kind: kind, Content: string(body), CreatedAt: nostr.Now()}
}

func TestIngestForwarderPresenceAndClaimFeedTheCoveredSet(t *testing.T) {
	view := network.NewNetworkView()
	view.SetNoticeTrustReader(func(string) float64 { return network.ServingTrustLine })
	r := &Rendezvous{view: view, self: "self"}

	view.SetRelayList("pk-author", []network.Relay{{ID: "wss://r-author", Type: network.RelayOutbox}})
	for _, claimant := range []string{"fwd-a", "fwd-b"} {
		view.SetRelayList(claimant, []network.Relay{{ID: "wss://r-author", Type: network.RelayOutbox}})
		require.NoError(t, r.ingestForwarderPresence(module.Context{}, fwdEvent(t, claimant, network.KindPresence,
			network.Presence{From: claimant, Relays: []string{"wss://r-author"}})))
		require.NoError(t, r.ingestForwarderClaim(module.Context{}, fwdEvent(t, claimant, network.KindForwarderClaim,
			network.ForwarderClaim{From: claimant, SubjectType: network.ClaimSubjectAuthor, SubjectID: "pk-author"})))
	}

	coverage := view.NoticeCoverage(time.Now())
	require.Contains(t, coverage, (network.NoticeSubject{Type: network.ClaimSubjectAuthor, ID: "pk-author"}),
		"ingested presence + claims from two fresh trusted claimants cover the author")
}

func TestIngestForwarderEventsRejectMalformedAndSelfEcho(t *testing.T) {
	view := network.NewNetworkView()
	view.SetNoticeTrustReader(func(string) float64 { return network.ServingTrustLine })
	r := &Rendezvous{view: view, self: "fwd-a"}

	// malformed payloads are not this node's error to log
	require.NoError(t, r.ingestForwarderPresence(module.Context{}, fwdEvent(t, "fwd-b", network.KindPresence,
		network.Presence{From: "fwd-b"})), "presence with no relays parses false, ingests quiet")
	require.NoError(t, r.ingestForwarderClaim(module.Context{}, fwdEvent(t, "fwd-b", network.KindForwarderClaim,
		network.ForwarderClaim{From: "fwd-b"})))

	// our own editions echo back: the local publish already recorded them
	require.NoError(t, r.ingestForwarderPresence(module.Context{}, fwdEvent(t, "fwd-a", network.KindPresence,
		network.Presence{From: "fwd-a", Relays: []string{"wss://x"}})))
	require.NoError(t, r.ingestForwarderClaim(module.Context{}, fwdEvent(t, "fwd-a", network.KindForwarderClaim,
		network.ForwarderClaim{From: "fwd-a", SubjectType: network.ClaimSubjectAuthor, SubjectID: "pk-x"})))

	assert.Empty(t, view.NoticeCoverage(time.Now()),
		"neither malformed input nor our own echo reaches the covered set")
}
