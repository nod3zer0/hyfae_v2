package e2e

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestE2E_ContactListPropagation verifies that a Kind 3 contact list
// published by one real engine propagates through a real in-process relay
// and is ingested by another engine that already follows the publisher —
// network.RegisterSync scopes its Kind 3 filter to current follows at
// registration time, so Bob must follow Alice before starting sync.
func TestE2E_ContactListPropagation(t *testing.T) {
	lr := startLocalRelay(t)

	alice := newE2EUser(t, lr.URL, "alice")
	bob := newE2EUser(t, lr.URL, "bob")

	// Bob follows Alice locally before sync starts, so his Kind 3
	// subscription's author filter includes her.
	followBobToAlice, err := json.Marshal(map[string]string{
		"npub":       alice.testUser.Npub,
		"activePriv": bob.testUser.NostrPriv,
	})
	require.NoError(t, err)
	_, err = bob.eng.NetworkService().Handle("follow", followBobToAlice)
	require.NoError(t, err)

	bob.startSync(t)
	alice.startSync(t)

	// Alice follows a third party (not Bob — ingestContactList skips any
	// contact pubkey equal to the ingesting engine's own pubkey, so a
	// mutual follow wouldn't produce a visible edge on Bob's side). This
	// publishes her real Kind 3 event containing a p-tag for Carol.
	const carolPub = "c0ffee00000000000000000000000000000000000000000000000000000000"
	followAliceToCarol, err := json.Marshal(map[string]string{
		"npub":       carolPub,
		"activePriv": alice.testUser.NostrPriv,
	})
	require.NoError(t, err)
	_, err = alice.eng.NetworkService().Handle("follow", followAliceToCarol)
	require.NoError(t, err)

	waitFor(t, 5*time.Second, func() bool {
		graphResp, err := bob.eng.NetworkService().Handle("graph.get", []byte(`{}`))
		if err != nil {
			return false
		}
		var graph struct {
			Edges []map[string]any `json:"edges"`
		}
		if err := json.Unmarshal(graphResp, &graph); err != nil {
			return false
		}
		for _, e := range graph.Edges {
			if e["a"] == alice.testUser.NostrPub && e["b"] == carolPub && e["kind"] == "know" {
				return true
			}
		}
		return false
	})
}
