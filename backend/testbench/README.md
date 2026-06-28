# Hyfae V2 Testbench

A comprehensive CLI and TUI tool for manually testing Hyfae V2 features by creating multiple Nostr test accounts, simulating user interactions, and inspecting data.

## Quick Start

### Build

```bash
cd backend
go build -o testbench ./cmd/testbench
```

### Basic Usage

```bash
# Initialize
testbench init

# Create users
testbench user create alice --archetype=trusted
testbench user create bob --archetype=regular

# Create a post
testbench action post --user=alice --content="Hello #nostr!" --tags=nostr

# Run a scenario
testbench scenario run testbench/scenarios/01-basic-engagement.yaml

# Launch interactive TUI
testbench tui
```

## Features

### ✅ Multiple Test Accounts
Create and manage multiple Nostr identities with different archetypes:
- **regular**: Normal user behavior
- **prolific**: High-frequency posting
- **lurker**: Read-only user
- **trusted**: High WoT scores (quality content)
- **controversial**: Low WoT scores
- **bot**: Automated spam-like behavior

### ✅ User Actions
Execute realistic interactions:
- Create posts with hashtags
- Reply to posts (with proper NIP-10 threading)
- Like/react to posts
- Evaluate trust (manual WoT scoring)
- Add friends (NIP-02 contact lists)

### ✅ Scenario Automation
Run complex multi-user test flows from YAML:
- Variable substitution (`{{users.alice.npub}}`, `{{steps.post1.result.eventId}}`)
- Relationship setup (automatic friend adding)
- Step-by-step execution with logging
- Assertion validation (SQL queries)

### ✅ Data Inspection
Query and visualize:
- User feeds with WoT scores
- Trust network graphs
- User profiles with statistics
- JSON export for external analysis

### ✅ Interactive TUI
Terminal UI for browsing:
- User management (switch active user)
- Feed viewing with WoT scores
- Quick action reference
- Real-time data refresh

## Commands

### User Management

```bash
# Create a single user
testbench user create <nickname> [--archetype=regular]

# Create multiple users
testbench user bulk-create <count> [--archetype=bot] [--prefix=user]

# List users
testbench user list
```

### Actions

```bash
# Create a post
testbench action post --user=<nickname> --content="..." [--tags=tag1,tag2]

# Reply to a post
testbench action reply --user=<nickname> --post-id=<id> --content="..."

# Like a post
testbench action like --user=<nickname> --post-id=<id> [--reaction=+]

# Evaluate trust
testbench action trust --user=<nickname> --subject=<npub> --tag=<tag> --weight=<0-1> [--source=manual] [--note="..."]

# Add friend
testbench action friend --user=<nickname> --target=<npub>
```

### Scenarios

```bash
# Validate scenario syntax
testbench scenario validate <path-to-yaml>

# Run scenario
testbench scenario run <path-to-yaml>
```

### Inspection

```bash
# View feed
testbench inspect feed --user=<nickname> [--limit=20] [--format=table|json]

# View trust graph
testbench inspect trust-graph --user=<nickname> [--depth=2] [--format=text|json]

# View user profile
testbench inspect user --nickname=<nickname>

# Export data
testbench inspect export [--type=users|feed|graph] [--user=<nickname>] [--output=file.json]
```

### TUI

```bash
# Launch interactive terminal UI
testbench tui
```

## Example Scenarios

Four pre-built scenarios are available in `testbench/scenarios/`:

### 01-basic-engagement.yaml
Simple Twitter-like interactions:
- 3 users (Alice, Bob, Charlie)
- Posts, replies, likes
- Friend relationships
- **Tests**: Basic engagement, reply threading

### 02-trust-network.yaml
Web of Trust system:
- 5 users with varying trust levels
- Tag-based trust evaluations (tech/programming, tech, general)
- Hierarchical tag testing
- **Tests**: Trust scoring, tag hierarchy fallback

### 03-spam-filtering.yaml
Spam detection with WoT:
- 3 trusted users + 3 spam bots
- Quality vs spam content
- Trust-based filtering
- **Tests**: Low WoT scores for spam, high for quality

