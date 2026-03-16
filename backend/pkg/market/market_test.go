package market_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	
	"nod3zer0/hyfae-v2/backend/pkg/market"
)

func setupService(t *testing.T) *market.Service {
	return market.NewService(nil)
}

func TestMarket_OrderComplete(t *testing.T) {
	svc := setupService(t)

	reqPayload := []byte(`{"listingId": "123", "deliveryNotes": "thanks", "wotRating": 4}`)
	resp, err := svc.Handle("order.complete", reqPayload)
	
	require.NoError(t, err)
	assert.Nil(t, resp)
}

func TestMarket_UnknownOperation(t *testing.T) {
	svc := setupService(t)
	resp, err := svc.Handle("invalid.op", []byte(`{}`))
	
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "unknown market operation")
}
