package twitter_test

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/twitter"
)

func setupDB(t *testing.T) *store.DB {
	t.Helper()
	_ = os.Chdir("../..")
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })

	// Create a user identity so operations that need signing work.
	idSvc := identity.NewService(db)
	_, err = idSvc.Handle("generate", []byte(`{}`))
	require.NoError(t, err)
	return db
}

func TestTwitter_UnknownOperation(t *testing.T) {
	svc := twitter.NewService(nil, nil)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown twitter operation")
}

func TestTwitter_FeedGet_Empty(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	resp, err := svc.Handle("feed.get", []byte(`{"limit": 10}`))
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	items := result["items"].([]interface{})
	assert.NotNil(t, items)
	assert.Len(t, items, 0)
}

func TestTwitter_PostCreate_Success(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	resp, err := svc.Handle("post.create", []byte(`{"content": "hello nostr"}`))
	require.NoError(t, err)
	require.NotNil(t, resp)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.True(t, result["success"].(bool))
	assert.NotEmpty(t, result["eventId"])
}

func TestTwitter_PostCreate_WithTags(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	resp, err := svc.Handle("post.create", []byte(`{"content": "tagged post", "tags": ["nostr", "test"]}`))
	require.NoError(t, err)
	require.NotNil(t, resp)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.True(t, result["success"].(bool))
}

func TestTwitter_PostCreate_EmptyContent(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	_, err := svc.Handle("post.create", []byte(`{"content": ""}`))
	assert.Error(t, err)
}

func TestTwitter_FeedGet_ShowsCreatedPost(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	_, err := svc.Handle("post.create", []byte(`{"content": "visible post"}`))
	require.NoError(t, err)

	resp, err := svc.Handle("feed.get", []byte(`{"limit": 10}`))
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	items := result["items"].([]interface{})
	assert.Len(t, items, 1)
	first := items[0].(map[string]interface{})
	assert.Equal(t, "visible post", first["content"])
}

func TestTwitter_PostReply_Success(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	// Create an original post first.
	origResp, err := svc.Handle("post.create", []byte(`{"content": "original"}`))
	require.NoError(t, err)
	var origResult map[string]interface{}
	require.NoError(t, json.Unmarshal(origResp, &origResult))
	origID := origResult["eventId"].(string)

	payload, _ := json.Marshal(map[string]interface{}{
		"postId":  origID,
		"content": "this is a reply",
	})
	resp, err := svc.Handle("post.reply", payload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.True(t, result["success"].(bool))
	assert.NotEmpty(t, result["eventId"])
}

func TestTwitter_PostReply_MissingFields(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	_, err := svc.Handle("post.reply", []byte(`{"postId": "abc"}`))
	assert.Error(t, err, "should fail without content")

	_, err = svc.Handle("post.reply", []byte(`{"content": "text"}`))
	assert.Error(t, err, "should fail without postId")
}

func TestTwitter_PostRepost_Success(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	origResp, err := svc.Handle("post.create", []byte(`{"content": "original"}`))
	require.NoError(t, err)
	var origResult map[string]interface{}
	require.NoError(t, json.Unmarshal(origResp, &origResult))
	origID := origResult["eventId"].(string)

	payload, _ := json.Marshal(map[string]interface{}{"postId": origID})
	resp, err := svc.Handle("post.repost", payload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.True(t, result["success"].(bool))
}

func TestTwitter_PostRepost_MissingPostId(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	_, err := svc.Handle("post.repost", []byte(`{}`))
	assert.Error(t, err)
}

func TestTwitter_PostLike_DefaultPlus(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	origResp, err := svc.Handle("post.create", []byte(`{"content": "original"}`))
	require.NoError(t, err)
	var origResult map[string]interface{}
	require.NoError(t, json.Unmarshal(origResp, &origResult))
	origID := origResult["eventId"].(string)

	payload, _ := json.Marshal(map[string]interface{}{"postId": origID})
	resp, err := svc.Handle("post.like", payload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.True(t, result["success"].(bool))
}

func TestTwitter_PostLike_CustomReaction(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	origResp, err := svc.Handle("post.create", []byte(`{"content": "original"}`))
	require.NoError(t, err)
	var origResult map[string]interface{}
	require.NoError(t, json.Unmarshal(origResp, &origResult))
	origID := origResult["eventId"].(string)

	payload, _ := json.Marshal(map[string]interface{}{"postId": origID, "content": "🤙"})
	resp, err := svc.Handle("post.like", payload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.True(t, result["success"].(bool))
}

func TestTwitter_PostLike_MissingPostId(t *testing.T) {
	db := setupDB(t)
	svc := twitter.NewService(db, nil)

	_, err := svc.Handle("post.like", []byte(`{}`))
	assert.Error(t, err)
}
