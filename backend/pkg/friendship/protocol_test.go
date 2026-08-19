package friendship_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip44"
	"github.com/nbd-wtf/go-nostr/nip59"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/friendship"
	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

func setupDB(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return db
}

func newTestSigner(t *testing.T) *identity.Signer {
	t.Helper()
	signer, err := identity.NewSigner(nostr.GeneratePrivateKey())
	require.NoError(t, err)
	return signer
}

// giftWrapFrom builds a gift-wrapped rumor the same way publishGiftWrap does
// internally, so tests can feed a realistic incoming event to
// HandleIncomingGiftWrap without needing a real relay round trip.
func giftWrapFrom(t *testing.T, sender *identity.Signer, recipientPub string, rumor nostr.Event) *nostr.Event {
	t.Helper()
	convKey, err := sender.ConversationKey(recipientPub)
	require.NoError(t, err)
	encrypt := func(plaintext string) (string, error) { return nip44.Encrypt(plaintext, convKey) }
	gw, err := nip59.GiftWrap(rumor, recipientPub, encrypt, sender.Sign, nil)
	require.NoError(t, err)
	return &gw
}

func TestSendFriendRequest_InsertsPendingRequest(t *testing.T) {
	db := setupDB(t)
	alice := newTestSigner(t)
	bob := newTestSigner(t)

	err := friendship.SendFriendRequest(context.Background(), db, nil, alice, bob.Pubkey(), "hi bob")
	require.NoError(t, err)

	req, err := db.Q.GetFriendRequest(context.Background(), bob.Pubkey())
	require.NoError(t, err)
	assert.Equal(t, "sent", req.Direction)
	assert.Equal(t, "pending", req.Status)
}

func TestSendFriendAccept_UpdatesStatusAndSharesTrustWithoutError(t *testing.T) {
	db := setupDB(t)
	bob := newTestSigner(t)
	alice := newTestSigner(t)

	require.NoError(t, db.Q.InsertFriendRequest(context.Background(), dbgen.InsertFriendRequestParams{
		CounterpartPub: alice.Pubkey(),
		Direction:      "received",
		Status:         "pending",
	}))
	require.NoError(t, db.Q.InsertNode(context.Background(), "somesubject"))
	require.NoError(t, db.Q.UpsertTrustEvaluation(context.Background(), dbgen.UpsertTrustEvaluationParams{
		ID:         "eval-1",
		SubjectPub: "somesubject",
		Tag:        "tech",
		Weight:     0.8,
		Source:     "manual",
	}))

	err := friendship.SendFriendAccept(context.Background(), db, nil, bob, alice.Pubkey())
	require.NoError(t, err)

	req, err := db.Q.GetFriendRequest(context.Background(), alice.Pubkey())
	require.NoError(t, err)
	assert.Equal(t, "accepted", req.Status)
}

func TestHandleIncomingGiftWrap_FriendRequest(t *testing.T) {
	db := setupDB(t)
	bob := newTestSigner(t)
	alice := newTestSigner(t)

	content, _ := json.Marshal(map[string]string{"type": "friend_request", "message": "hi bob"})
	rumor := nostr.Event{
		Kind:      friendship.KindFriendRequest,
		PubKey:    alice.Pubkey(),
		Content:   string(content),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", bob.Pubkey()}},
	}
	gw := giftWrapFrom(t, alice, bob.Pubkey(), rumor)

	var gotPayload []byte
	emit := func(typ, mod, op string, payload []byte) { gotPayload = payload }

	err := friendship.HandleIncomingGiftWrap(context.Background(), db, bob, gw, emit)
	require.NoError(t, err)

	req, err := db.Q.GetFriendRequest(context.Background(), alice.Pubkey())
	require.NoError(t, err)
	assert.Equal(t, "received", req.Direction)
	assert.Equal(t, "pending", req.Status)

	var payload map[string]string
	require.NoError(t, json.Unmarshal(gotPayload, &payload))
	assert.Equal(t, alice.Pubkey(), payload["counterpartPub"])
	assert.Equal(t, "hi bob", payload["message"])
}

func TestHandleIncomingGiftWrap_FriendAccept(t *testing.T) {
	db := setupDB(t)
	alice := newTestSigner(t)
	bob := newTestSigner(t)

	require.NoError(t, db.Q.InsertFriendRequest(context.Background(), dbgen.InsertFriendRequestParams{
		CounterpartPub: bob.Pubkey(),
		Direction:      "sent",
		Status:         "pending",
	}))

	content, _ := json.Marshal(map[string]string{"type": "friend_accept"})
	rumor := nostr.Event{
		Kind:      friendship.KindFriendAccept,
		PubKey:    bob.Pubkey(),
		Content:   string(content),
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", alice.Pubkey()}},
	}
	gw := giftWrapFrom(t, bob, alice.Pubkey(), rumor)

	err := friendship.HandleIncomingGiftWrap(context.Background(), db, alice, gw, nil)
	require.NoError(t, err)

	req, err := db.Q.GetFriendRequest(context.Background(), bob.Pubkey())
	require.NoError(t, err)
	assert.Equal(t, "accepted", req.Status)
}

func TestHandleIncomingGiftWrap_UnknownKind(t *testing.T) {
	db := setupDB(t)
	bob := newTestSigner(t)
	alice := newTestSigner(t)

	rumor := nostr.Event{
		Kind:      9999,
		PubKey:    alice.Pubkey(),
		Content:   "",
		CreatedAt: nostr.Now(),
		Tags:      nostr.Tags{{"p", bob.Pubkey()}},
	}
	gw := giftWrapFrom(t, alice, bob.Pubkey(), rumor)

	err := friendship.HandleIncomingGiftWrap(context.Background(), db, bob, gw, nil)
	assert.NoError(t, err)
}
