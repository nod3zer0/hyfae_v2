package identity_test

import (
	"encoding/json"
	"testing"
	"strings"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	
	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

func setupService(t *testing.T) *identity.Service {
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	return identity.NewService(db)
}

func TestIdentity_Generate(t *testing.T) {
	svc := setupService(t)

	resp, err := svc.Handle("generate", []byte(`{}`))
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	mnemonic, ok := result["mnemonic"].(string)
	assert.True(t, ok)
	assert.Equal(t, 24, len(strings.Split(mnemonic, " ")), "mnemonic should be 24 words")
	
	nostrNpub, ok := result["nostrNpub"].(string)
	assert.True(t, ok)
	assert.True(t, strings.HasPrefix(nostrNpub, "npub1"))

	nostrPriv, ok := result["nostrPriv"].(string)
	assert.True(t, ok)
	assert.True(t, strings.HasPrefix(nostrPriv, "nsec1"))
	
	yggPubKey, ok := result["yggPubKey"].(string)
	assert.True(t, ok)
	assert.Equal(t, 64, len(yggPubKey), "Ed25519 pubkey should be 64 hex chars")
}

func TestIdentity_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown identity operation")
}
