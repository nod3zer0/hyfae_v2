package identity_test

import (
	"testing"

	"github.com/nbd-wtf/go-nostr"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
)

func TestNewSigner_DerivesPubkey(t *testing.T) {
	privKey := nostr.GeneratePrivateKey()
	wantPub, err := nostr.GetPublicKey(privKey)
	require.NoError(t, err)

	signer, err := identity.NewSigner(privKey)
	require.NoError(t, err)
	assert.Equal(t, wantPub, signer.Pubkey())
}

func TestNewSigner_InvalidKey(t *testing.T) {
	_, err := identity.NewSigner("not-a-valid-hex-key")
	assert.Error(t, err)
}

func TestSigner_Sign(t *testing.T) {
	privKey := nostr.GeneratePrivateKey()
	signer, err := identity.NewSigner(privKey)
	require.NoError(t, err)

	evt := &nostr.Event{
		Kind:      1,
		PubKey:    signer.Pubkey(),
		CreatedAt: nostr.Now(),
		Content:   "hello",
	}
	require.NoError(t, signer.Sign(evt))

	ok, err := evt.CheckSignature()
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestSigner_ConversationKey_IsSymmetric(t *testing.T) {
	privA := nostr.GeneratePrivateKey()
	pubA, err := nostr.GetPublicKey(privA)
	require.NoError(t, err)
	signerA, err := identity.NewSigner(privA)
	require.NoError(t, err)

	privB := nostr.GeneratePrivateKey()
	pubB, err := nostr.GetPublicKey(privB)
	require.NoError(t, err)
	signerB, err := identity.NewSigner(privB)
	require.NoError(t, err)

	keyAB, err := signerA.ConversationKey(pubB)
	require.NoError(t, err)
	keyBA, err := signerB.ConversationKey(pubA)
	require.NoError(t, err)

	assert.Equal(t, keyAB, keyBA)
}
