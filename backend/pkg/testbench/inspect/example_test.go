package inspect_test

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/network"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
	"nod3zer0/hyfae-v2/backend/pkg/testbench/inspect"
	"nod3zer0/hyfae-v2/backend/pkg/twitter"
)

// Example demonstrates how to use the inspector to query and visualize database state.
func Example() {
	// Setup database and services
	db, err := store.Open(":memory:")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	networkSvc := network.NewService(db)
	twitterSvc := twitter.NewService(db, networkSvc)
	inspector := inspect.NewInspector(db, twitterSvc, networkSvc)

	// Create some test data
	ctx := context.Background()
	setupTestData(ctx, db)

	// Inspect feed
	fmt.Println("=== Feed Inspection ===")
	feed, err := inspector.GetFeed("", 10)
	if err != nil {
		log.Printf("Error getting feed: %v", err)
	} else {
		fmt.Println(inspect.FormatFeedTable(feed))
	}

	// Inspect trust graph
	fmt.Println("\n=== Trust Graph ===")
	graph, err := inspector.GetTrustGraph("", 2)
	if err != nil {
		log.Printf("Error getting graph: %v", err)
	} else {
		fmt.Println(inspect.FormatTrustGraph(graph))
	}

	// Inspect user profile
	if len(feed) > 0 {
		fmt.Println("\n=== User Profile ===")
		profile, err := inspector.GetUserProfile(feed[0].AuthorPub)
		if err != nil {
			log.Printf("Error getting profile: %v", err)
		} else {
			fmt.Printf("Nickname: %s\n", profile.Nickname)
			fmt.Printf("Friends: %d\n", profile.FriendCount)
			fmt.Printf("Posts: %d\n", profile.PostCount)
			fmt.Printf("Trust Scores:\n")
			for tag, score := range profile.TrustScores {
				fmt.Printf("  %s: %.1f/5.0\n", tag, score)
			}
		}
	}

	// Export to JSON
	if len(feed) > 0 {
		jsonData, err := inspector.ExportToJSON(feed[0])
		if err != nil {
			log.Printf("Error exporting JSON: %v", err)
		} else {
			fmt.Printf("\n=== JSON Export ===\n%s\n", string(jsonData))
		}
	}
}

// Example_integration demonstrates integration with testbench scenarios.
func Example_integration() {
	// This example shows how to use the inspector in integration tests
	db, _ := store.Open(":memory:")
	defer db.Close()

	ctx := context.Background()
	networkSvc := network.NewService(db)
	twitterSvc := twitter.NewService(db, networkSvc)
	inspector := inspect.NewInspector(db, twitterSvc, networkSvc)

	// Scenario: Create users and posts
	alice := "alice_pubkey_here"
	bob := "bob_pubkey_here"

	// Insert nodes
	db.Q.InsertNode(ctx, alice)
	db.Q.InsertNode(ctx, bob)

	// Create posts
	db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   "post1",
		AuthorPub: alice,
		Content:   "Hello from Alice! #tech #nostr",
		Signature: "sig1",
		CreatedAt: 1000,
	})

	db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   "post2",
		AuthorPub: bob,
		Content:   "Bob's post about decentralization",
		Signature: "sig2",
		CreatedAt: 2000,
	})

	// Set trust evaluation
	db.Q.UpsertTrustEvaluation(ctx, dbgen.UpsertTrustEvaluationParams{
		ID:         "eval1",
		SubjectPub: alice,
		Tag:        "tech",
		Weight:     0.9,
		Source:     "manual",
	})

	// Inspect results
	fmt.Println("=== Scenario Results ===")

	// Check feed
	feed, _ := inspector.GetFeed("", 10)
	if len(feed) > 0 {
		fmt.Printf("Feed has %d posts\n", len(feed))
		fmt.Println(strings.TrimRight(fmt.Sprintf("First post by: %s", feed[0].Author), " "))
		fmt.Printf("WoT Score: %.1f\n", feed[0].WoTScore)
	}

	// Check Alice's profile
	profile, _ := inspector.GetUserProfile(alice)
	fmt.Printf("\nAlice's Profile:\n")
	fmt.Printf("  Posts: %d\n", profile.PostCount)
	fmt.Printf("  Trust Scores: %v\n", profile.TrustScores)

	// Output:
	// === Scenario Results ===
	// Feed has 2 posts
	// First post by:
	// WoT Score: 2.5
	//
	// Alice's Profile:
	//   Posts: 1
	//   Trust Scores: map[tech:4.5]
}

// Example_export demonstrates various export formats.
func Example_export() {
	db, _ := store.Open(":memory:")
	defer db.Close()

	ctx := context.Background()
	setupTestData(ctx, db)

	networkSvc := network.NewService(db)
	twitterSvc := twitter.NewService(db, networkSvc)
	inspector := inspect.NewInspector(db, twitterSvc, networkSvc)

	// Export feed to JSON file
	feed, _ := inspector.GetFeed("", 10)
	jsonData, _ := inspector.ExportToJSON(feed)
	os.WriteFile("feed_export.json", jsonData, 0644)
	fmt.Println("Feed exported to feed_export.json")

	// Export user profile
	if len(feed) > 0 {
		profile, _ := inspector.GetUserProfile(feed[0].AuthorPub)
		profileJSON, _ := inspector.ExportToJSON(profile)
		os.WriteFile("profile_export.json", profileJSON, 0644)
		fmt.Println("Profile exported to profile_export.json")
	}

	// Clean up
	os.Remove("feed_export.json")
	os.Remove("profile_export.json")

	// Output:
	// Feed exported to feed_export.json
	// Profile exported to profile_export.json
}

// setupTestData creates sample data for examples
func setupTestData(ctx context.Context, db *store.DB) {
	// Insert test nodes
	db.Q.InsertNode(ctx, "alice123")
	db.Q.InsertNode(ctx, "bob456")

	// Create sample posts
	db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   "event1",
		AuthorPub: "alice123",
		Content:   "Sample post from Alice",
		Signature: "sig1",
		CreatedAt: 1000,
	})

	db.Q.InsertPost(ctx, dbgen.InsertPostParams{
		EventID:   "event2",
		AuthorPub: "bob456",
		Content:   "Sample post from Bob",
		Signature: "sig2",
		CreatedAt: 2000,
	})
}
