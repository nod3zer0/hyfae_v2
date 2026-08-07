package e2e

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestE2E_ChatMessagePropagation verifies that a Kind 4 direct message sent
// by one real engine propagates through a real in-process relay and is
// decrypted correctly by the recipient — chat.RegisterSync's live
// subscription is filtered by a p-tag matching the recipient's own pubkey.
func TestE2E_ChatMessagePropagation(t *testing.T) {
	lr := startLocalRelay(t)

	alice := newE2EUser(t, lr.URL, "alice")
	bob := newE2EUser(t, lr.URL, "bob")
	alice.startSync(t)
	bob.startSync(t)

	const content = "hey bob, real relay round trip"
	sendPayload, err := json.Marshal(map[string]string{
		"pubkey":  bob.testUser.NostrPub,
		"content": content,
	})
	require.NoError(t, err)
	_, err = alice.eng.ChatService().Handle("send", sendPayload)
	require.NoError(t, err)

	getPayload, err := json.Marshal(map[string]string{"pubkey": alice.testUser.NostrPub})
	require.NoError(t, err)

	waitFor(t, 5*time.Second, func() bool {
		resp, err := bob.eng.ChatService().Handle("get_messages", getPayload)
		if err != nil {
			return false
		}
		var result struct {
			Items []map[string]any `json:"items"`
		}
		if err := json.Unmarshal(resp, &result); err != nil {
			return false
		}
		for _, item := range result.Items {
			if item["content"] == content {
				return true
			}
		}
		return false
	})
}
