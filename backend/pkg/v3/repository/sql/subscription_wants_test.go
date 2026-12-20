//go:build !js

package sql_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

// TestNewStore_RebuildsLegacyRetentionInterestsForNoticeScopes simulates
// opening a database created before the durable thread-content watch scope:
// retention_active_interests carries the notification-forwarding ticket 03
// shape — CHECK(kind ...) stopping at 'thread' plus the retired notify_only
// column — whose CHECK would reject thread-content at insert time. SQLite
// cannot alter a CHECK constraint in place, so NewStore must rebuild the
// table data-preserving before the schema's CREATE TABLE IF NOT EXISTS (a
// no-op against a table that already exists) runs.
func TestNewStore_RebuildsLegacyRetentionInterestsForNoticeScopes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pre-thread-content.db")

	raw, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	if _, err := raw.Exec(`CREATE TABLE retention_active_interests (
scope TEXT PRIMARY KEY,
kind TEXT NOT NULL CHECK(kind IN ('exact-tag', 'person', 'url', 'sha256', 'person-notice', 'exact-tag-notice', 'thread')),
value TEXT NOT NULL,
subscribed INTEGER NOT NULL DEFAULT 1,
notify_only INTEGER NOT NULL DEFAULT 0,
updated_at INTEGER NOT NULL,
last_activity INTEGER NOT NULL
)`); err != nil {
		t.Fatalf("create legacy interests table: %v", err)
	}
	if _, err := raw.Exec(`INSERT INTO retention_active_interests (scope, kind, value, subscribed, updated_at, last_activity) VALUES
('exact-tag:music', 'exact-tag', 'music', 1, 10, 10),
('person:alice', 'person', 'alice', 1, 20, 20)`); err != nil {
		t.Fatalf("seed legacy rows: %v", err)
	}
	if err := raw.Close(); err != nil {
		t.Fatalf("close legacy db: %v", err)
	}

	store, err := sqlstore.NewStore(path)
	require.NoError(t, err, "NewStore on a pre-ticket-03 database")
	defer store.Close()
	ctx := context.Background()

	// The pre-existing rows survive the rebuild byte-for-byte — the
	// exact-tag registry's consumers (SubscribedTags, the tags REQ) must not
	// notice the migration.
	rows, err := store.Retention().ListActiveInterests(ctx)
	require.NoError(t, err)
	require.Len(t, rows, 2)
	assert.Equal(t, repository.ActiveInterest{
		Scope: "exact-tag:music", Kind: "exact-tag", Value: "music",
		Subscribed: true, UpdatedAt: 10, LastActivity: 10,
	}, rows[0])
	assert.Equal(t, repository.ActiveInterest{
		Scope: "person:alice", Kind: "person", Value: "alice",
		Subscribed: true, UpdatedAt: 20, LastActivity: 20,
	}, rows[1])

	// And the rebuilt table accepts the notice kinds the legacy CHECK would
	// have rejected — the whole point of the migration.
	require.NoError(t, store.Retention().SubscribeNoticeInterest(ctx, repository.NoticeSubscription{
		Kind: network.NoticeScopeThread, Value: "root-1"}, 30))
	rows, err = store.Retention().ListActiveInterests(ctx)
	require.NoError(t, err)
	require.Len(t, rows, 3)
	assert.Equal(t, repository.ActiveInterest{
		Scope: "thread:root-1", Kind: network.NoticeScopeThread, Value: "root-1",
		Subscribed: true, UpdatedAt: 30, LastActivity: 30,
	}, rows[2], "thread subscription persists through the rebuild")

	for _, subscription := range []repository.NoticeSubscription{
		{Kind: network.NoticeScopeCircle, Value: "circle-1"},
		{Kind: network.NoticeScopeCircleReplies, Value: "circle-1"},
	} {
		require.NoError(t, store.Retention().SubscribeNoticeInterest(ctx, subscription, 40))
	}
	rows, err = store.Retention().ListActiveInterests(ctx)
	require.NoError(t, err)
	require.Len(t, rows, 5)
	byScope := make(map[string]repository.ActiveInterest, len(rows))
	for _, row := range rows {
		byScope[row.Scope] = row
	}
	assert.Equal(t, network.NoticeScopeCircle, byScope["circle-notice:circle-1"].Kind)
	assert.Equal(t, network.NoticeScopeCircleReplies, byScope["circle-replies-notice:circle-1"].Kind)
}

