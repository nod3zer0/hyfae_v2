package core_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/core"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

func setupService(t *testing.T) *core.Service {
	db, err := store.Open(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	return core.NewService(db)
}

func TestCore_GetTopicTree(t *testing.T) {
	svc := setupService(t)

	resp, err := svc.Handle("get_topic_tree", []byte(`{}`))
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	topics, ok := result["topics"].([]interface{})
	assert.True(t, ok)
	assert.NotNil(t, topics)
}

func TestCore_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown core operation")
}
