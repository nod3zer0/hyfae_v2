package sql_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func newRelayStore(t *testing.T) repository.RelayRepository {
	t.Helper()
	s, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s.Relay()
}

func TestRelayRepo_UpsertAndList(t *testing.T) {
	r := newRelayStore(t)
	ctx := context.Background()

	require.NoError(t, r.Upsert(ctx, repository.RelayConfig{
		URL:       "wss://a.example",
		RelayType: network.RelayInbox,
	}))
	require.NoError(t, r.Upsert(ctx, repository.RelayConfig{
		URL:       "wss://b.example",
		RelayType: network.RelayOutbox,
	}))

	got, err := r.List(ctx)
	require.NoError(t, err)
	assert.Len(t, got, 2)
	assert.Equal(t, "wss://a.example", got[0].URL)
	assert.Equal(t, network.RelayInbox, got[0].RelayType)
	assert.Equal(t, "wss://b.example", got[1].URL)
}

func TestRelayRepo_UpsertIsIdempotentPerURL(t *testing.T) {
	r := newRelayStore(t)
	ctx := context.Background()

	require.NoError(t, r.Upsert(ctx, repository.RelayConfig{
		URL:       "wss://a.example",
		RelayType: network.RelayUnknown,
	}))
	// Same URL, new type: one row, updated type — set_type is an upsert.
	require.NoError(t, r.Upsert(ctx, repository.RelayConfig{
		URL:       "wss://a.example",
		RelayType: network.RelayInbox,
	}))

	got, err := r.List(ctx)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, network.RelayInbox, got[0].RelayType)
}

func TestRelayRepo_Delete(t *testing.T) {
	r := newRelayStore(t)
	ctx := context.Background()

	require.NoError(t, r.Upsert(ctx, repository.RelayConfig{
		URL:       "wss://a.example",
		RelayType: network.RelayInbox,
	}))
	require.NoError(t, r.Delete(ctx, "wss://a.example"))

	got, err := r.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, got)

	// Deleting an absent relay is a successful removal, not an error.
	require.NoError(t, r.Delete(ctx, "wss://never-was"))
}
