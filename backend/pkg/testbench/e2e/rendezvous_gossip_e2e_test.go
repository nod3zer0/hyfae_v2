package e2e

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// TestE2E_RelayBridging verifies the core Pulse Mode claim: content becomes reachable
// on a relay it was never published to, via a well-connected peer bridging it, with no
// want/fulfill round trip needed on the receiving side.
//
// Topology: alice publishes only to R1. bridge is configured with R1 as its own
// general relay (so it directly receives alice's post) and follows both alice and a
// filler pubkey whose only known outbox is R2 — this makes rendezvous's greedy
// set-cover selector pick R2 as a topic relay (the filler doesn't need a real engine
// behind it; contacts_e2e_test.go establishes this same "follow a fictional pubkey"
// pattern is already used in this suite). bob is configured with R2 only and never
// touches R1 at all. Once bridge's evaluator selects+connects R2 (see selector.go's
// SelectRelays fix — cold-start topic relays are now connected immediately rather
// than only on the next 60s IncrementalReselect cycle) and receives alice's post,
// its bridge subscription should republish it to R2, where bob picks it up via its
// own normal feed subscription.
func TestE2E_RelayBridging(t *testing.T) {
	r1 := startLocalRelay(t)
	r2 := startLocalRelay(t)

	alice := newE2EUser(t, r1.URL, "alice")
	bridge := newE2EUser(t, r1.URL, "bridge")
	bob := newE2EUser(t, r2.URL, "bob")

	const fillerPub = "f177e700000000000000000000000000000000000000000000000000000000"

	// bridge follows alice (so its rendezvous-bridge subscription's Authors filter
	// includes her) and the filler pubkey (purely to give rendezvous's selector a
	// reason to pick R2 as a topic relay — see the topology note above).
	for _, pub := range []string{alice.testUser.NostrPub, fillerPub} {
		followPayload, err := json.Marshal(map[string]string{
			"npub":       pub,
			"activePriv": bridge.testUser.NostrPriv,
		})
		require.NoError(t, err)
		_, err = bridge.eng.NetworkService().Handle("follow", followPayload)
		require.NoError(t, err)
	}

	// Seed bridge's local NIP-65 knowledge directly rather than waiting for real
	// Kind 10002 propagation: alice's real outbox is R1 (so bridging's
	// directOutbox check correctly does NOT skip R1... wait, correctly identifies
	// R1 as already-covered so it does skip bridging there, and only bridges to R2
	// where she's absent), and the filler's outbox is R2 (the signal that makes R2
	// a topic relay).
	require.NoError(t, bridge.eng.DB().Q.UpsertUserRelay(bridge.eng.Context(), dbgen.UpsertUserRelayParams{
		Pubkey:   alice.testUser.NostrPub,
		RelayUrl: r1.URL,
		Role:     "outbox",
	}))
	require.NoError(t, bridge.eng.DB().Q.UpsertUserRelay(bridge.eng.Context(), dbgen.UpsertUserRelayParams{
		Pubkey:   fillerPub,
		RelayUrl: r2.URL,
		Role:     "outbox",
	}))

	require.NoError(t, bridge.eng.ConfigureRelay(r1.URL, "general"))
	bridge.startSync(t)

	alice.startSync(t)

	require.NoError(t, bob.eng.ConfigureRelay(r2.URL, "general"))
	bob.startSync(t)

	// Wait for bridge's rendezvous evaluator to run its first (cold-start)
	// evaluation and connect R2 as a topic relay.
	waitFor(t, 15*time.Second, func() bool {
		if bridge.eng.RendezvousService() == nil {
			return false
		}
		resp, err := bridge.eng.RendezvousService().Handle("selection.get", nil)
		if err != nil {
			return false
		}
		var sel struct {
			TopicRelays []string `json:"topicRelays"`
		}
		if err := json.Unmarshal(resp, &sel); err != nil {
			return false
		}
		for _, url := range sel.TopicRelays {
			if url == r2.URL {
				return true
			}
		}
		return false
	})

	const content = "hello from alice, bridged to a relay she never published to"
	createPayload, err := json.Marshal(map[string]string{"content": content})
	require.NoError(t, err)
	createResp, err := alice.eng.TwitterService().Handle("post.create", createPayload)
	require.NoError(t, err)
	var createResult struct {
		Success bool `json:"success"`
	}
	require.NoError(t, json.Unmarshal(createResp, &createResult))
	require.True(t, createResult.Success)

	// bob only ever connects to R2 — this only passes if bridging actually
	// delivered the post there.
	waitFor(t, 10*time.Second, func() bool {
		feedResp, err := bob.eng.TwitterService().Handle("feed.get", []byte(`{}`))
		if err != nil {
			return false
		}
		var feed struct {
			Items []map[string]any `json:"items"`
		}
		if err := json.Unmarshal(feedResp, &feed); err != nil {
			return false
		}
		for _, item := range feed.Items {
			if item["content"] == content {
				return true
			}
		}
		return false
	})
}

