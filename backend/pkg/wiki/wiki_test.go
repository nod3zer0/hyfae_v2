package wiki_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/wiki"
)

func setupService(t *testing.T) (*wiki.Service, *store.DB) {
	t.Helper()
	_ = os.Chdir("../..")
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })

	// article.edit/create_wiki_from_post/wiki.endorse all sign with the active
	// user's key, so a real identity must exist.
	_, err = identity.NewService(db).Handle("generate", []byte(`{}`))
	require.NoError(t, err)

	return wiki.NewService(db, network.NewService(db)), db
}

func insertTestPost(t *testing.T, db *store.DB, eventID string) {
	t.Helper()
	ctx := context.Background()
	require.NoError(t, db.Q.InsertNode(ctx, "post-author-pub"))
	_, err := db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   eventID,
		AuthorPub: "post-author-pub",
		CreatedAt: 100,
	})
	require.NoError(t, err)
}

func TestWiki_ArticlesTrending(t *testing.T) {
	svc, _ := setupService(t)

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
	svc, _ := setupService(t)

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

func TestWiki_ArticleEdit_PublishesAndIsReadableViaGet(t *testing.T) {
	svc, _ := setupService(t)

	reqPayload := []byte(`{"articleId": "bitcoin", "title": "Bitcoin", "markdown": "# Hello"}`)
	resp, err := svc.Handle("article.edit", reqPayload)
	require.NoError(t, err)

	var editResult map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &editResult))
	assert.NotEmpty(t, editResult["eventId"])
	assert.Equal(t, "bitcoin", editResult["dTag"])

	getResp, err := svc.Handle("article.get", []byte(`{"dTag": "bitcoin"}`))
	require.NoError(t, err)

	var getResult map[string]interface{}
	require.NoError(t, json.Unmarshal(getResp, &getResult))
	primary, ok := getResult["primary"].(map[string]interface{})
	require.True(t, ok, "expected a primary revision after publishing")
	assert.Equal(t, "# Hello", primary["content"])
	assert.Equal(t, "Bitcoin", primary["title"])
}

func TestWiki_ArticleEdit_MissingFields(t *testing.T) {
	svc, _ := setupService(t)

	_, err := svc.Handle("article.edit", []byte(`{"articleId": "bitcoin"}`))
	assert.Error(t, err)
}

