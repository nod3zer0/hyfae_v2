package network

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestBackfillResponseHaveQueuesFetchAndContentCompletesIt(t *testing.T) {
	view := NewNetworkView()
	manager := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	store := NewNoteStore(8)
	queue := NewDeliveryQueueFunc(func(Note) error { return nil })
	require.NoError(t, queue.Start())
	contact := social.Contact{Node: social.NewNode("self", "")}
	backfill := NewBackfill(manager, store, store, contact, queue)
	contentID := "content-requested"
	backfill.fetches["fetch-1"] = &fetchState{ids: []string{contentID}}

	backfill.deliverResponse(Have{Request: "want-1", IDs: []string{contentID}}.ToNote(contact))
	backfill.mu.Lock()
	_, wanted := backfill.wanted[contentID]
	backfill.mu.Unlock()
	assert.True(t, wanted, "a correlated Have adds an unheld ID to the ordinary fetch set")

	backfill.deliverResponse(Note{ID: contentID, Kind: 1, Timestamp: time.Now(), Content: "now held"})
	assert.True(t, store.Has(contentID))
	backfill.mu.Lock()
	_, outstanding := backfill.fetches["fetch-1"]
	backfill.mu.Unlock()
	assert.False(t, outstanding, "locally held content completes this fetch instead of keeping a dead listener")
	require.NoError(t, backfill.Stop())
	require.NoError(t, queue.Stop())
	manager.responses.mu.Lock()
	assert.Nil(t, manager.responses.handle, "shutdown removes the Backfill response consumer")
	manager.responses.mu.Unlock()
	manager.DisconnectAll()
}
