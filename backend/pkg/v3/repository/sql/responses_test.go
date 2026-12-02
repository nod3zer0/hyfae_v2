package sql

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func TestResponseJournalUpsertsHandleAndClearsCompletion(t *testing.T) {
	store, err := NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, store.Close()) })
	var _ network.ResponseJournal = store
	ctx := context.Background()
	for _, query := range []string{"old", "new"} {
		note := network.WantList{Handle: "shared", Authors: []string{"author"}, Query: query}.ToNote(social.Contact{Node: social.NewNode("viewer", "")})
		require.NoError(t, store.RecordResponse(ctx, network.ResponseJournalRow{
			Handle: "shared", RelayID: "relay-a", Kind: note.Kind, Content: note.Content, AcceptedAt: 1,
		}))
	}
	rows, err := store.ListResponses(ctx)
	require.NoError(t, err)
	require.Len(t, rows, 1, "same handle at the same accepted relay is one outstanding request")
	assert.Equal(t, network.KindWantList, rows[0].Kind)
	require.NoError(t, store.ClearResponse(ctx, "shared"))
	rows, err = store.ListResponses(ctx)
	require.NoError(t, err)
	assert.Empty(t, rows)
}
