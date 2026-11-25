package rendezvous

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// TestNoticeCoverageRead_ProjectsTheViewerGate pins the network-view op's
// shape: the covered set as the viewer computed it — per subject, the
// qualifying claimants with their outbox relays and presence age, tags
// named by their own spelling, empty a valid day-zero answer.
func TestNoticeCoverageRead_ProjectsTheViewerGate(t *testing.T) {
	view := network.NewNetworkView()
	view.SetNoticeTrustReader(func(string) float64 { return network.ServingTrustLine })
	r := &Rendezvous{view: view, self: "self"}

	// the author's outbox and two claimants standing it, via the same
	// ingest path the wire uses
	view.SetRelayList("pk-author", []network.Relay{{ID: "wss://r-author", Type: network.RelayOutbox}})
	for _, claimant := range []string{"fwd-a", "fwd-b"} {
		view.SetRelayList(claimant, []network.Relay{{ID: "wss://r-author", Type: network.RelayOutbox}})
		require.NoError(t, r.ingestForwarderPresence(module.Context{}, fwdEvent(t, claimant, network.KindPresence,
			network.Presence{From: claimant, Relays: []string{"wss://r-author"}})))
		require.NoError(t, r.ingestForwarderClaim(module.Context{}, fwdEvent(t, claimant, network.KindForwarderClaim,
			network.ForwarderClaim{From: claimant, SubjectType: network.ClaimSubjectAuthor, SubjectID: "pk-author"})))
	}
	// a tag claim pair too — the subject name is the tag's own spelling;
	// the cross-check resolves tag subjects against observed activity or
	// adopted signals, so the relay needs evidence first
	view.RecordTagActivity("mycology", "wss://r-author")
	for _, claimant := range []string{"fwd-a", "fwd-b"} {
		require.NoError(t, r.ingestForwarderClaim(module.Context{}, fwdEvent(t, claimant, network.KindForwarderClaim,
			network.ForwarderClaim{From: claimant, SubjectType: network.ClaimSubjectTag, SubjectID: "mycology"})))
	}

	resp, err := r.handleNoticeCoverage(context.Background())
	require.NoError(t, err)
	require.Len(t, resp.Entries, 2)

	var author, tag *NoticeCoverageEntry
	for i := range resp.Entries {
		switch resp.Entries[i].SubjectType {
		case network.ClaimSubjectAuthor:
			author = &resp.Entries[i]
		case network.ClaimSubjectTag:
			tag = &resp.Entries[i]
		}
	}
	require.NotNil(t, author)
	assert.Equal(t, "pk-author", author.SubjectID)
	require.Len(t, author.Claimants, 2)
	for _, c := range author.Claimants {
		assert.Equal(t, []string{"wss://r-author"}, c.RelayIDs,
			"claimant relay IDs are the notice leg's dial targets")
		assert.GreaterOrEqual(t, c.PresenceAgeSeconds, 0,
			"presence age is the honest freshness display, never a boolean")
		assert.Empty(t, c.Name, "no store wired: the pubkey fallback is the client's business")
	}
	require.NotNil(t, tag)
	assert.Equal(t, "mycology", tag.SubjectName, "the tag is its own name — the spelling is the community")

	// empty covered set is a valid day-zero answer, not an error
	bare := &Rendezvous{view: network.NewNetworkView(), self: "self"}
	empty, err := bare.handleNoticeCoverage(context.Background())
	require.NoError(t, err)
	assert.Empty(t, empty.Entries)
}

// TestNoticeCoverageRead_IsRegisteredUnderItsName pins the op's wire
// name: the frontend's op constants and the API manifest both spell it,
// so a rename here breaks them loudly instead of silently 404ing.
func TestNoticeCoverageRead_IsRegisteredUnderItsName(t *testing.T) {
	r := &Rendezvous{}
	found := false
	for _, op := range r.Operations() {
		if op.Name == "noticeCoverage" {
			found = true
		}
	}
	assert.True(t, found, "noticeCoverage must be reachable under its documented name")
}
