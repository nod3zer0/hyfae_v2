package network

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRelayLeaseOverlappingOwnersShareOnePhysicalRelay(t *testing.T) {
	book := newRelayLeaseBook()
	home, err := book.acquire(RoleHome, "shared", leaseHold, 0, 0)
	require.NoError(t, err)
	attention, err := book.acquire(RoleAttention, "shared", leaseSubscription, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, len(book.active), "roles must not create duplicate physical slots")
	assert.True(t, book.protected("shared"))
	attention.Release()
	assert.True(t, book.protected("shared"), "Home survives attention teardown")
	home.Release()
	assert.False(t, book.protected("shared"), "final lease release permits idle close")
}

func TestRelayLeaseCountsRequestedNIP11Subscriptions(t *testing.T) {
	book := newRelayLeaseBook()
	first, err := book.acquire(RoleAttention, "capped", leaseSubscription, 1, 0)
	require.NoError(t, err)
	_, err = book.acquire(RoleMaintenance, "capped", leaseQuery, 1, 0)
	var capacity *RelayCapacityError
	require.ErrorAs(t, err, &capacity, "requested and live REQs share the relay's cap")
	first.Release()
	other, err := book.acquire(RoleMaintenance, "capped", leaseQuery, 1, 0)
	require.NoError(t, err)
	other.Release()
}

func TestInFlightMaintenanceQueryCannotBePreempted(t *testing.T) {
	book := newRelayLeaseBook()
	book.setCeiling(1)
	work, err := book.acquire(RoleMaintenance, "old-source", leaseQuery, 0, 0)
	require.NoError(t, err)
	defer work.Release()
	_, err = book.acquire(RoleAttention, "screen-source", leaseQuery, 0, 0)
	assert.Error(t, err, "foreground demand cannot disconnect an in-flight background query")
}

func TestIdleMaintenanceYieldsWithoutCancellingHigherRoles(t *testing.T) {
	book := newRelayLeaseBook()
	book.setCeiling(1)
	background, err := book.acquire(RoleMaintenance, "idle", leaseSubscription, 0, 0)
	require.NoError(t, err)
	cancelled := 0
	book.setCancel(background.handle, func() { cancelled++; background.Release() })
	foreground, err := book.acquire(RoleAttention, "screen", leaseSubscription, 0, 0)
	require.NoError(t, err)
	defer foreground.Release()
	assert.Equal(t, 1, cancelled)
	shared, err := book.acquire(RoleHome, "screen", leaseHold, 0, 0)
	require.NoError(t, err)
	assert.Equal(t, 2, len(book.active["screen"].handles), "Home and Attention retain independent leases on one survivor")
	shared.Release()
	assert.Equal(t, 1, len(book.active["screen"].handles), "release removes only the Home owner")
}

func TestRelayCapacityAdaptsOnlyToSustainedPressure(t *testing.T) {
	book := newRelayLeaseBook()
	book.setCeiling(8)
	now := time.Unix(1000, 0)
	book.now = func() time.Time { return now }
	pressure := errors.New("dial: too many open files")
	for range 3 {
		now = now.Add(11 * time.Second)
		book.recordOutcome(pressure)
	}
	assert.Equal(t, 6, book.limit)
	book.recordOutcome(nil)
	assert.Equal(t, 6, book.limit, "one success must not restore dynamic capacity")
	now = now.Add(6 * time.Minute)
	for range leaseRecoverySuccesses - 1 {
		book.recordOutcome(nil)
	}
	assert.Equal(t, 7, book.limit, "eight quiet results restore exactly one bounded step")
}

func TestIncidentalDialDoesNotPromoteTemporaryRoute(t *testing.T) {
	view := NewNetworkView()
	manager := NewConnectionManager(NewRendezvous(view, "self", nil), view)
	failover := NewFailover(manager, view, "self")
	view.SetTemporary("incidental", true)
	for range 3 {
		failover.NoteDialTopology("incidental", nil, false)
	}
	assert.False(t, failover.IsStableAutomatic("incidental"), "maintenance/display success must not alter advertised home topology")
}
