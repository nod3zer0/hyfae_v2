package users

import (
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/store"
)

func TestManagerCreation(t *testing.T) {
	// Create in-memory database for testing
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	// Create identity service
	identitySvc := identity.NewService(db)

	// Create user manager
	mgr := NewManager(db, identitySvc)
	if mgr == nil {
		t.Fatal("expected non-nil manager")
	}

	// Verify initial state
	if mgr.ActiveUser() != nil {
		t.Error("expected no active user initially")
	}

	if len(mgr.ListUsers()) != 0 {
		t.Error("expected empty user list initially")
	}
}

func TestCreateUser(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	identitySvc := identity.NewService(db)
	mgr := NewManager(db, identitySvc)

	// Create a test user
	user, err := mgr.CreateUser("alice", ArchetypeRegular)
	if err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	// Verify user properties
	if user.Nickname != "alice" {
		t.Errorf("expected nickname 'alice', got %s", user.Nickname)
	}

	if user.Archetype != ArchetypeRegular {
		t.Errorf("expected archetype %s, got %s", ArchetypeRegular, user.Archetype)
	}

	if user.NostrPub == "" {
		t.Error("expected non-empty NostrPub")
	}

	if user.NostrPriv == "" {
		t.Error("expected non-empty NostrPriv")
	}

	// Verify user is active
	if mgr.ActiveUser() == nil || mgr.ActiveUser().Nickname != "alice" {
		t.Error("expected alice to be the active user")
	}

	// Verify user is in the list
	users := mgr.ListUsers()
	if len(users) != 1 {
		t.Errorf("expected 1 user in list, got %d", len(users))
	}
}

func TestCreateDuplicateUser(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	identitySvc := identity.NewService(db)
	mgr := NewManager(db, identitySvc)

	// Create first user
	_, err = mgr.CreateUser("alice", ArchetypeRegular)
	if err != nil {
		t.Fatalf("failed to create first user: %v", err)
	}

	// Try to create duplicate
	_, err = mgr.CreateUser("alice", ArchetypeProlific)
	if err == nil {
		t.Error("expected error when creating duplicate user")
	}
}

func TestBulkCreate(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	identitySvc := identity.NewService(db)
	mgr := NewManager(db, identitySvc)

	// Create 3 users
	users, err := mgr.BulkCreate(3, ArchetypeLurker, "user")
	if err != nil {
		t.Fatalf("failed to bulk create users: %v", err)
	}

	if len(users) != 3 {
		t.Errorf("expected 3 users, got %d", len(users))
	}

	// Verify nicknames
	expectedNicknames := []string{"user1", "user2", "user3"}
	for i, user := range users {
		if user.Nickname != expectedNicknames[i] {
			t.Errorf("expected nickname %s, got %s", expectedNicknames[i], user.Nickname)
		}
		if user.Archetype != ArchetypeLurker {
			t.Errorf("expected archetype %s, got %s", ArchetypeLurker, user.Archetype)
		}
	}

	// Verify all users are in the list
	allUsers := mgr.ListUsers()
	if len(allUsers) != 3 {
		t.Errorf("expected 3 users in list, got %d", len(allUsers))
	}
}

func TestGetUser(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	identitySvc := identity.NewService(db)
	mgr := NewManager(db, identitySvc)

	// Create a user
	_, err = mgr.CreateUser("bob", ArchetypeTrusted)
	if err != nil {
		t.Fatalf("failed to create user: %v", err)
	}

	// Get the user
	user, err := mgr.GetUser("bob")
	if err != nil {
		t.Fatalf("failed to get user: %v", err)
	}

	if user.Nickname != "bob" {
		t.Errorf("expected nickname 'bob', got %s", user.Nickname)
	}

	// Try to get non-existent user
	_, err = mgr.GetUser("nonexistent")
	if err == nil {
		t.Error("expected error when getting non-existent user")
	}
}

func TestSwitchActiveUser(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	identitySvc := identity.NewService(db)
	mgr := NewManager(db, identitySvc)

	// Create two users
	alice, err := mgr.CreateUser("alice", ArchetypeRegular)
	if err != nil {
		t.Fatalf("failed to create alice: %v", err)
	}

	_, err = mgr.CreateUser("bob", ArchetypeProlific)
	if err != nil {
		t.Fatalf("failed to create bob: %v", err)
	}

	// Bob should be active (last created)
	if mgr.ActiveUser().Nickname != "bob" {
		t.Error("expected bob to be active")
	}

	// Switch to alice
	err = mgr.SwitchActiveUser("alice")
	if err != nil {
		t.Fatalf("failed to switch to alice: %v", err)
	}

	if mgr.ActiveUser().Nickname != "alice" {
		t.Error("expected alice to be active after switch")
	}

	// Verify alice's details match
	activeUser := mgr.ActiveUser()
	if activeUser.NostrPub != alice.NostrPub {
		t.Error("active user NostrPub doesn't match alice")
	}
}

func TestDeleteUser(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	identitySvc := identity.NewService(db)
	mgr := NewManager(db, identitySvc)

	// Create two users
	_, err = mgr.CreateUser("alice", ArchetypeRegular)
	if err != nil {
		t.Fatalf("failed to create alice: %v", err)
	}

	_, err = mgr.CreateUser("bob", ArchetypeProlific)
	if err != nil {
		t.Fatalf("failed to create bob: %v", err)
	}

	// Delete alice
	err = mgr.DeleteUser("alice")
	if err != nil {
		t.Fatalf("failed to delete alice: %v", err)
	}

	// Verify alice is gone
	_, err = mgr.GetUser("alice")
	if err == nil {
		t.Error("expected error when getting deleted user")
	}

	// Verify bob is still there
	_, err = mgr.GetUser("bob")
	if err != nil {
		t.Error("expected bob to still exist")
	}

	// Verify user count
	users := mgr.ListUsers()
	if len(users) != 1 {
		t.Errorf("expected 1 user after deletion, got %d", len(users))
	}
}

func TestDeleteActiveUser(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	identitySvc := identity.NewService(db)
	mgr := NewManager(db, identitySvc)

	// Create a user (will be active)
	_, err = mgr.CreateUser("alice", ArchetypeRegular)
	if err != nil {
		t.Fatalf("failed to create alice: %v", err)
	}

	// Delete the active user
	err = mgr.DeleteUser("alice")
	if err != nil {
		t.Fatalf("failed to delete active user: %v", err)
	}

	// Verify active user is cleared
	if mgr.ActiveUser() != nil {
		t.Error("expected no active user after deleting active user")
	}
}

func TestUserArchetypes(t *testing.T) {
	db, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("failed to open database: %v", err)
	}
	defer db.Close()

	identitySvc := identity.NewService(db)
	mgr := NewManager(db, identitySvc)

	// Test all archetypes
	archetypes := []UserArchetype{
		ArchetypeRegular,
		ArchetypeProlific,
		ArchetypeLurker,
		ArchetypeTrusted,
		ArchetypeControversial,
		ArchetypeBot,
	}

	for i, archetype := range archetypes {
		nickname := string(archetype)
		user, err := mgr.CreateUser(nickname, archetype)
		if err != nil {
			t.Fatalf("failed to create user with archetype %s: %v", archetype, err)
		}

		if user.Archetype != archetype {
			t.Errorf("expected archetype %s, got %s", archetype, user.Archetype)
		}
		_ = i // avoid unused variable error
	}

	// Verify all users were created
	users := mgr.ListUsers()
	if len(users) != len(archetypes) {
		t.Errorf("expected %d users, got %d", len(archetypes), len(users))
	}
}
