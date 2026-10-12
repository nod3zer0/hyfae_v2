package sql_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func TestNotifications_SaveIsIdempotentByID(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	n := repository.StoredNotification{
		ID: "n1", Module: "comment", Type: "post.commented",
		ForPubkey: "alice", Payload: `{"a":1}`, CreatedAt: 100,
	}
	fresh, err := store.Notifications().Save(ctx, n)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !fresh {
		t.Fatalf("first Save of a new id must report fresh")
	}
	// The same content-derived id again — the wire echo — must neither
	// error nor duplicate, and must NOT report fresh (the push gate).
	if fresh, err := store.Notifications().Save(ctx, n); err != nil {
		t.Fatalf("Save again: %v", err)
	} else if fresh {
		t.Fatalf("duplicate Save must report not-fresh")
	}

	got, err := store.Notifications().List(ctx, "alice", false, 100)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("List = %+v, want exactly one row after a duplicate save", got)
	}
}

func TestNotifications_ListNewestFirstAndScopedToRecipient(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	seed := []repository.StoredNotification{
		{ID: "old", Module: "dm", Type: "dm.message.received", ForPubkey: "alice", Payload: `{}`, CreatedAt: 100},
		{ID: "new", Module: "rating", Type: "post.rated", ForPubkey: "alice", Payload: `{}`, CreatedAt: 300},
		{ID: "mid", Module: "comment", Type: "post.commented", ForPubkey: "alice", Payload: `{}`, CreatedAt: 200},
		{ID: "bob-1", Module: "dm", Type: "dm.message.received", ForPubkey: "bob", Payload: `{}`, CreatedAt: 400},
	}
	for _, n := range seed {
		if _, err := store.Notifications().Save(ctx, n); err != nil {
			t.Fatalf("Save %s: %v", n.ID, err)
		}
	}

	got, err := store.Notifications().List(ctx, "alice", false, 100)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 3 || got[0].ID != "new" || got[1].ID != "mid" || got[2].ID != "old" {
		t.Fatalf("List(alice) = %+v, want [new mid old] newest first, bob's row excluded", got)
	}
}

func TestNotifications_UnreadOnlyFilterAndCount(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	// Save always inserts read_at NULL (a new notification is unread by
	// definition), so the read row gets there via MarkRead, never by
	// seeding ReadAt on Save.
	seed := []repository.StoredNotification{
		{ID: "read", Module: "dm", Type: "dm.message.received", ForPubkey: "alice", Payload: `{}`, CreatedAt: 100},
		{ID: "unread", Module: "rating", Type: "post.rated", ForPubkey: "alice", Payload: `{}`, CreatedAt: 200},
	}
	for _, n := range seed {
		if _, err := store.Notifications().Save(ctx, n); err != nil {
			t.Fatalf("Save %s: %v", n.ID, err)
		}
	}
	if err := store.Notifications().MarkRead(ctx, "alice", []string{"read"}); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}

	got, err := store.Notifications().List(ctx, "alice", true, 100)
	if err != nil {
		t.Fatalf("List unreadOnly: %v", err)
	}
	if len(got) != 1 || got[0].ID != "unread" {
		t.Fatalf("unreadOnly List = %+v, want only the unread row", got)
	}
	if got[0].ReadAt != 0 {
		t.Fatalf("unread row ReadAt = %d, want 0 (NULL)", got[0].ReadAt)
	}

	count, err := store.Notifications().UnreadCount(ctx, "alice")
	if err != nil {
		t.Fatalf("UnreadCount: %v", err)
	}
	if count != 1 {
		t.Fatalf("UnreadCount = %d, want 1", count)
	}
}

func TestNotifications_MarkRead(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	seed := []repository.StoredNotification{
		{ID: "n1", Module: "dm", Type: "dm.message.received", ForPubkey: "alice", Payload: `{}`, CreatedAt: 100},
		{ID: "n2", Module: "dm", Type: "dm.message.received", ForPubkey: "alice", Payload: `{}`, CreatedAt: 200},
		{ID: "bob-1", Module: "dm", Type: "dm.message.received", ForPubkey: "bob", Payload: `{}`, CreatedAt: 300},
	}
	for _, n := range seed {
		if _, err := store.Notifications().Save(ctx, n); err != nil {
			t.Fatalf("Save %s: %v", n.ID, err)
		}
	}

	// Per-id mark, scoped to the recipient: alice marking n1 must not
	// touch bob's row even if the id somehow collided.
	if err := store.Notifications().MarkRead(ctx, "alice", []string{"n1"}); err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	count, err := store.Notifications().UnreadCount(ctx, "alice")
	if err != nil {
		t.Fatalf("UnreadCount: %v", err)
	}
	if count != 1 {
		t.Fatalf("UnreadCount = %d, want 1 (only n2 left unread)", count)
	}

	// Mark-all with no ids: everything left for alice, still nothing
	// for bob.
	if err := store.Notifications().MarkRead(ctx, "alice", nil); err != nil {
		t.Fatalf("MarkRead all: %v", err)
	}
	if count, _ = store.Notifications().UnreadCount(ctx, "alice"); count != 0 {
		t.Fatalf("UnreadCount(alice) = %d, want 0 after mark-all", count)
	}
	if count, _ = store.Notifications().UnreadCount(ctx, "bob"); count != 1 {
		t.Fatalf("UnreadCount(bob) = %d, want 1 (mark-all is per-recipient)", count)
	}
}