### 04-complex-threads.yaml
Multi-level reply threads:
- 5 users in discussion
- Nested replies (Level 1 & Level 2)
- Multiple likes per post
- **Tests**: Threading, engagement aggregation

## Database Modes

### In-Memory (Ephemeral)
Perfect for quick tests:
```bash
testbench --db-path=:memory: [command]
```

### Persistent Database
For building scenarios over time:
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
name: "scenario-name"
description: "What this tests"

setup:
  database: ":memory:"  # or path

users:
  - id: alice           # Internal ID for referencing
    nickname: "Alice"   # Display name
    archetype: trusted  # Behavioral archetype

relationships:
  - from: alice
    to: bob
    type: friend

steps:
  - name: "Alice posts"
    user: alice         # User ID from above
    action: post
    params:
      content: "Hello #nostr!"
      tags: ["nostr"]
    save_as: alice_post  # Save for later reference
  
  - name: "Bob replies"
    user: bob
    action: reply
    params:
      post_id: "{{steps.alice_post.result.eventId}}"  # Variable substitution
      content: "Welcome!"

assertions:
  - description: "Should have 1 post"
    query: "SELECT COUNT(*) FROM post"
    expected: 1
```

### Variable Substitution

- `{{users.<id>.npub}}` - User's npub (for trust/friend actions)
- `{{users.<id>.hex}}` - User's hex pubkey
- `{{steps.<name>.result.eventId}}` - Post/reply event ID from previous step

### Supported Actions

- `post` - Create post (params: content, tags)
- `reply` - Reply to post (params: post_id, content)
- `like` - Like post (params: post_id, reaction)
- `trust_evaluate` - Set trust (params: subject, tag, weight, source, note)

## Trust System Testing

### Trust Weights

Range: 0.0 - 1.0 (converted to 0-5 WoT score for display)
- **0.95** → 4.75 WoT (highly trusted)
- **0.5** → 2.5 WoT (neutral)
- **0.1** → 0.5 WoT (untrusted/spam)

### Hierarchical Tags

Tags support hierarchy with automatic fallback:
- `tech/programming/golang` → `tech/programming` → `tech` → default (0.5)

Example:
```bash
# Alice rates Bob highly on Go specifically
testbench action trust --user=alice --subject=<bob-npub> --tag="tech/programming/golang" --weight=0.95

# Bob posts about programming (not Go specifically)
# Score falls back to parent tag if golang tag not set
```

### Trust Sources

- **manual**: User-initiated trust evaluation (you set it)
- **compass**: Auto-inferred from behavior (not implemented in testbench)

## Workflow Examples

### Example 1: Quick Smoke Test

```bash
testbench --db-path=:memory: init
testbench --db-path=:memory: user create alice
testbench --db-path=:memory: action post --user=alice --content="Test"
testbench --db-path=:memory: inspect feed --user=alice
```

### Example 2: WoT Testing

```bash
# Initialize
testbench --db-path=wot-test.db init

# Create users
testbench user create alice --archetype=trusted
testbench user create bob --archetype=regular
testbench user create spammer --archetype=bot

# Bob posts quality content
testbench action post --user=bob --content="Great insight about #nostr" --tags=nostr

# Alice rates Bob highly
testbench action trust --user=alice --subject=<bob-npub> --tag="tech/nostr" --weight=0.9

# Spammer posts spam
testbench action post --user=spammer --content="CLICK HERE!!!" --tags=spam

# Alice rates spammer low
testbench action trust --user=alice --subject=<spammer-npub> --tag="spam" --weight=0.1

# View Alice's feed (Bob's post should rank higher)
testbench inspect feed --user=alice --limit=10
```

### Example 3: Scenario-Based Testing

```bash
# Run pre-built scenario
testbench scenario run testbench/scenarios/02-trust-network.yaml

# Inspect results
testbench inspect trust-graph --user=alice --depth=3
testbench inspect export --type=graph --user=alice --output=trust-graph.json

# Visualize in TUI
testbench tui
# Press 'u' → select Alice → press 'f' to view feed
```

### Example 4: Multi-Terminal Interactive Testing

Terminal 1 (TUI):
```bash
testbench --db-path=live.db tui
```

Terminal 2 (CLI):
```bash
# Create content
testbench --db-path=live.db user create alice --archetype=trusted
testbench --db-path=live.db action post --user=alice --content="Live test!"