// TestRetentionRepo_SubscriptionLedgerRoundTrip walks the seam Backfill's
// sweep consumes: desired subscriptions carry their recorded handles,
// unsubscribed scopes surface as orphans until their retraction clears them,
// and the soft-off exact-tag registry rows never look like subscriptions.
func TestRetentionRepo_SubscriptionLedgerRoundTrip(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	defer store.Close()
	ctx := context.Background()
	retention := store.Retention()
	ledger := store.SubscriptionWants()

	// A content interest that is soft-off must never appear in the ledger's
	// desired set — only subscribed notice scopes do.
	require.NoError(t, retention.ReplaceExactTagInterests(ctx, []string{"legacy"}, 5))

	require.NoError(t, retention.SubscribeNoticeInterest(ctx, repository.NoticeSubscription{Kind: network.NoticeScopePerson, Value: "alice"}, 10))
	require.NoError(t, retention.SubscribeNoticeInterest(ctx, repository.NoticeSubscription{Kind: network.NoticeScopeTag, Value: "music"}, 11))
	require.NoError(t, retention.SubscribeNoticeInterest(ctx, repository.NoticeSubscription{Kind: network.NoticeScopeThread, Value: "root-1"}, 12))

	desired, err := ledger.DesiredSubscriptionWants(ctx)
	require.NoError(t, err)
	require.Len(t, desired, 3)
	for i, scope := range []string{"exact-tag-notice:music", "person-notice:alice", "thread:root-1"} {
		assert.Equal(t, scope, desired[i].Scope)
		assert.Empty(t, desired[i].Handle, "nothing published yet")
	}
	assert.Equal(t, network.NoticeScopePerson, desired[1].Kind)
	assert.Equal(t, "alice", desired[1].Value)

	// Recording the published handles makes the scopes outstanding, and
	// the record time rides back (post-notice forwarding ticket 05): it
	// is the renegotiation window's anchor, so a restart must not forget
	// how old a want's current edition is.
	for _, w := range desired {
		require.NoError(t, ledger.RecordSubscriptionWant(ctx, w.Scope, "handle-"+w.Scope, 20))
	}
	desired, err = ledger.DesiredSubscriptionWants(ctx)
	require.NoError(t, err)
	for _, w := range desired {
		assert.Equal(t, "handle-"+w.Scope, w.Handle)
		assert.Equal(t, int64(20), w.UpdatedAt, "the record time round-trips: the rotation window reads it")
	}

	// An interest update (mode flip) keeps the handle: the want's filter is
	// unchanged, so no re-publication is owed.
	require.NoError(t, retention.SubscribeNoticeInterest(ctx, repository.NoticeSubscription{Kind: network.NoticeScopePerson, Value: "alice"}, 30))
	desired, err = ledger.DesiredSubscriptionWants(ctx)
	require.NoError(t, err)
	found := false
	for _, w := range desired {
		if w.Scope == "person-notice:alice" {
			found = true
			assert.Equal(t, "handle-person-notice:alice", w.Handle, "mode change does not orphan the standing want")
		}
	}
	assert.True(t, found)

	// Unsubscribe: the interest row is gone outright, and its ledger row
	// turns into an orphan the sweep must retract and clear.
	require.NoError(t, retention.UnsubscribeNoticeInterest(ctx, network.NoticeScopePerson, "alice"))
	rows, err := retention.ListActiveInterests(ctx)
	require.NoError(t, err)
	for _, row := range rows {
		assert.NotEqual(t, "person-notice:alice", row.Scope, "unsubscribed interest rows are deleted, not soft-off")
	}
	orphans, err := ledger.OrphanedSubscriptionWants(ctx)
	require.NoError(t, err)
	require.Len(t, orphans, 1)
	assert.Equal(t, "person-notice:alice", orphans[0].Scope)
	assert.Equal(t, "handle-person-notice:alice", orphans[0].Handle)

	require.NoError(t, ledger.ClearSubscriptionWant(ctx, "person-notice:alice"))
	orphans, err = ledger.OrphanedSubscriptionWants(ctx)
	require.NoError(t, err)
	assert.Empty(t, orphans)
}
