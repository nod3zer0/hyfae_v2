package users

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/identity"
	"nod3zer0/hyfae-v2/backend/pkg/store"
	"nod3zer0/hyfae-v2/backend/pkg/store/dbgen"
)

type UserArchetype string

const (
	ArchetypeRegular       UserArchetype = "regular"
	ArchetypeProlific      UserArchetype = "prolific"
	ArchetypeLurker        UserArchetype = "lurker"
	ArchetypeTrusted       UserArchetype = "trusted"
	ArchetypeControversial UserArchetype = "controversial"
	ArchetypeBot           UserArchetype = "bot"
)

type TestUser struct {
	Nickname   string        `json:"nickname"`
	NostrPub   string        `json:"nostrPub"`   // Hex pubkey
	Npub       string        `json:"npub"`       // Bech32 npub format
	NostrPriv  string        `json:"nostrPriv"`  // nsec format (bech32)
	NostrPrivHex string      `json:"nostrPrivHex"` // Hex private key for database
	Archetype  UserArchetype `json:"archetype"`
	CreatedAt  time.Time     `json:"createdAt"`
}

type Manager struct {
	db          *store.DB
	identitySvc *identity.Service
	users       map[string]*TestUser
	activeUser  *TestUser
}

func NewManager(db *store.DB, identitySvc *identity.Service) *Manager {
	mgr := &Manager{
		db:          db,
		identitySvc: identitySvc,
		users:       make(map[string]*TestUser),
	}

	// Load persisted users from database
	mgr.loadUsersFromDB()

	return mgr
}

// CreateUser generates a new test identity with the specified archetype
// NOTE: Due to the single-user constraint in the backend database design,
// only one user can be active in the database at a time. This method stores
// user details in memory but requires SwitchActiveUser to update the database.
func (m *Manager) CreateUser(nickname string, archetype UserArchetype) (*TestUser, error) {
	// Check if user already exists
	if _, exists := m.users[nickname]; exists {
		return nil, fmt.Errorf("user with nickname %s already exists", nickname)
	}

	// Generate identity using backend service
	resp, err := m.identitySvc.Handle("generate", []byte("{}"))
	if err != nil {
		return nil, fmt.Errorf("failed to generate identity: %w", err)
	}

	var result struct {
		NostrNpub string `json:"nostrNpub"`
		NostrPriv string `json:"nostrPriv"`
	}
	if err := json.Unmarshal(resp, &result); err != nil {
		return nil, fmt.Errorf("failed to parse identity response: %w", err)
	}

	// Get the user that was just created by the identity service
	ctx := context.Background()
	user, err := m.db.Q.GetUser(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	testUser := &TestUser{
		Nickname:     nickname,
		NostrPub:     user.NostrPub,
		Npub:         result.NostrNpub,
		NostrPriv:    result.NostrPriv,        // nsec format for display
		NostrPrivHex: user.EncryptedNostrPriv, // hex format for database/signing
		Archetype:    archetype,
		CreatedAt:    time.Now(),
	}

	m.users[nickname] = testUser

	// Update the nickname in the database
	err = m.db.Q.UpsertUser(ctx, dbgen.UpsertUserParams{
		NostrPub:           user.NostrPub,
		EncryptedNostrPriv: user.EncryptedNostrPriv,
		Nickname:           nickname,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to update nickname: %w", err)
	}

	// Set the newly created user as active since the database was just updated
	// with this user's credentials by the identity service
	m.activeUser = testUser

	// Persist to database config for cross-session persistence
	if err := m.saveUserToDB(testUser); err != nil {
		// Log error but don't fail - user is still in memory
		fmt.Printf("Warning: failed to persist user to database: %v\n", err)
	}

	return testUser, nil
}

// BulkCreate creates multiple users with the specified archetype
// NOTE: Due to database limitations, each user creation will overwrite the
// previous user in the database. All users are stored in memory, but only
// the active user is in the database.
func (m *Manager) BulkCreate(count int, archetype UserArchetype, prefix string) ([]*TestUser, error) {
	users := make([]*TestUser, 0, count)

	for i := 0; i < count; i++ {
		nickname := fmt.Sprintf("%s%d", prefix, i+1)
		user, err := m.CreateUser(nickname, archetype)
		if err != nil {
			return users, fmt.Errorf("failed to create user %s: %w", nickname, err)
		}
		users = append(users, user)
	}

	return users, nil
}

// GetUser returns a user by nickname
func (m *Manager) GetUser(nickname string) (*TestUser, error) {
	user, exists := m.users[nickname]
	if !exists {
		return nil, fmt.Errorf("user %s not found", nickname)
	}
	return user, nil
}

// ListUsers returns all created users
func (m *Manager) ListUsers() []*TestUser {
	users := make([]*TestUser, 0, len(m.users))
	for _, user := range m.users {
		users = append(users, user)
	}
	return users
}

// SwitchActiveUser changes the active user in the database
// This is necessary because the backend database only supports one active user at a time.
func (m *Manager) SwitchActiveUser(nickname string) error {
	user, err := m.GetUser(nickname)
	if err != nil {
		return err
	}

	// Update the database to reflect the new active user
	ctx := context.Background()
	err = m.db.Q.UpsertUser(ctx, dbgen.UpsertUserParams{
		NostrPub:           user.NostrPub,
		EncryptedNostrPriv: user.NostrPrivHex, // Use hex format, not nsec
		Nickname:           user.Nickname,
	})
	if err != nil {
		return fmt.Errorf("failed to switch active user in database: %w", err)
	}

	m.activeUser = user
	return nil
}

// ActiveUser returns the currently active user
func (m *Manager) ActiveUser() *TestUser {
	return m.activeUser
}

// DeleteUser removes a user from the in-memory registry and database
func (m *Manager) DeleteUser(nickname string) error {
	if _, exists := m.users[nickname]; !exists {
		return fmt.Errorf("user %s not found", nickname)
	}

	if m.activeUser != nil && m.activeUser.Nickname == nickname {
		m.activeUser = nil
	}

	// Remove from database config
	ctx := context.Background()
	configKey := fmt.Sprintf("testbench_user_%s", nickname)
	_ = m.db.Q.DeleteConfig(ctx, configKey)

	delete(m.users, nickname)
	return nil
}

// loadUsersFromDB loads all persisted testbench users from the database config table
func (m *Manager) loadUsersFromDB() {
	ctx := context.Background()

	// Get all config keys starting with "testbench_user_"
	rows, err := m.db.Q.GetConfigsByPrefix(ctx, sql.NullString{String: "testbench_user_", Valid: true})
	if err != nil {
		// Ignore errors - database might be empty
		return
	}

	for _, row := range rows {
		var user TestUser
		if err := json.Unmarshal([]byte(row.Value), &user); err != nil {
			// Skip invalid entries
			continue
		}
		m.users[user.Nickname] = &user
	}
}

// saveUserToDB persists a user to the database config table
func (m *Manager) saveUserToDB(user *TestUser) error {
	ctx := context.Background()

	userJSON, err := json.Marshal(user)
	if err != nil {
		return fmt.Errorf("failed to serialize user: %w", err)
	}

	configKey := fmt.Sprintf("testbench_user_%s", user.Nickname)
	err = m.db.Q.SetConfig(ctx, dbgen.SetConfigParams{
		Key:   configKey,
		Value: string(userJSON),
	})
	if err != nil {
		return fmt.Errorf("failed to save user to database: %w", err)
	}

	return nil
}
