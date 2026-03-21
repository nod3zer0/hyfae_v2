package bazaar

import (
	"encoding/json"
	"testing"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBazaarListItems(t *testing.T) {
	svc := NewService(nil)
	resp, err := svc.Handle("items.list", []byte(`{}`))
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	items, ok := result["items"].([]interface{})
	require.True(t, ok)
	assert.NotEmpty(t, items)
}

func TestBazaarCreateItem(t *testing.T) {
	svc := NewService(nil)
	resp, err := svc.Handle("items.create", []byte(`{"title":"Wheelbarrow","type":"available"}`))
	require.NoError(t, err)

	var result map[string]interface{}
	err = json.Unmarshal(resp, &result)
	require.NoError(t, err)

	assert.Equal(t, "created", result["status"])
	assert.NotEmpty(t, result["id"])
}

func TestBazaarUnknownOperation(t *testing.T) {
	svc := NewService(nil)
	_, err := svc.Handle("unknown.op", []byte(`{}`))
	assert.Error(t, err)
}
