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

	resp, err := svc.Handle("add_friend", payloadBytes)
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
