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

// TestRelay_DisablePersistsAcrossListAll (lvp-finishing ticket 02): the
// verdict is a row of its own — disabling an unpinned relay writes one,
// and a disable on a pinned relay leaves the pin intact in every other
// column.
func TestRelay_DisablePersistsAcrossListAll(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Disable a relay that was never pinned: the row must exist anyway.
	if err := store.Relay().SetDisabled(ctx, "wss://fallback.example", true); err != nil {
		t.Fatalf("SetDisabled(unpinned): %v", err)
	}
	all, err := store.Relay().ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	found := false
	for _, row := range all {
		if row.URL == "wss://fallback.example" && row.UserDisabled {
			found = true
		}
	}
	if !found {
		t.Fatalf("ListAll = %+v, want a disabled row for the unpinned relay", all)
	}

	// The disabled-only read (List) must not surface it as a pin.
	pins, err := store.Relay().List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, p := range pins {
		if p.URL == "wss://fallback.example" {
			t.Fatal("List returned a disabled, unpinned relay as a pin")
		}
	}

	// Pin a relay, then disable it: the flag flips without losing the
	// row's other columns.
	if err := store.Relay().Upsert(ctx, repository.RelayConfig{URL: "wss://mine.example"}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if err := store.Relay().SetDisabled(ctx, "wss://mine.example", true); err != nil {
		t.Fatalf("SetDisabled(pinned): %v", err)
	}
	all, err = store.Relay().ListAll(ctx)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	for _, row := range all {
		if row.URL == "wss://mine.example" && !row.UserDisabled {
			t.Fatal("disable on a pinned relay did not take")
		}
	}

	// Re-enable: the pin survives the round trip.
	if err := store.Relay().SetDisabled(ctx, "wss://mine.example", false); err != nil {
		t.Fatalf("SetDisabled(re-enable): %v", err)
	}
	pins, err = store.Relay().List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	rePinned := false
	for _, p := range pins {
		if p.URL == "wss://mine.example" {
			rePinned = true
		}
	}
	if !rePinned {
		t.Fatal("re-enabling lost the pin")
	}
}