# Terminal 1: Press 'f' to refresh and see new post
```

## Architecture

```
testbench/
├── cmd/testbench/          # CLI entry point
│   └── main.go             # Cobra commands
├── pkg/testbench/
│   ├── engine/             # Service manager
│   ├── users/              # User/identity management
│   ├── actions/            # Action executors
│   ├── scenarios/          # YAML scenario engine
│   ├── inspect/            # Data querying & formatting
│   ├── content/            # Content generation
│   └── tui/                # Terminal UI (Bubble Tea)
└── testbench/
    ├── scenarios/          # Example scenarios
    ├── fixtures/           # Test data
    └── examples/           # Documentation

```

## Known Limitations

### Single-User Database Constraint

The backend database design supports only one active user at a time. The testbench works around this:

- **Users in memory**: All created users stored in `users.Manager`
- **Active user in DB**: Only one user's credentials in database at a time
- **SwitchActiveUser()**: Updates database when you switch users

**Impact**: 
- Users created in one CLI invocation aren't visible in another
- Scenarios work fine (create all users in single execution)
- TUI works fine (single engine instance)

**Workaround**:
- Use scenarios to set up multi-user environments
- Use persistent database for session continuity

### No Relay Publishing

The testbench runs offline - no actual Nostr relay connections:
- Posts/likes/trust stored locally in SQLite
- No event broadcasting to relays
- Backend logs "WARNING: GlobalPool is nil" (expected)

This is intentional - testbench is for local testing, not live Nostr network interaction.

## Tips & Best Practices

1. **Use persistent DB for iterative testing**:
   ```bash
   testbench --db-path=my-test.db [commands]
   ```

2. **Scenarios for complex setup**:
   Create YAML scenarios instead of manual CLI commands for reproducible test environments.

3. **Trust weights**: Remember the conversion (0.0-1.0 → 0-5 display)
   - 0.9 weight = 4.5 WoT score

4. **Hierarchical tags**: More specific tags first
   - `tech/programming/golang` is more specific than `tech`

5. **Export for analysis**:
   ```bash
   testbench inspect export --type=feed --user=alice --output=feed.json
   # Analyze with jq, Python, etc.
   ```

6. **TUI for viewing, CLI for actions**:
   - Use TUI to browse data
   - Use CLI to create content

7. **Assertion debugging**:
   When scenarios fail assertions, use SQLite directly:
   ```bash
   sqlite3 testbench.db "SELECT * FROM post"
   ```

## Documentation

- **Quick Start**: `testbench/examples/QUICKSTART.md`
- **Engine**: `pkg/testbench/engine/README.md`
- **Users**: `pkg/testbench/users/README.md`
- **Actions**: `pkg/testbench/actions/README.md`
- **Scenarios**: `pkg/testbench/scenarios/README.md`
- **Inspect**: `pkg/testbench/inspect/README.md`
- **TUI**: `pkg/testbench/tui/README.md`

## Troubleshooting

**"user not found"**
- Create user first: `testbench user create <name>`
- Or check user exists: `testbench user list`

**"invalid npub"**
- Use `{{users.x.npub}}` in scenarios, not `{{users.x.pubkey}}`
- For CLI, get npub from `testbench user list` output

**"assertion failed"**
- Check SQL query syntax
- Use `node` table for user lookups (not `user` table)
- Example: `SELECT * FROM node WHERE nickname = 'Alice'`

**"Feed is empty"**
- Create posts first
- Refresh TUI (press 'f')
- Check active user is set

**Build errors**
- Run `go mod tidy` in backend/
- Ensure Go 1.21+ installed

## Contributing

When adding new features:

1. **New actions**: Add to `pkg/testbench/actions/actions.go`
2. **New scenario actions**: Update `pkg/testbench/scenarios/scenario.go` switch statement
3. **New inspect queries**: Add to `pkg/testbench/inspect/inspector.go`
4. **New TUI views**: Update `pkg/testbench/tui/tui.go`

All PRs should include example usage in documentation.

## License

Part of the Hyfae V2 project.
