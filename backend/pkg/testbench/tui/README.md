# Testbench TUI

Interactive Terminal User Interface for the Hyfae V2 Testbench.

## Launch

```bash
testbench tui
```

Or with a specific database:

```bash
testbench --db-path=my-test.db tui
```

## Navigation

### Keyboard Shortcuts

- **Arrow Keys** or **k/j**: Navigate up/down
- **Enter**: Select item
- **q**: Quit
- **h**: Help screen
- **m**: Main menu
- **u**: Users view
- **f**: Feed view
- **a**: Actions view

## Views

### Main Menu

The landing screen with quick access to all views:
- 👥 Users - Manage test users
- 📰 Feed - View posts and engagement
- ⚡ Actions - Quick reference for available actions
- ❓ Help - Keyboard shortcuts and usage guide
- 🚪 Quit

### Users View

Browse and switch between test users:
- View all created users
- See user archetypes (regular, trusted, prolific, etc.)
- Active user is marked with ★
- **Press Enter** on a user to switch the active user

**Creating Users:**
Users must be created via CLI before using TUI:
```bash
testbench user create alice --archetype=trusted
testbench user create bob --archetype=regular
```

### Feed View

View the feed from the active user's perspective:
- See posts with content preview
- WoT (Web of Trust) scores displayed
- Engagement metrics (replies, likes, reposts)
- Color-coded WoT scores:
  - Green (high trust): 2.5+
  - Red (low trust): < 2.5
- Timestamp and event ID shown
- **Press 'f' to refresh** feed

**Note:** Switch to a user first (press 'u') before viewing feed.

### Actions View

Quick reference for available actions. All actions must be executed via CLI:

```bash
# Create a post
testbench action post --user=alice --content="Hello!" --tags=test

# Reply to a post
testbench action reply --user=bob --post-id=<event-id> --content="Nice!"

# Like a post
testbench action like --user=charlie --post-id=<event-id>

# Evaluate trust
testbench action trust --user=alice --subject=<npub> --tag=tech --weight=0.9

# Add friend
testbench action friend --user=alice --target=<npub>
```

### Help View

Comprehensive keyboard shortcuts and usage instructions.

## Workflow Example

1. **Create users via CLI:**
```bash
testbench user create alice --archetype=trusted
testbench user create bob --archetype=regular
testbench user create charlie --archetype=prolific
```

2. **Launch TUI:**
```bash
testbench tui
```

3. **In TUI:**
   - Press **'u'** to view users
   - Navigate to Alice and press **Enter** to activate
   - Press **'f'** to view feed (will be empty initially)
   - Press **'q'** to quit

4. **Create content via CLI (in another terminal):**
```bash
testbench action post --user=alice --content="Testing TUI! #nostr" --tags=nostr
testbench action post --user=bob --content="Great to be here!" --tags=nostr
```

5. **Back in TUI:**
   - Press **'f'** to refresh and view the new posts
   - Navigate through posts with arrow keys
   - Switch users to see different feed perspectives

## Features

### Real-time Updates
The TUI reads current state from the database. To see new data:
- **Feed:** Press 'f' to refresh
- **Users:** Press 'u' to reload user list

### Active User Tracking
The TUI maintains the active user state. When you switch users in the TUI (Users view → Select user → Press Enter), that user becomes active for:
- Feed queries
- CLI action commands

### Visual Feedback
- **Color-coded WoT scores**: Easily identify trusted vs untrusted content
- **Active user indicator**: Always know which user context you're in
- **Emoji indicators**: Quick visual reference for view types
- **Message bar**: Status updates and error messages

## Limitations

1. **Read-only for actions**: Actions must be executed via CLI
   - This is by design to keep the TUI simple and focused on viewing
   - Use `testbench action ...` commands for posting, liking, etc.

2. **User persistence**: Users are stored in-memory per engine instance
   - Users created in one CLI session aren't visible in another
   - Workaround: Use scenarios to set up user environments

3. **No pagination**: Feed shows first 20 items
   - Use CLI `testbench inspect feed --user=alice --limit=100` for more

## Tips

- **Use persistent database** to maintain state across TUI sessions:
  ```bash
  testbench --db-path=my-project.db tui
  ```

- **Run scenarios before TUI** to populate data:
  ```bash
  testbench scenario run scenarios/01-basic-engagement.yaml
  testbench tui  # Now view the populated data
  ```

- **Keep CLI open** in another terminal for executing actions while viewing in TUI

- **Refresh frequently**: Press 'f' after creating new posts to see updates

## Troubleshooting

**"No users created yet"**
- Users must be created via CLI before using TUI
- Run: `testbench user create <name> --archetype=<type>`

**"Feed is empty"**
- Create posts using: `testbench action post --user=<name> --content="..."`
- Then press 'f' in TUI to refresh

**"No active user"**
- Go to Users view ('u')
- Select a user and press Enter to activate

## Advanced Usage

### Scenario + TUI Workflow

1. Create and run a scenario:
```bash
testbench scenario run scenarios/02-trust-network.yaml
```

2. Launch TUI to inspect results:
```bash
testbench tui
```

3. Navigate through users to see different perspectives:
   - Switch to Alice → View her feed and trust scores
   - Switch to Bob → See his feed with different WoT rankings
   - Compare how trust evaluations affect content visibility

### Multi-terminal Setup

Terminal 1 (TUI - Viewing):
```bash
testbench --db-path=demo.db tui
```

Terminal 2 (CLI - Actions):
```bash
# Create users
testbench --db-path=demo.db user create alice --archetype=trusted
testbench --db-path=demo.db user create bob --archetype=regular

# Create content
testbench --db-path=demo.db action post --user=alice --content="Testing!"

# Then refresh TUI (press 'f' in Terminal 1)
```

This gives you a live view of changes as you make them!
