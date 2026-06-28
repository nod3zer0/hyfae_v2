# Testbench User Manager

The user manager provides functionality for creating and managing multiple test identities with different behavioral archetypes. This is Phase 1 of the testbench user management system.

## Overview

The `Manager` type handles:
- Creating test users with unique Nostr identities
- Organizing users by behavioral archetype
- Managing which user is active in the database
- Tracking all created users in memory

## Quick Start

```go
import (
    "nod3zer0/hyfae-v2/backend/pkg/identity"
    "nod3zer0/hyfae-v2/backend/pkg/store"
    "nod3zer0/hyfae-v2/backend/pkg/testbench/users"
)

// Create manager
db, _ := store.Open(":memory:")
identitySvc := identity.NewService(db)
mgr := users.NewManager(db, identitySvc)

// Create users
alice, _ := mgr.CreateUser("alice", users.ArchetypeRegular)
bob, _ := mgr.CreateUser("bob", users.ArchetypeProlific)

// Switch active user
mgr.SwitchActiveUser("alice")
```

## User Archetypes

The manager supports six behavioral archetypes for realistic test scenarios:

| Archetype | Description | Use Case |
|-----------|-------------|----------|
| `ArchetypeRegular` | Normal user behavior | Baseline testing |
| `ArchetypeProlific` | High posting volume | Load testing, feed algorithms |
| `ArchetypeLurker` | Reads but rarely posts | Read-heavy scenarios |
| `ArchetypeTrusted` | High reputation, trusted by many | WoT propagation testing |
| `ArchetypeControversial` | Divisive content, mixed reactions | Moderation, scoring edge cases |
| `ArchetypeBot` | Automated posting patterns | Bot detection, rate limiting |

## API Reference

### Creating Users

#### CreateUser
```go
func (m *Manager) CreateUser(nickname string, archetype UserArchetype) (*TestUser, error)
```
Creates a single test user with a unique Nostr identity.

#### BulkCreate
```go
func (m *Manager) BulkCreate(count int, archetype UserArchetype, prefix string) ([]*TestUser, error)
```
Creates multiple users with sequential nicknames (e.g., "user1", "user2", "user3").

### Retrieving Users

#### GetUser
```go
func (m *Manager) GetUser(nickname string) (*TestUser, error)
```
Retrieves a user by nickname.

#### ListUsers
```go
func (m *Manager) ListUsers() []*TestUser
```
Returns all created users.

#### ActiveUser
```go
func (m *Manager) ActiveUser() *TestUser
```
Returns the currently active user in the database.

### Managing Active User

#### SwitchActiveUser
```go
func (m *Manager) SwitchActiveUser(nickname string) error
```
Changes which user is active in the database. This is necessary because the backend database only supports one active user at a time.

### Deleting Users

#### DeleteUser
```go
func (m *Manager) DeleteUser(nickname string) error
```
Removes a user from the in-memory registry.

## TestUser Structure

```go
type TestUser struct {
    Nickname  string        // Human-readable identifier
    NostrPub  string        // Nostr public key (hex)
    NostrPriv string        // Nostr private key (nsec)
    Archetype UserArchetype // Behavioral archetype
    CreatedAt time.Time     // Creation timestamp
}
```

## Important Constraints

### Single Active User Limitation

The backend database design currently supports only **one active user at a time**. This is due to the `user` table being designed as a singleton (queries use `LIMIT 1`).

**Implications:**
- Multiple users can be created and stored in memory
- Only one user is "active" in the database at any time
- The last created user automatically becomes active
- Use `SwitchActiveUser()` to change which user is active
- Actions performed through services use the active user's credentials

**Workarounds:**
1. **Sequential Testing**: Create multiple users but test them one at a time
2. **Multiple Databases**: Use separate engine instances for true parallel testing
3. **Future Enhancement**: Modify backend schema to support multi-user databases

See `backend/testbench/examples/README.md` for detailed explanation and examples.

## Testing

The package includes comprehensive tests:

```bash
cd backend
go test ./pkg/testbench/users/
```

Test coverage includes:
- Manager creation and initialization
- User creation (single and bulk)
- Duplicate user prevention
- User retrieval and listing
- Active user switching
- User deletion
- All archetype types

## Examples

See `example_test.go` for runnable examples:

```bash
go test ./pkg/testbench/users/ -run Example -v
```

## Integration

The user manager integrates with:
- **Identity Service**: Generates Nostr keypairs
- **Store/Database**: Persists active user credentials
- **Testbench Engine**: Provides user management layer

Future phases will add:
- Action simulation based on archetypes
- Content generation per archetype
- Automated scenario execution
