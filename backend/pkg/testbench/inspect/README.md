# Data Inspector

The `inspect` package provides tools for querying and visualizing database state during testing and debugging.

## Overview

The Inspector allows you to:
- Query the feed with WoT scores
- Retrieve trust network graphs
- Inspect user profiles with statistics
- Export data to JSON format
- Format data as ASCII tables for terminal display

## Usage

### Creating an Inspector

```go
import (
    "nod3zer0/hyfae-v2/backend/pkg/store"
    "nod3zer0/hyfae-v2/backend/pkg/twitter"
    "nod3zer0/hyfae-v2/backend/pkg/network"
    "nod3zer0/hyfae-v2/backend/pkg/testbench/inspect"
)

// Initialize database and services
db, err := store.Open("test.db")
if err != nil {
    panic(err)
}
defer db.Close()

networkSvc := network.NewService(db)
twitterSvc := twitter.NewService(db, networkSvc)

// Create inspector
inspector := inspect.NewInspector(db, twitterSvc, networkSvc)
```

### Inspecting Feed Data

```go
// Get the latest 20 posts
items, err := inspector.GetFeed("user_pubkey", 20)
if err != nil {
    panic(err)
}

// Print as formatted table
fmt.Println(inspect.FormatFeedTable(items))
```

Output:
```
╔═══════════════════════════════════════════════════════════════════════════════╗
║                                    FEED                                       ║
╠═════════════╦═══════════════════════════════════════════════╦════════╦════════╣
║   Author    ║                   Content                     ║  WoT   ║  Time  ║
╠═════════════╬═══════════════════════════════════════════════╬════════╬════════╣
║ Alice       ║ This is a test post about Nostr development   ║    4.5 ║  21:54 ║
║ Bob         ║ Another post with some interesting content... ║    3.2 ║  20:54 ║
╚═════════════╩═══════════════════════════════════════════════╩════════╩════════╝
```

### Inspecting Trust Graph

```go
// Get trust graph with depth 2
graph, err := inspector.GetTrustGraph("user_pubkey", 2)
if err != nil {
    panic(err)
}

// Print formatted graph
fmt.Println(inspect.FormatTrustGraph(graph))
```

Output:
```
Trust Network Graph:

Nodes:
  [pubkey1a] Alice (self)
  [pubkey2d] Bob (friend)
  [pubkey3g] Charlie (extended)

Edges:
  Alice → Bob (trust: 4.0 on tech)
  Alice → Charlie (trust: 3.0 on general)
```

### Inspecting User Profile

```go
// Get user profile with statistics
profile, err := inspector.GetUserProfile("user_pubkey")
if err != nil {
    panic(err)
}

fmt.Printf("User: %s\n", profile.Nickname)
fmt.Printf("Friends: %d\n", profile.FriendCount)
fmt.Printf("Posts: %d\n", profile.PostCount)
fmt.Printf("Trust Scores:\n")
for tag, score := range profile.TrustScores {
    fmt.Printf("  %s: %.1f\n", tag, score)
}
```

### Exporting to JSON

```go
// Export feed to JSON
items, _ := inspector.GetFeed("user_pubkey", 20)
jsonData, err := inspector.ExportToJSON(items)
if err != nil {
    panic(err)
}

// Write to file or send over network
os.WriteFile("feed.json", jsonData, 0644)
```

## Data Types

### FeedItem

```go
type FeedItem struct {
    EventID   string
    Content   string
    Author    string
    AuthorPub string
    WoTScore  float64
    Timestamp time.Time
    Replies   int64
    Likes     int64
    Reposts   int64
}
```

### TrustGraph

```go
type TrustGraph struct {
    Nodes []TrustNode
    Edges []TrustEdge
}

type TrustNode struct {
    Pubkey   string
    Nickname string
    Kind     string  // "self", "friend", "extended"
}

type TrustEdge struct {
    From   string
    To     string
    Weight float64  // 0.0-1.0
    Tag    string   // trust tag (e.g., "tech", "general")
}
```

### UserProfile

```go
type UserProfile struct {
    Pubkey      string
    Nickname    string
    FriendCount int
    PostCount   int
    TrustScores map[string]float64  // tag -> score (0-5)
}
```

## Testing Integration

The inspector is designed to work seamlessly with the testbench framework:

```go
func TestScenarioWithInspection(t *testing.T) {
    // Setup testbench
    db, _ := store.Open(":memory:")
    defer db.Close()
    
    networkSvc := network.NewService(db)
    twitterSvc := twitter.NewService(db, networkSvc)
    inspector := inspect.NewInspector(db, twitterSvc, networkSvc)
    
    // Run test scenario
    // ... create users, posts, etc ...
    
    // Inspect results
    feed, err := inspector.GetFeed(userPub, 10)
    if err != nil {
        t.Fatal(err)
    }
    
    // Verify expectations
    if len(feed) == 0 {
        t.Error("Expected non-empty feed")
    }
    
    // Print for debugging
    t.Log(inspect.FormatFeedTable(feed))
}
```

## See Also

- `/pkg/testbench/engine` - Test orchestration engine
- `/pkg/testbench/users` - User management for tests
- `/pkg/testbench/actions` - Common test actions
- `/pkg/testbench/scenarios` - Predefined test scenarios
