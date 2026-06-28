# Hyfae V2 Testbench Quick Start Guide

## Overview

The testbench is a CLI tool for manually testing Hyfae V2 features by creating multiple Nostr test accounts, simulating user interactions, and inspecting the resulting data.

## Building

```bash
cd backend
go build -o testbench ./cmd/testbench
```

Or use `go run`:

```bash
go run ./cmd/testbench [command]
```

## Quick Start

### 1. Initialize Testbench

```bash
# Use in-memory database (ephemeral)
testbench --db-path=:memory: init

# Or use persistent database
testbench init  # Creates testbench.db
```

### 2. Create Test Users

```bash
# Create individual users
testbench user create alice --archetype=trusted
testbench user create bob --archetype=regular
testbench user create charlie --archetype=regular

# Bulk create users
testbench user bulk-create 5 --archetype=bot --prefix=spammer

# List all users
testbench user list
```

**User Archetypes:**
- `regular` - Normal user
- `prolific` - High-frequency poster
- `lurker` - Read-only user
- `trusted` - High WoT scores
- `controversial` - Low WoT scores
- `bot` - Spam-like behavior

### 3. Execute Actions

```bash
# Create a post
testbench action post --user=alice --content="Hello #nostr!" --tags=nostr,test

# Reply to a post (you'll need the event ID from above)
testbench action reply --user=bob --post-id=<event-id> --content="Welcome!"

# Like a post
testbench action like --user=charlie --post-id=<event-id> --reaction="+"

# Evaluate trust
testbench action trust --user=alice --subject=<bob-pubkey> --tag="tech/nostr" --weight=0.9 --note="Great contributor"

# Add friend
testbench action friend --user=alice --target=<bob-pubkey>
```

### 4. Run Scenarios

```bash
# Validate scenario syntax
testbench scenario validate backend/testbench/scenarios/01-basic-engagement.yaml

# Run a scenario
testbench scenario run backend/testbench/scenarios/01-basic-engagement.yaml

# Run other scenarios
testbench scenario run backend/testbench/scenarios/02-trust-network.yaml
testbench scenario run backend/testbench/scenarios/03-spam-filtering.yaml
testbench scenario run backend/testbench/scenarios/04-complex-threads.yaml
```

## Example Workflow: Testing WoT System

```bash
# 1. Initialize
testbench --db-path=test-wot.db init

# 2. Create users
testbench user create alice --archetype=trusted
testbench user create bob --archetype=regular
testbench user create spammer --archetype=bot

# 3. Bob posts quality content
testbench action post --user=bob --content="Go concurrency is amazing! #golang #programming" --tags=golang,programming

# Save Bob's pubkey for later (from user list output)
BOB_PUBKEY="<bob's-nostr-pub>"

# 4. Alice rates Bob highly on programming
testbench action trust --user=alice --subject=$BOB_PUBKEY --tag="tech/programming" --weight=0.9 --source=manual --note="Excellent technical content"

# 5. Spammer posts spam
testbench action post --user=spammer --content="CLICK HERE FOR FREE CRYPTO!!!" --tags=spam

# Save spammer's pubkey
SPAM_PUBKEY="<spammer's-nostr-pub>"

# 6. Alice rates spammer very low
testbench action trust --user=alice --subject=$SPAM_PUBKEY --tag="spam" --weight=0.1 --source=manual --note="Obvious spam"

# 7. Inspect data (once inspect commands are implemented)
# testbench inspect feed --user=alice --limit=20
# testbench inspect trust-graph --user=alice
```

## Database Modes

### In-Memory (Ephemeral)
Perfect for quick tests and CI:
```bash
testbench --db-path=:memory: [command]
```

### Persistent Database
For building up scenarios over time:
```bash
testbench --db-path=my-scenario.db [command]
```

### Default
Uses `testbench.db` in current directory:
```bash
testbench [command]
```

## Scenario YAML Format

```yaml
name: "my-scenario"
description: "Description of what this tests"

setup:
  database: ":memory:"

users:
  - id: alice
    nickname: "Alice"
    archetype: trusted

relationships:
  - from: alice
    to: bob
    type: friend

steps:
  - name: "Alice posts"
    user: alice
    action: post
    params:
      content: "Hello #nostr!"
      tags: ["nostr"]
    save_as: alice_post
  
  - name: "Bob replies"
    user: bob
    action: reply
    params:
      post_id: "{{steps.alice_post.result.eventId}}"
      content: "Welcome!"

assertions:
  - description: "Should have 1 post"
    query: "SELECT COUNT(*) FROM post"
    expected: 1
```

## Tips

1. **Use variables in scenarios**: Reference user pubkeys with `{{users.alice.pubkey}}` and step results with `{{steps.alice_post.result.eventId}}`

2. **Trust weights**: 0.0-1.0 range (backend converts to 0-5 WoT score display)
   - 0.95 = 4.75 WoT (highly trusted)
   - 0.5 = 2.5 WoT (neutral)
   - 0.1 = 0.5 WoT (untrusted/spam)

3. **Hierarchical tags**: Use `tech/programming/golang` for specific topics, `tech/programming` for broader, `tech` for general

4. **Known limitation**: The database only supports one active user at a time. Users are stored in memory, and `SwitchActiveUser()` updates the database. This is fine for scenarios since they run sequentially.

## Available Scenarios

- **01-basic-engagement.yaml** - Simple Twitter-like interactions
- **02-trust-network.yaml** - Building trust relationships with WoT evaluations
- **03-spam-filtering.yaml** - Testing spam detection with trust scores
- **04-complex-threads.yaml** - Multi-level reply threads

## Next Steps

After running scenarios, you can:
- Inspect the database directly with `sqlite3`
- Check feed ranking by WoT scores
- Verify trust graph relationships
- Test tag hierarchy fallback
- Export data for analysis

For more details, see the main README and package documentation.
