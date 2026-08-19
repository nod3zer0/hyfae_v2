package friendship_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

func TestFriendshipService_RequestSendAndList(t *testing.T) {
	db := setupDB(t)
	svc := friendship.NewService(db, nil)

	activeNsec, err := nip19.EncodePrivateKey(nostr.GeneratePrivateKey())
	require.NoError(t, err)
	targetPub, err := nostr.GetPublicKey(nostr.GeneratePrivateKey())
	require.NoError(t, err)

	payload, _ := json.Marshal(map[string]string{
		"targetPub":  targetPub,
		"message":    "hi",
		"activePriv": activeNsec,
	})

	resp, err := svc.Handle("request.send", payload)
	require.NoError(t, err)

	var result map[string]string
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.Equal(t, "sent", result["status"])

	resp, err = svc.Handle("request.list", []byte(`{}`))
	require.NoError(t, err)
	var listResult map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &listResult))
	requests := listResult["requests"].([]interface{})
	assert.Len(t, requests, 1)
}

func TestFriendshipService_RequestSendInvalidKey(t *testing.T) {
	db := setupDB(t)
	svc := friendship.NewService(db, nil)

	payload, _ := json.Marshal(map[string]string{
		"targetPub":  "deadbeef",
		"message":    "hi",
		"activePriv": "not-an-nsec",
	})

	resp, err := svc.Handle("request.send", payload)
	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestFriendshipService_RequestAcceptAndFriendsList(t *testing.T) {
	db := setupDB(t)
	svc := friendship.NewService(db, nil)

	activeNsec, err := nip19.EncodePrivateKey(nostr.GeneratePrivateKey())
	require.NoError(t, err)
	counterpartPub, err := nostr.GetPublicKey(nostr.GeneratePrivateKey())
	require.NoError(t, err)

	require.NoError(t, db.Q.InsertFriendRequest(context.Background(), dbgen.InsertFriendRequestParams{
		CounterpartPub: counterpartPub,
		Direction:      "received",
		Status:         "pending",
	}))

	payload, _ := json.Marshal(map[string]string{
		"counterpartPub": counterpartPub,
		"activePriv":     activeNsec,
	})

	resp, err := svc.Handle("request.accept", payload)
	require.NoError(t, err)
	var result map[string]string
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.Equal(t, "accepted", result["status"])

	resp, err = svc.Handle("friends.list", []byte(`{}`))
	require.NoError(t, err)
	var listResult map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &listResult))
	friends := listResult["friends"].([]interface{})
	require.Len(t, friends, 1)
	assert.Equal(t, counterpartPub, friends[0])
}

func TestFriendshipService_RequestReject(t *testing.T) {
	db := setupDB(t)
	svc := friendship.NewService(db, nil)

	counterpartPub, err := nostr.GetPublicKey(nostr.GeneratePrivateKey())
	require.NoError(t, err)

	require.NoError(t, db.Q.InsertFriendRequest(context.Background(), dbgen.InsertFriendRequestParams{
		CounterpartPub: counterpartPub,
		Direction:      "received",
		Status:         "pending",
	}))

	payload, _ := json.Marshal(map[string]string{"counterpartPub": counterpartPub})
	resp, err := svc.Handle("request.reject", payload)
	require.NoError(t, err)
	var result map[string]string
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.Equal(t, "rejected", result["status"])

	_, err = db.Q.GetFriendRequest(context.Background(), counterpartPub)
	assert.Error(t, err)
}

func TestFriendshipService_UnknownOperation(t *testing.T) {
	db := setupDB(t)
	svc := friendship.NewService(db, nil)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown friendship operation")
}