func TestWiki_GetWikiVersions(t *testing.T) {
	svc, _ := setupService(t)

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
	svc, _ := setupService(t)

	reqPayload := []byte(`{"authorPub": "some-author-pub", "dTag": "mushrooms", "score": 4}`)
	resp, err := svc.Handle("accept_wiki_version", reqPayload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.Equal(t, true, result["success"])
}

func TestWiki_AcceptWikiVersion_InvalidScore(t *testing.T) {
	svc, _ := setupService(t)

	_, err := svc.Handle("accept_wiki_version", []byte(`{"authorPub": "pub", "dTag": "x", "score": 9}`))
	assert.Error(t, err)
}

func TestWiki_CreateWikiFromPost(t *testing.T) {
	svc, _ := setupService(t)

	reqPayload := []byte(`{"postId": "123", "title": "Mushrooms", "markdown": "# Info"}`)
	resp, err := svc.Handle("create_wiki_from_post", reqPayload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.Equal(t, "mushrooms", result["dTag"])
	assert.NotEmpty(t, result["eventId"])
}

func TestWiki_AttachWikiContext(t *testing.T) {
	svc, db := setupService(t)
	insertTestPost(t, db, "123")

	reqPayload := []byte(`{"postId": "123", "articleId": "abc", "wotRating":  4}`)
	resp, err := svc.Handle("attach_wiki_context", reqPayload)

	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestWiki_ArticleFork(t *testing.T) {
	svc, _ := setupService(t)

	_, err := svc.Handle("article.edit", []byte(`{"articleId": "bitcoin", "markdown": "# Original"}`))
	require.NoError(t, err)

	getResp, err := svc.Handle("article.get", []byte(`{"dTag": "bitcoin"}`))
	require.NoError(t, err)
	var getResult map[string]interface{}
	require.NoError(t, json.Unmarshal(getResp, &getResult))
	primary := getResult["primary"].(map[string]interface{})

	forkPayload, err := json.Marshal(map[string]interface{}{
		"dTag":            "bitcoin",
		"markdown":        "# Forked",
		"forkOfEventId":   primary["eventId"],
		"forkOfAuthorPub": primary["authorPub"],
	})
	require.NoError(t, err)

	resp, err := svc.Handle("article.fork", forkPayload)
	require.NoError(t, err)

	var forkResult map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &forkResult))
	assert.NotEmpty(t, forkResult["eventId"])
}

func TestWiki_Endorse(t *testing.T) {
	svc, _ := setupService(t)

	_, err := svc.Handle("article.edit", []byte(`{"articleId": "bitcoin", "markdown": "# Hello"}`))
	require.NoError(t, err)

	getResp, err := svc.Handle("article.get", []byte(`{"dTag": "bitcoin"}`))
	require.NoError(t, err)
	var getResult map[string]interface{}
	require.NoError(t, json.Unmarshal(getResp, &getResult))
	primary := getResult["primary"].(map[string]interface{})

	endorsePayload, err := json.Marshal(map[string]interface{}{
		"targetEventId": primary["eventId"],
		"value":         "endorse",
		"reason":        "well researched",
	})
	require.NoError(t, err)

	resp, err := svc.Handle("wiki.endorse", endorsePayload)
	require.NoError(t, err)

	var result map[string]interface{}
	require.NoError(t, json.Unmarshal(resp, &result))
	assert.NotEmpty(t, result["eventId"])
}

func TestWiki_GetDag(t *testing.T) {
	svc, _ := setupService(t)

	_, err := svc.Handle("article.edit", []byte(`{"articleId": "bitcoin", "markdown": "# Original"}`))
	require.NoError(t, err)

	getResp, err := svc.Handle("article.get", []byte(`{"dTag": "bitcoin"}`))
	require.NoError(t, err)
	var getResult map[string]interface{}
	require.NoError(t, json.Unmarshal(getResp, &getResult))
	primary := getResult["primary"].(map[string]interface{})

	forkPayload, err := json.Marshal(map[string]interface{}{
		"dTag":            "bitcoin",
		"markdown":        "# Forked",
		"forkOfEventId":   primary["eventId"],
		"forkOfAuthorPub": primary["authorPub"],
	})
	require.NoError(t, err)
	_, err = svc.Handle("article.fork", forkPayload)
	require.NoError(t, err)

	endorsePayload, err := json.Marshal(map[string]interface{}{
		"targetEventId": primary["eventId"],
		"value":         "endorse",
	})
	require.NoError(t, err)
	_, err = svc.Handle("wiki.endorse", endorsePayload)
	require.NoError(t, err)

	dagResp, err := svc.Handle("wiki.get_dag", []byte(`{"dTag": "bitcoin"}`))
	require.NoError(t, err)

	var dagResult struct {
		Nodes []map[string]interface{} `json:"nodes"`
		Edges []map[string]interface{} `json:"edges"`
	}
	require.NoError(t, json.Unmarshal(dagResp, &dagResult))

	require.Len(t, dagResult.Nodes, 2, "expected both the original and forked revision as nodes")
	require.Len(t, dagResult.Edges, 1, "expected one fork edge")
	assert.Equal(t, "fork", dagResult.Edges[0]["kind"])
	assert.Equal(t, primary["eventId"], dagResult.Edges[0]["from"])

	var originalNode map[string]interface{}
	for _, n := range dagResult.Nodes {
		if n["eventId"] == primary["eventId"] {
			originalNode = n
		}
	}
	require.NotNil(t, originalNode, "expected the original revision to be present as a node")
	assert.EqualValues(t, 1, originalNode["endorseCount"])
	assert.EqualValues(t, 0, originalNode["debunkCount"])
}

// TestWiki_GetDag_PlainEditsGetImplicitRevisionChain verifies that two plain
// (non-fork) edits by the same author under one d-tag are connected by an implicit
// "revision" edge rather than left as isolated nodes — without this, DAG layouts
// (e.g. graphview's Sugiyama algorithm) collapse unconnected nodes on top of each
// other, making a multi-revision article look like it only has one node.
func TestWiki_GetDag_PlainEditsGetImplicitRevisionChain(t *testing.T) {
	svc, _ := setupService(t)

	_, err := svc.Handle("article.edit", []byte(`{"articleId": "bitcoin", "markdown": "# v1"}`))
	require.NoError(t, err)
	_, err = svc.Handle("article.edit", []byte(`{"articleId": "bitcoin", "markdown": "# v2"}`))
	require.NoError(t, err)
	_, err = svc.Handle("article.edit", []byte(`{"articleId": "bitcoin", "markdown": "# v3"}`))
	require.NoError(t, err)

	dagResp, err := svc.Handle("wiki.get_dag", []byte(`{"dTag": "bitcoin"}`))
	require.NoError(t, err)

	var dagResult struct {
		Nodes []map[string]interface{} `json:"nodes"`
		Edges []map[string]interface{} `json:"edges"`
	}
	require.NoError(t, json.Unmarshal(dagResp, &dagResult))

	require.Len(t, dagResult.Nodes, 3, "expected all three plain edits as nodes")
	require.Len(t, dagResult.Edges, 2, "expected two chronological revision edges chaining v1->v2->v3")
	for _, e := range dagResult.Edges {
		assert.Equal(t, "revision", e["kind"])
	}

	for _, n := range dagResult.Nodes {
		assert.NotEmpty(t, n["content"], "wiki.get_dag nodes must carry content for the diff view")
	}
}

func TestWiki_Endorse_InvalidValue(t *testing.T) {
	svc, _ := setupService(t)

	_, err := svc.Handle("wiki.endorse", []byte(`{"targetEventId": "abc", "value": "not-a-value"}`))
	assert.Error(t, err)
}

func TestWiki_UnknownOperation(t *testing.T) {
	svc, _ := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))

	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown wiki operation")
}
