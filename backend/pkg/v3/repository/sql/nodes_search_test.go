package sql_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

func timeUnix(sec int64) time.Time { return time.Unix(sec, 0) }

func newNodesStore(t *testing.T) *sqlstore.SQLStore {
	t.Helper()
	s, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// TestNodeRepo_SearchEventIDs pins the peer-answer half of a
// name-search want (user-search ticket 01): for authors the nodes
// matcher matches, the query returns the id of the newest kind-0
// note row the profile module persisted -- and nothing else.
func TestNodeRepo_SearchEventIDs(t *testing.T) {
	store := newNodesStore(t)
	ctx := context.Background()

	alice := "alice-pubkey-aa"
	bob := "bob-pubkey-bb"
	require.NoError(t, store.Nodes().Save(ctx, social.Node{Pubkey: alice, Name: "Alice", UpdatedAt: 1000}))
	require.NoError(t, store.Nodes().Save(ctx, social.Node{Pubkey: bob, Name: "Bob", UpdatedAt: 1000}))

	// Alice has two persisted kind-0 notes; the newer one is the
	// servable event. Bob has no persisted event (an upgraded
	// node's pre-existing row). Carol's note exists but her node
	// row does not (the matcher is over nodes, not notes).
	saveNote := func(id, author string, kind int, ts int64) {
		require.NoError(t, store.Notes().Save(ctx, network.Note{
			ID: id, Kind: kind, Content: "meta",
			Author:    social.Contact{Node: social.NewNode(author, "")},
			Timestamp: timeUnix(ts),
		}))
	}
	saveNote("k0-alice-old", alice, 0, 900)
	saveNote("k0-alice-new", alice, 0, 950)
	saveNote("k1-alice-post", alice, 1, 990) // a kind-1 note is never a name-search answer
	saveNote("k0-carol", "carol-pubkey-cc", 0, 990)

	ids, err := store.Nodes().SearchEventIDs(ctx, "ali", 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"k0-alice-new"}, ids, "only the newest kind-0 of a name-matched author")

	// Bob matches by name but has no servable event: skipped, not an error.
	ids, err = store.Nodes().SearchEventIDs(ctx, "bob", 10)
	require.NoError(t, err)
	assert.Empty(t, ids)

	// Key-prefix matching, the same union Search performs.
	ids, err = store.Nodes().SearchEventIDs(ctx, alice[:8], 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"k0-alice-new"}, ids)

	// Case-insensitive both ways: a capitalized query finds the
	// lowercase-stored name, a lowercase query finds the capitalized
	// one (the code review's finding: SearchNodes lowercased only the
	// column, so 'Alice' never matched a stored 'Alice').
	assertCase := func(store *sqlstore.SQLStore, query, wantName string) {
		t.Helper()
		nodes, err := store.Nodes().Search(ctx, query, 10)
		require.NoError(t, err)
		for _, n := range nodes {
			if n.Name == wantName {
				return
			}
		}
		t.Fatalf("query %q found no node named %q among %d results", query, wantName, len(nodes))
	}
	assertCase(store, "Alice", "Alice")
	assertCase(store, "ALICE", "Alice")
}

// TestNodeRepo_SearchEventIDsRespectsLimit pins the soft cap.
func TestNodeRepo_SearchEventIDsRespectsLimit(t *testing.T) {
	store := newNodesStore(t)
	ctx := context.Background()

	for i := 0; i < 5; i++ {
		pk := "pk-" + string(rune('a'+i))
		require.NoError(t, store.Nodes().Save(ctx, social.Node{Pubkey: pk, Name: "Alice " + string(rune('a'+i)), UpdatedAt: 1000}))
		require.NoError(t, store.Notes().Save(ctx, network.Note{
			ID: "k0-" + pk, Kind: 0, Content: "meta",
			Author:    social.Contact{Node: social.NewNode(pk, "")},
			Timestamp: timeUnix(1000),
		}))
	}

	ids, err := store.Nodes().SearchEventIDs(ctx, "alice", 3)
	require.NoError(t, err)
	assert.Len(t, ids, 3)
}

// TestNodeRepo_SearchEventIDsTieBreaksOnID pins the duplicate-id fix:
// an author with two kind-0 events tied at the max timestamp (a
// relay-retry republish inside one second is the common cause) must
// yield exactly ONE id - the higher id, the deterministic pick - not
// both rows as the old MAX()-equality join emitted.
func TestNodeRepo_SearchEventIDsTieBreaksOnID(t *testing.T) {
	store := newNodesStore(t)
	ctx := context.Background()

	dave := "dave-pubkey-dd"
	require.NoError(t, store.Nodes().Save(ctx, social.Node{Pubkey: dave, Name: "Dave", UpdatedAt: 1000}))
	saveNote := func(id, author string, ts int64) {
		require.NoError(t, store.Notes().Save(ctx, network.Note{
			ID: id, Kind: 0, Content: "meta",
			Author:    social.Contact{Node: social.NewNode(author, "")},
			Timestamp: timeUnix(ts),
		}))
	}
	// Two kind-0 events for the same author at the SAME timestamp.
	saveNote("k0-dave-a", dave, 900)
	saveNote("k0-dave-b", dave, 900)

	ids, err := store.Nodes().SearchEventIDs(ctx, "dave", 10)
	require.NoError(t, err)
	assert.Equal(t, []string{"k0-dave-b"}, ids,
		"a tied newest pair must serve exactly one id, the id-DESC pick")
}
