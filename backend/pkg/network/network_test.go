package network_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"
	
	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

func setupService(t *testing.T) *network.Service {
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	return network.NewService(db)
}

func TestNetwork_GraphGet(t *testing.T) {
	svc := setupService(t)

	resp, err := svc.Handle("graph.get", []byte(`{}`))
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	nodes, ok := result["nodes"].([]interface{})
	assert.True(t, ok)
	assert.NotNil(t, nodes)
	
	edges, ok := result["edges"].([]interface{})
	assert.True(t, ok)
	assert.NotNil(t, edges)
}

func TestNetwork_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown network operation")
}

func TestNetwork_AddFriend(t *testing.T) {
	svc := setupService(t)

	// Generate keys for Active User
	activePriv := nostr.GeneratePrivateKey()
	activePub, _ := nostr.GetPublicKey(activePriv)
	activeNsec, _ := nip19.EncodePrivateKey(activePriv)

	// Generate keys for Target Friend
	targetPriv := nostr.GeneratePrivateKey()
	targetPub, _ := nostr.GetPublicKey(targetPriv)
	targetNpub, _ := nip19.EncodePublicKey(targetPub)

	payload := map[string]string{
		"npub":       targetNpub,
		"activePriv": activeNsec,
	}
	payloadBytes, _ := json.Marshal(payload)

	resp, err := svc.Handle("follow", payloadBytes)
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	assert.Equal(t, "success", result["status"])

	// Validate the returned Nostr event
	eventMap, ok := result["event"].(map[string]interface{})
	require.True(t, ok)

	assert.Equal(t, float64(3), eventMap["kind"])
	assert.Equal(t, activePub, eventMap["pubkey"])

	tags := eventMap["tags"].([]interface{})
	require.Len(t, tags, 1) // We just added exactly 1 friend
	
	firstTag := tags[0].([]interface{})
	assert.Equal(t, "p", firstTag[0])
	assert.Equal(t, targetPub, firstTag[1])
}

func TestNetwork_RemoveFollow(t *testing.T) {
	svc := setupService(t)

	activePriv := nostr.GeneratePrivateKey()
	activePub, _ := nostr.GetPublicKey(activePriv)
	activeNsec, _ := nip19.EncodePrivateKey(activePriv)

	targetPriv := nostr.GeneratePrivateKey()
	targetPub, _ := nostr.GetPublicKey(targetPriv)
	targetNpub, _ := nip19.EncodePublicKey(targetPub)

	followPayload, _ := json.Marshal(map[string]string{
		"npub":       targetNpub,
		"activePriv": activeNsec,
	})
	_, err := svc.Handle("follow", followPayload)
	require.NoError(t, err)

	unfollowPayload, _ := json.Marshal(map[string]string{
		"npub":       targetNpub,
		"activePriv": activeNsec,
	})
	resp, err := svc.Handle("unfollow", unfollowPayload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.Equal(t, "success", result["status"])

	eventMap, ok := result["event"].(map[string]interface{})
	require.True(t, ok)
	assert.Equal(t, activePub, eventMap["pubkey"])

	tags := eventMap["tags"].([]interface{})
	assert.Len(t, tags, 0) // no follows remain after unfollow
}

func TestNetwork_TrustEvaluate_WithoutActivePriv(t *testing.T) {
	svc := setupService(t)

	payload, _ := json.Marshal(map[string]interface{}{
		"subjectPub": "some-subject-pub",
		"tag":        "tech",
		"weight":     0.75,
		"source":     "manual",
	})

	resp, err := svc.Handle("trust.evaluate", payload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.Equal(t, true, result["success"])
	assert.Equal(t, 0.75, result["weight"])
}

func TestNetwork_TrustEvaluate_WithActivePrivSharesToFriends(t *testing.T) {
	svc := setupService(t)

	activeNsec, _ := nip19.EncodePrivateKey(nostr.GeneratePrivateKey())

	payload, _ := json.Marshal(map[string]interface{}{
		"subjectPub": "some-subject-pub",
		"tag":        "tech",
		"weight":     0.5,
		"source":     "manual",
		"activePriv": activeNsec,
	})

	// No accepted friends exist yet, so ShareTrustUpdate is a no-op — the
	// evaluation itself must still succeed.
	resp, err := svc.Handle("trust.evaluate", payload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.Equal(t, true, result["success"])
}

func TestNetwork_TrustEvaluate_InvalidWeight(t *testing.T) {
	svc := setupService(t)

	payload, _ := json.Marshal(map[string]interface{}{
		"subjectPub": "some-subject-pub",
		"tag":        "tech",
		"weight":     1.5,
	})

	resp, err := svc.Handle("trust.evaluate", payload)
	assert.Error(t, err)
	assert.Nil(t, resp)
}
