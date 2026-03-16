package twitter_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/twitter"
)

func setupService(t *testing.T) *twitter.Service {
	// For TDD, we can pass a nil DB or an in-memory DB later
	return twitter.NewService(nil)
}

func TestTwitter_FeedGet(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"limit": 40}`)
	resp, err := svc.Handle("feed.get", reqPayload)
	require.NoError(t, err)

	// Expected response based on BACKEND_API.md
	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	items, ok := result["items"].([]interface{})
	assert.True(t, ok, "Response should contain an 'items' array")
	assert.NotNil(t, items, "Items should not be nil")
	
	// Future TDD assertion: assert.GreaterOrEqual(t, len(items), 0)
}

func TestTwitter_PostCreate(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"content": "hello world"}`)
	// Commands should return nil payload, nil error to be converted to an ack
	resp, err := svc.Handle("post.create", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestTwitter_PostLike(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"postId": "123", "wotRating": 4}`)
	resp, err := svc.Handle("post.like", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestTwitter_PostRepost(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"postId": "123", "wotRating": 4}`)
	resp, err := svc.Handle("post.repost", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestTwitter_PostReply(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"postId": "123", "content": "reply text", "wotRating": 4}`)
	resp, err := svc.Handle("post.reply", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestTwitter_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown twitter operation")
}
