package users_test

import (
	"fmt"
	"log"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/users"
)

// Example demonstrates basic usage of the user manager
func Example() {
	// Create an in-memory database for testing
	db, err := store.Open(":memory:")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	// Create identity service
	identitySvc := identity.NewService(db)

	// Create user manager
	mgr := users.NewManager(db, identitySvc)

	// Create a regular user
	alice, err := mgr.CreateUser("alice", users.ArchetypeRegular)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Created user: %s (archetype: %s)\n", alice.Nickname, alice.Archetype)

	// Create a prolific user
	bob, err := mgr.CreateUser("bob", users.ArchetypeProlific)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Created user: %s (archetype: %s)\n", bob.Nickname, bob.Archetype)

	// Check active user (should be bob, the last created)
	active := mgr.ActiveUser()
	fmt.Printf("Active user: %s\n", active.Nickname)

	// Switch to alice
	if err := mgr.SwitchActiveUser("alice"); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Switched to: %s\n", mgr.ActiveUser().Nickname)

	// List all users
	allUsers := mgr.ListUsers()
	fmt.Printf("Total users: %d\n", len(allUsers))

	// Output:
	// Created user: alice (archetype: regular)
	// Created user: bob (archetype: prolific)
	// Active user: bob
	// Switched to: alice
	// Total users: 2
}

// ExampleBulkCreate demonstrates creating multiple users at once
func ExampleManager_BulkCreate() {
	db, _ := store.Open(":memory:")
	defer db.Close()

	identitySvc := identity.NewService(db)
	mgr := users.NewManager(db, identitySvc)

	// Create 5 lurker users with prefix "lurker"
	lurkers, err := mgr.BulkCreate(5, users.ArchetypeLurker, "lurker")
	if err != nil {
		log.Fatal(err)
	}

	fmt.Printf("Created %d lurker users\n", len(lurkers))
	for _, user := range lurkers {
		fmt.Printf("- %s\n", user.Nickname)
	}

	// Output:
	// Created 5 lurker users
	// - lurker1
	// - lurker2
	// - lurker3
	// - lurker4
	// - lurker5
}

// Example_archetypes demonstrates all available user archetypes
func Example_archetypes() {
	// Available archetypes for different test scenarios
	archetypes := []users.UserArchetype{
		users.ArchetypeRegular,       // Normal user behavior
		users.ArchetypeProlific,      // High posting volume
		users.ArchetypeLurker,        // Reads but rarely posts
		users.ArchetypeTrusted,       // High reputation, trusted by many
		users.ArchetypeControversial, // Divisive content, mixed reactions
		users.ArchetypeBot,           // Automated posting patterns
	}

	for _, archetype := range archetypes {
		fmt.Printf("Archetype: %s\n", archetype)
	}

	// Output:
	// Archetype: regular
	// Archetype: prolific
	// Archetype: lurker
	// Archetype: trusted
	// Archetype: controversial
	// Archetype: bot
}
