package rendezvous_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/nbd-wtf/go-nostr/nip19"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/relay"
	"nod3zer0/hyfae-v2/backend/pkg/rendezvous"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

// noopManager is a *relay.Manager with zero connected relays, so PublishToAll
// safely no-ops without needing a real nostr.SimplePool — same pattern used
// in gossip_sync_test.go.
func noopManager() *relay.Manager {
	return relay.NewManager(context.Background(), nil, nil)
}

func TestPublishRelayList_NoRelaysConfigured(t *testing.T) {
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	defer db.Close()

	signer, err := identity.NewSigner(nostr.GeneratePrivateKey())
	require.NoError(t, err)

	err = rendezvous.PublishRelayList(context.Background(), db, noopManager(), signer)
	assert.NoError(t, err)
}

func TestService_RelayListPublish(t *testing.T) {
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	defer db.Close()

	svc := rendezvous.NewService(db, noopManager())

	activeNsec, err := nip19.EncodePrivateKey(nostr.GeneratePrivateKey())
	require.NoError(t, err)

	payload, _ := json.Marshal(map[string]string{"activePriv": activeNsec})
	resp, err := svc.Handle("relay_list.publish", payload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.Equal(t, true, result["success"])
}

func TestService_RelayListPublish_InvalidKey(t *testing.T) {
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	defer db.Close()

	svc := rendezvous.NewService(db, noopManager())

	payload, _ := json.Marshal(map[string]string{"activePriv": "not-an-nsec"})
	resp, err := svc.Handle("relay_list.publish", payload)
	assert.Error(t, err)
	assert.Nil(t, resp)
}

func TestPublishRelayList_WithRelaysConfigured(t *testing.T) {
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	defer db.Close()

	require.NoError(t, db.Q.InsertRelay(context.Background(), dbgen.InsertRelayParams{
		Url:      "wss://relay.example.com",
		IsCustom: 0,
	}))

	signer, err := identity.NewSigner(nostr.GeneratePrivateKey())
	require.NoError(t, err)

	err = rendezvous.PublishRelayList(context.Background(), db, noopManager(), signer)
	assert.NoError(t, err)
}
