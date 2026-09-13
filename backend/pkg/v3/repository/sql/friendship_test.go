package sql_test

import (
	"context"
	"errors"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func openTestStore(t *testing.T) *sqlstore.SQLStore {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestFriendship_GetOnAbsentPeerReturnsErrNotFound(t *testing.T) {
	store := openTestStore(t)
	_, err := store.Friendship().Get(context.Background(), "nobody")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("error = %v, want repository.ErrNotFound", err)
	}
}

func TestFriendship_UpsertThenGetRoundTrips(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	f := repository.Friendship{
		PeerPubkey: "peer1",
		Direction:  repository.FriendshipOutgoing,
		Status:     repository.FriendshipPending,
		UpdatedAt:  1000,
	}
	if err := store.Friendship().Upsert(ctx, f); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	got, err := store.Friendship().Get(ctx, "peer1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got != f {
		t.Fatalf("Get = %+v, want %+v", got, f)
	}
}

func TestFriendship_UpsertOverwritesExistingRecordForSamePeer(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Friendship().Upsert(ctx, repository.Friendship{
		PeerPubkey: "peer1",
		Direction:  repository.FriendshipOutgoing,
		Status:     repository.FriendshipPending,
		UpdatedAt:  1000,
	}); err != nil {
		t.Fatalf("Upsert (initial): %v", err)
	}

	// Peer accepts: same row updates in place, not a second row.
	if err := store.Friendship().Upsert(ctx, repository.Friendship{
		PeerPubkey: "peer1",
		Direction:  repository.FriendshipOutgoing,
		Status:     repository.FriendshipAccepted,
		UpdatedAt:  2000,
	}); err != nil {
		t.Fatalf("Upsert (update): %v", err)
	}

	got, err := store.Friendship().Get(ctx, "peer1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != repository.FriendshipAccepted || got.UpdatedAt != 2000 {
		t.Fatalf("Get = %+v, want status=accepted updatedAt=2000", got)
	}

	all, err := store.Friendship().List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(all) != 1 {
		t.Fatalf("List returned %d rows, want exactly 1 (upsert must not create a second row for the same peer)", len(all))
	}
}

func TestFriendship_ListReturnsEveryRecordMostRecentFirst(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	records := []repository.Friendship{
		{PeerPubkey: "peer-old", Direction: repository.FriendshipIncoming, Status: repository.FriendshipPending, UpdatedAt: 100},
		{PeerPubkey: "peer-new", Direction: repository.FriendshipOutgoing, Status: repository.FriendshipAccepted, UpdatedAt: 300},
		{PeerPubkey: "peer-mid", Direction: repository.FriendshipOutgoing, Status: repository.FriendshipRejected, UpdatedAt: 200},
	}
	for _, r := range records {
		if err := store.Friendship().Upsert(ctx, r); err != nil {
			t.Fatalf("Upsert(%s): %v", r.PeerPubkey, err)
		}
	}

	got, err := store.Friendship().List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("List returned %d rows, want 3", len(got))
	}
	wantOrder := []string{"peer-new", "peer-mid", "peer-old"}
	for i, want := range wantOrder {
		if got[i].PeerPubkey != want {
			t.Fatalf("List()[%d].PeerPubkey = %q, want %q (most recently updated first)", i, got[i].PeerPubkey, want)
		}
	}
}

func TestFriendship_ListByStatusFiltersCorrectly(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	seed := []repository.Friendship{
		{PeerPubkey: "a", Direction: repository.FriendshipIncoming, Status: repository.FriendshipPending, UpdatedAt: 1},
		{PeerPubkey: "b", Direction: repository.FriendshipOutgoing, Status: repository.FriendshipPending, UpdatedAt: 2},
		{PeerPubkey: "c", Direction: repository.FriendshipOutgoing, Status: repository.FriendshipAccepted, UpdatedAt: 3},
	}
	for _, r := range seed {
		if err := store.Friendship().Upsert(ctx, r); err != nil {
			t.Fatalf("Upsert(%s): %v", r.PeerPubkey, err)
		}
	}

	pending, err := store.Friendship().ListByStatus(ctx, repository.FriendshipPending)
	if err != nil {
		t.Fatalf("ListByStatus: %v", err)
	}
	if len(pending) != 2 {
		t.Fatalf("ListByStatus(pending) returned %d rows, want 2", len(pending))
	}
	for _, r := range pending {
		if r.Status != repository.FriendshipPending {
			t.Fatalf("ListByStatus(pending) returned a %s row", r.Status)
		}
	}

	accepted, err := store.Friendship().ListByStatus(ctx, repository.FriendshipAccepted)
	if err != nil {
		t.Fatalf("ListByStatus: %v", err)
	}
	if len(accepted) != 1 || accepted[0].PeerPubkey != "c" {
		t.Fatalf("ListByStatus(accepted) = %+v, want exactly peer c", accepted)
	}
}

