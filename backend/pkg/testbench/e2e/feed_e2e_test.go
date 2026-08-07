package e2e

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestE2E_FeedPostPropagation verifies that a Kind 1 note posted by one
// real engine propagates through a real in-process relay and appears in
// another engine's feed — twitter.RegisterSync's feed subscription has no
// author filter, so this only requires both engines sharing one relay.
func TestE2E_FeedPostPropagation(t *testing.T) {
	lr := startLocalRelay(t)

	alice := newE2EUser(t, lr.URL, "alice")
	bob := newE2EUser(t, lr.URL, "bob")
	alice.startSync(t)
	bob.startSync(t)

	const content = "hello from alice, e2e style"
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

	waitFor(t, 5*time.Second, func() bool {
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
