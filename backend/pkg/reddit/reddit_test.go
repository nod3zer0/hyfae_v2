package reddit_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	
	"nod3zer0/hyfae-v2/backend/pkg/reddit"
)

func setupService(t *testing.T) *reddit.Service {
	return reddit.NewService(nil, nil)
}

func TestReddit_CommunitiesList(t *testing.T) {
	svc := setupService(t)

	resp, err := svc.Handle("communities.list", []byte(`{}`))
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	items, ok := result["items"].([]interface{})
	assert.True(t, ok, "Response should contain an 'items' array")
	assert.NotNil(t, items)
}

func TestReddit_FeedGet(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"community": "mycology", "limit": 50}`)
	resp, err := svc.Handle("feed.get", reqPayload)
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	assert.Equal(t, "mycology", result["community"])
	
	items, ok := result["items"].([]interface{})
	assert.True(t, ok)
	assert.NotNil(t, items)
}

func TestReddit_PostVote(t *testing.T) {
	svc := setupService(t)
	reqPayload := []byte(`{"community": "mycology", "postId": "123", "direction": "up", "wotRating": 4}`)
	
	resp, err := svc.Handle("post.vote", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestReddit_PostComment(t *testing.T) {
	svc := setupService(t)
	reqPayload := []byte(`{"postId": "123", "content": "hello", "wotRating": 4}`)
	
	resp, err := svc.Handle("post.comment", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestReddit_PostCreate(t *testing.T) {
	svc := setupService(t)
	reqPayload := []byte(`{"community": "mycology", "title": "mushrooms", "content": "are cool", "link": null}`)
	
	resp, err := svc.Handle("post.create", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestReddit_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown reddit operation")
}
