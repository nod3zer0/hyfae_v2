# Testbench Known Issues & Fixes

## Issue 1: Users Don't Persist Between CLI Invocations

### Problem
Users are stored in memory (`users.Manager.users` map) but lost when the CLI exits:

```bash
testbench user create alice --archetype=trusted  # Works
testbench user list                              # Shows "No users created yet"
```

### Root Cause
Each CLI invocation creates a new `engine.Engine` → new `users.Manager` → empty `users` map.

### Why This Happens
The backend database has a **single-user constraint** - only ONE row in the `user` table (the active user). The testbench works around this by storing additional users in memory.

### Current Workarounds

**Option 1: Use TUI (single session)**
```bash
# TUI keeps one engine instance alive
testbench tui
# Users persist within the TUI session
```

**Option 2: Use Scenarios (all users created in one invocation)**
```yaml
# All users created in single execution
users:
  - id: alice
    nickname: "Alice"
    archetype: trusted
  - id: bob
    nickname: "Bob"
    archetype: regular
```
```bash
testbench scenario run my-scenario.yaml
# All users created and used within single execution
```

**Option 3: Use Persistent Database + Same Session**
```bash
# Keep terminal open, run multiple commands in same shell
testbench --db-path=test.db user create alice --archetype=trusted
testbench --db-path=test.db user create bob --archetype=regular
testbench --db-path=test.db user list  # Still won't work - new process!
```

### Proper Fix (Not Implemented)

Store users in the database using the `config` table:

```go
// In users.Manager.CreateUser()
func (m *Manager) CreateUser(nickname string, archetype UserArchetype) (*TestUser, error) {
    // ... existing code ...
    
    // NEW: Persist to database
    userJSON, _ := json.Marshal(testUser)
    m.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
        Key:   "testbench_user_" + nickname,
        Value: string(userJSON),
    })
    
    // ... rest of code ...
}

// In users.NewManager()
func NewManager(db *store.DB, identitySvc *identity.Service) *Manager {
    mgr := &Manager{
        db:          db,
        identitySvc: identitySvc,
        users:       make(map[string]*TestUser),
    }
    
    // NEW: Load from database
    mgr.loadUsersFromDB()
    
    return mgr
}

func (m *Manager) loadUsersFromDB() {
    // Query all config keys starting with "testbench_user_"
    // Unmarshal and populate m.users map
}
```

This would require:
1. Adding SQL queries to get config keys by prefix
2. Serializing/deserializing TestUser to/from JSON
3. Handling conflicts when active user changes

**Estimated effort**: ~2 hours

---

## Issue 2: No Real Nostr Relay

### Problem
The testbench does **NOT connect to any Nostr relays** - it's completely offline.

### What Actually Happens

When you create posts/likes/trust evaluations, they are:
- ✅ Stored in **local SQLite database**
- ✅ Signed with **real Nostr keypairs**
- ✅ Use **real NIP-01/NIP-10/NIP-25 formats**
- ❌ **NOT published to any relays**
- ❌ **NOT broadcasted to the network**

### Evidence

```bash
# When you run scenarios, you see:
2026/06/28 14:56:00 [network] WARNING: GlobalPool is nil, cannot publish contact list event
```

This is because:

```go
// backend/pkg/testbench/engine/engine.go
func NewEngine(dbPath string) (*Engine, error) {
    // ...
    // NOTE: relay.InitPool() is NEVER called
    // NOTE: relay.StartupSync() is NEVER called
    
    // Only creates relay service (for database queries)
    relaySvc := relay.NewService(db)
    
    // GlobalPool remains nil → no publishing
}
```

Compare with production FFI engine:

```go
// backend/cmd/hyfae_ffi/engine.go
func InitEngine(configJSON string) error {
    // ...
    relay.InitPool(globalCtx)           // ← Creates relay pool
    relay.StartupSync(globalCtx, db)    // ← Connects to relays
    // Events get published to actual relays
}
```

### Why It's Offline

**By design** - the testbench is a **local testing tool**, not a Nostr client:

✅ **Advantages**:
- Fast (no network I/O)
- Reliable (no relay downtime)
- Isolated (doesn't spam real network)
- Offline-friendly (works without internet)
- Deterministic (same results every run)

❌ **Limitations**:
- Can't test relay interactions
- Can't test event syncing
- Can't test relay selection
- Can't test network propagation

### What You CAN Test

Even without relays, you can test:
- ✅ Event creation (posts, replies, likes)
- ✅ Nostr event signing
- ✅ WoT scoring algorithms
- ✅ Trust evaluation storage
- ✅ Friend relationships
- ✅ Feed ranking
- ✅ Thread parsing (NIP-10)
- ✅ Encrypted DMs (NIP-04)

### What You CANNOT Test

Without relay connections:
- ❌ Relay connectivity
- ❌ Event publishing
- ❌ Event syncing from network
- ❌ Relay failover
- ❌ REQ/EOSE flow
- ❌ Subscription filters

### If You Need Real Relay Testing

**Option 1: Use the actual Hyfae app**
The Flutter frontend with FFI backend connects to real relays.

**Option 2: Add relay support to testbench (future enhancement)**

Would require:
```go
// In engine.NewEngine()
func NewEngine(dbPath string, connectRelays bool) (*Engine, error) {
    // ... existing code ...
    
    if connectRelays {
        // Initialize relay pool
        relay.InitPool(eng.ctx)
        
        // Add default relays
        defaultRelays := []string{
            "wss://relay.damus.io",
            "wss://nos.lol",
            "wss://relay.nostr.band",
        }
        for _, url := range defaultRelays {
            db.Q.InsertRelay(ctx, dbgen.InsertRelayParams{
                URL:      url,
                IsCustom: false,
            })
        }
        
        // Start relay sync
        relay.StartupSync(eng.ctx, db)
    }
}
```

Then:
```bash
testbench --connect-relays user create alice
testbench --connect-relays action post --user=alice --content="Hello real Nostr!"
# Would actually publish to relays!
```

**Estimated effort**: ~4 hours (including testing)

---

## Recommended Usage Pattern

Given these limitations, here's the **best practice**:

### For Quick Tests
```bash
# Use TUI - keeps users in memory for the session
testbench --db-path=test.db tui
# Create users, view feeds, switch users - all in one session
```

### For Reproducible Tests
```yaml
# Use scenarios - users created and used in single execution
# testbench/scenarios/my-test.yaml
name: "my-test"
users:
  - id: alice
    nickname: "Alice"
    archetype: trusted
  - id: bob
    nickname: "Bob"
    archetype: regular
steps:
  - user: alice
    action: post
    params:
      content: "Test post"
  # ... more steps ...
```
```bash
testbench scenario run testbench/scenarios/my-test.yaml
```

### For Manual Exploration
```bash
# Terminal 1: TUI (keep open)
testbench --db-path=explore.db tui

# Terminal 2: CLI (same database)
testbench --db-path=explore.db scenario run scenarios/01-basic-engagement.yaml

# Terminal 1: Press 'f' to see the posts created by scenario
```

---

## Summary

| Issue | Status | Workaround | Proper Fix |
|-------|--------|------------|------------|
| Users don't persist | Known limitation | Use TUI or scenarios | Persist to config table (~2h) |
| No relay connections | By design | Offline testing only | Add --connect-relays flag (~4h) |

Both issues are **working as designed** for the current scope (offline, manual testing tool). Proper fixes are straightforward but weren't in the original requirements.