// TestE2E_WantlistFulfillment verifies the Archive Mode recovery path.
//
// Topology: alice is on R1 only and posts there. bob is on R2 only and has *never*
// shared a relay with alice — there is no ordinary-propagation path that could ever
// deliver her post to him, live or via backfill, so any recovery can only have come
// from an explicit want. helper is connected to both R1 (where she receives and
// stores alice's post via her own ordinary, unconditional Kind-1 subscription — no
// follow relationship needed for that) and R2 (where she'll see bob's want and
// fulfill it). helper does not follow alice, so relay bridging (a separate mechanism,
// gated on following the author) never activates here — this isolates the wantlist
// path specifically.
//
// This topology is also why a single-shared-relay design doesn't work for this test:
// a relay (khatru here, confirmed via eventstore.ErrDupEvent's handling in
// khatru's adding.go) does not re-broadcast a republish of an event ID it has already
// delivered to an already-open live subscription — recovery only actually happens
// when fulfillment lands the event on a relay where it's genuinely new to that
// specific requester.
func TestE2E_WantlistFulfillment(t *testing.T) {
	r1 := startLocalRelay(t)
	r2 := startLocalRelay(t)

	alice := newE2EUser(t, r1.URL, "alice")
	helper := newE2EUser(t, r1.URL, "helper")
	require.NoError(t, helper.eng.ConfigureRelay(r2.URL, "general"))
	bob := newE2EUser(t, r2.URL, "bob")

	alice.startSync(t)
	helper.startSync(t)
	bob.startSync(t)

	const content = "a post bob can never see except by wanting it"
	createPayload, err := json.Marshal(map[string]string{"content": content})
	require.NoError(t, err)
	createResp, err := alice.eng.TwitterService().Handle("post.create", createPayload)
	require.NoError(t, err)
	var createResult struct {
		Success bool   `json:"success"`
		EventID string `json:"eventId"`
	}
	require.NoError(t, json.Unmarshal(createResp, &createResult))
	require.True(t, createResult.Success)
	require.NotEmpty(t, createResult.EventID)

	// helper receives it ordinarily via R1 — confirms the fulfillment source
	// actually has something to give, independent of the wantlist mechanism itself.
	waitFor(t, 5*time.Second, func() bool {
		var count int
		row := helper.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM post WHERE event_id = ?", createResult.EventID)
		if err := row.Scan(&count); err != nil {
			return false
		}
		return count > 0
	})

	// bob never had it — R2 has never seen this event.
	var count int
	row := bob.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM post WHERE event_id = ?", createResult.EventID)
	require.NoError(t, row.Scan(&count))
	require.Equal(t, 0, count)

	require.NotNil(t, bob.eng.RendezvousService())
	_, err = bob.eng.RendezvousService().Handle("wantlist.broadcast", mustJSON(t, map[string]any{
		"type":    "event",
		"eventId": createResult.EventID,
	}))
	require.NoError(t, err)

	waitFor(t, 10*time.Second, func() bool {
		var count int
		row := bob.eng.DB().SQL().QueryRow("SELECT COUNT(*) FROM post WHERE event_id = ?", createResult.EventID)
		if err := row.Scan(&count); err != nil {
			return false
		}
		return count > 0
	})
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	return b
}
