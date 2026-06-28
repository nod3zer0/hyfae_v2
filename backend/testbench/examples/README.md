# Testbench Examples

The testbench provides a full-stack testing environment for the Hyfae backend services. It allows you to create realistic scenarios, generate synthetic users and content, and verify system behavior.

## Quick Start

```go
package main

import (
    "log"
    "nod3zer0/hyfae-v2/backend/pkg/testbench/engine"
)

func main() {
    // Create an in-memory engine for quick testing
    eng, err := engine.NewEngine(":memory:")
    if err != nil {
        log.Fatal(err)
    }
    defer eng.Close()

    // Engine is now ready - all services are initialized
    // Access services via eng.TwitterService(), eng.ChatService(), etc.
}
```

## Engine Creation

### In-Memory Database
Best for ephemeral tests and rapid iteration:
```go
eng, err := engine.NewEngine(":memory:")
```

### Persistent Database
Use a file path to preserve state between runs:
```go
eng, err := engine.NewEngine("./testdata/scenario.db")
```

## Available Services

The engine provides access to all backend services:

- **IdentityService**: Account generation and management
- **TwitterService**: Twitter integration and WoT scoring
- **NetworkService**: Network analysis and social graphs
- **ChatService**: Chat and messaging functionality
- **RelayService**: Relay connection management
- **DB**: Direct database access for custom queries

## Example Usage

```go
// Access a service
identitySvc := eng.IdentityService()

// Use the service with the engine's context
ctx := eng.Context()

// Direct database access when needed
db := eng.DB()
```

## Next Steps

- See `backend/testbench/scenarios/` for complete scenario examples
- See `backend/testbench/fixtures/` for pre-built test data
- See `backend/pkg/testbench/users/` for user generation utilities
- See `backend/pkg/testbench/actions/` for user action simulation
- See `backend/pkg/testbench/scenarios/` for scenario builders
- See `backend/pkg/testbench/inspect/` for state inspection tools
- See `backend/pkg/testbench/content/` for content generation

## Architecture

The testbench engine mirrors the production FFI engine but is designed for testing:

1. **Service Initialization**: Services are initialized in dependency order (network first, then twitter, etc.)
2. **No UI Events**: The chat service uses a no-op emitter since we don't need UI updates
3. **Flexible Persistence**: Choose between in-memory (fast, ephemeral) or file-based (persistent) storage
4. **Full Access**: All services and the database are directly accessible for testing and inspection

## Design Principles

- **Realistic**: Uses the same services as production
- **Isolated**: Each engine instance is independent
- **Flexible**: Supports both scripted scenarios and interactive exploration
- **Observable**: Direct access to all state for verification and debugging

## Known Limitations

### Single User Database Constraint

The backend database design currently supports only one active user at a time. The `user` table is designed as a singleton (queries use `LIMIT 1`), which creates the following constraints for the testbench:

**Impact on User Manager:**
- Multiple test users can be created and stored in memory
- User details (nickname, keys, archetype) are tracked for all created users
- Only ONE user can be active in the database at any given time
- To switch between users, use `manager.SwitchActiveUser(nickname)` which updates the database

**Workarounds:**
1. **Sequential Testing**: Create multiple users, but test them one at a time by switching the active user
2. **Multiple Databases**: Create separate engine instances with different database files for true parallel user testing
3. **Future Enhancement**: Modify the backend to support multi-user databases (requires schema and service changes)

**Example:**
```go
// Create multiple users
alice, _ := userMgr.CreateUser("alice", users.ArchetypeRegular)
bob, _ := userMgr.CreateUser("bob", users.ArchetypeProlific)

// At this point, the last created user (bob) is active in the database
// To test as alice, switch the active user:
userMgr.SwitchActiveUser("alice")

// Now alice is the active user in the database
// Any operations will be performed as alice
```

This limitation does not affect the ability to create realistic test scenarios, but requires awareness when designing multi-user interaction tests.
