package stories_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	
	"nod3zer0/hyfae-v2/backend/pkg/stories"
)

func setupService(t *testing.T) *stories.Service {
	return stories.NewService(nil)
}

func TestStories_List(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"limit": 30}`)
	resp, err := svc.Handle("stories.list", reqPayload)
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	items, ok := result["items"].([]interface{})
	assert.True(t, ok, "Response should contain an 'items' array")
	assert.NotNil(t, items)
}

func TestStories_React(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"storyId": "123", "rating": 4.0}`)
	resp, err := svc.Handle("story.react", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestStories_Reply(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"storyId": "123", "message": "nice story"}`)
	resp, err := svc.Handle("story.reply", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestStories_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown stories operation")
}
