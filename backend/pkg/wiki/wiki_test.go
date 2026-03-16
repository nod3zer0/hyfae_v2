package wiki_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
)

func setupService(t *testing.T) *wiki.Service {
	return wiki.NewService(nil)
}

func TestWiki_ArticlesTrending(t *testing.T) {
	svc := setupService(t)

	resp, err := svc.Handle("articles.trending", []byte(`{}`))
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	items, ok := result["items"].([]interface{})
	assert.True(t, ok)
	assert.NotNil(t, items)
}

func TestWiki_ArticlesSearch(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"query": "mushroom", "limit": 40}`)
	resp, err := svc.Handle("articles.search", reqPayload)
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	items, ok := result["items"].([]interface{})
	assert.True(t, ok)
	assert.NotNil(t, items)
}

func TestWiki_ArticleEdit(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"articleId": "123", "markdown": "# Hello", "wotRating": 4}`)
	resp, err := svc.Handle("article.edit", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestWiki_GetWikiVersions(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"dTag": "123"}`)
	resp, err := svc.Handle("get_wiki_versions", reqPayload)
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	items, ok := result["items"].([]interface{})
	assert.True(t, ok)
	assert.NotNil(t, items)
}

func TestWiki_AcceptWikiVersion(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"authorPub": "npub123", "dTag": "mushrooms", "score": 4}`)
	resp, err := svc.Handle("accept_wiki_version", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestWiki_CreateWikiFromPost(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"postId": "123", "title": "Mushrooms", "markdown": "# Info"}`)
	resp, err := svc.Handle("create_wiki_from_post", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestWiki_AttachWikiContext(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"postId": "123", "articleId": "abc", "wotRating":  4}`)
	resp, err := svc.Handle("attach_wiki_context", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestWiki_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown wiki operation")
}
