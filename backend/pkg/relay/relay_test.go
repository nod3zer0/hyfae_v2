package relay_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	
	"nod3zer0/hyfae-v2/backend/pkg/relay"
)

func setupService(t *testing.T) *relay.Service {
	return relay.NewService(nil)
}

func TestRelay_Bootstrap(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{}`)
	resp, err := svc.Handle("bootstrap", reqPayload)
	
	require.NoError(t, err)
	expected := []byte(`{"success":true}`)
	assert.JSONEq(t, string(expected), string(resp))
}

func TestRelay_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown relay operation")
}
