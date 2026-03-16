package network_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	
	"nod3zer0/hyfae-v2/backend/pkg/network"
)

func setupService(t *testing.T) *network.Service {
	return network.NewService(nil)
}

func TestNetwork_GraphGet(t *testing.T) {
	svc := setupService(t)

	resp, err := svc.Handle("graph.get", []byte(`{}`))
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	nodes, ok := result["nodes"].([]interface{})
	assert.True(t, ok)
	assert.NotNil(t, nodes)
	
	edges, ok := result["edges"].([]interface{})
	assert.True(t, ok)
	assert.NotNil(t, edges)
}

func TestNetwork_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown network operation")
}