func TestFriendship_UpsertIgnoresAStaleWriteOlderThanTheStoredRecord(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Friendship().Upsert(ctx, repository.Friendship{
		PeerPubkey: "peer1",
		Direction:  repository.FriendshipOutgoing,
		Status:     repository.FriendshipAccepted,
		UpdatedAt:  2000,
	}); err != nil {
		t.Fatalf("Upsert (current): %v", err)
	}

	// A late/replayed older event must not regress the newer accepted state.
	if err := store.Friendship().Upsert(ctx, repository.Friendship{
		PeerPubkey: "peer1",
		Direction:  repository.FriendshipOutgoing,
		Status:     repository.FriendshipPending,
		UpdatedAt:  1500,
	}); err != nil {
		t.Fatalf("Upsert (stale): %v", err)
	}

	got, err := store.Friendship().Get(ctx, "peer1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != repository.FriendshipAccepted || got.UpdatedAt != 2000 {
		t.Fatalf("Get = %+v, want the stale write to be ignored (status=accepted updatedAt=2000)", got)
	}
}

func TestFriendship_UpsertRejectsAnInvalidDirectionOrStatus(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	err := store.Friendship().Upsert(ctx, repository.Friendship{
		PeerPubkey: "peer1",
		Direction:  repository.FriendshipDirection("sideways"),
		Status:     repository.FriendshipPending,
		UpdatedAt:  1,
	})
	if err == nil {
		t.Fatal("expected Upsert to reject an invalid direction")
	}

	err = store.Friendship().Upsert(ctx, repository.Friendship{
		PeerPubkey: "peer1",
		Direction:  repository.FriendshipOutgoing,
		Status:     repository.FriendshipStatus("accpeted"),
		UpdatedAt:  1,
	})
	if err == nil {
		t.Fatal("expected Upsert to reject an invalid status")
	}
}

func TestFriendship_ListBreaksTiesOnSameUpdatedAtByPeerPubkey(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	records := []repository.Friendship{
		{PeerPubkey: "zeta", Direction: repository.FriendshipOutgoing, Status: repository.FriendshipPending, UpdatedAt: 500},
		{PeerPubkey: "alpha", Direction: repository.FriendshipOutgoing, Status: repository.FriendshipPending, UpdatedAt: 500},
		{PeerPubkey: "mid", Direction: repository.FriendshipOutgoing, Status: repository.FriendshipPending, UpdatedAt: 500},
	}
	for _, r := range records {
		if err := store.Friendship().Upsert(ctx, r); err != nil {
			t.Fatalf("Upsert(%s): %v", r.PeerPubkey, err)
		}
	}

	got, err := store.Friendship().List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	wantOrder := []string{"alpha", "mid", "zeta"}
	for i, want := range wantOrder {
		if got[i].PeerPubkey != want {
			t.Fatalf("List()[%d].PeerPubkey = %q, want %q (deterministic tiebreak on peer_pubkey)", i, got[i].PeerPubkey, want)
		}
	}
}

func TestFriendship_DeleteRemovesTheRecord(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Friendship().Upsert(ctx, repository.Friendship{
		PeerPubkey: "peer1",
		Direction:  repository.FriendshipOutgoing,
		Status:     repository.FriendshipPending,
		UpdatedAt:  1,
	}); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	if err := store.Friendship().Delete(ctx, "peer1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	_, err := store.Friendship().Get(ctx, "peer1")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Get after delete: error = %v, want repository.ErrNotFound", err)
	}
}

func TestFriendship_DeleteOnAbsentPeerIsANoOp(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	if err := store.Friendship().Delete(ctx, "nobody"); err != nil {
		t.Fatalf("Delete on absent peer: %v", err)
	}
}

func TestFriendship_UpsertParticipatesInWithTx(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	err := store.WithTx(ctx, func(tx repository.Store) error {
		return tx.Friendship().Upsert(ctx, repository.Friendship{
			PeerPubkey: "peer-in-tx",
			Direction:  repository.FriendshipIncoming,
			Status:     repository.FriendshipPending,
			UpdatedAt:  42,
		})
	})
	if err != nil {
		t.Fatalf("WithTx: %v", err)
	}

	got, err := store.Friendship().Get(ctx, "peer-in-tx")
	if err != nil {
		t.Fatalf("Get after commit: %v", err)
	}
	if got.PeerPubkey != "peer-in-tx" {
		t.Fatalf("Get = %+v", got)
	}
}

func TestFriendship_WithTxRollsBackOnError(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()
	sentinel := errors.New("boom")

	err := store.WithTx(ctx, func(tx repository.Store) error {
		if err := tx.Friendship().Upsert(ctx, repository.Friendship{
			PeerPubkey: "peer-rolled-back",
			Direction:  repository.FriendshipIncoming,
			Status:     repository.FriendshipPending,
			UpdatedAt:  1,
		}); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithTx error = %v, want sentinel", err)
	}

	_, err = store.Friendship().Get(ctx, "peer-rolled-back")
	if !errors.Is(err, repository.ErrNotFound) {
		t.Fatalf("Get after rollback: error = %v, want repository.ErrNotFound", err)
	}
}
