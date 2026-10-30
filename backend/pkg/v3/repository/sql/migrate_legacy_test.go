package sql_test

// Migration fidelity for MigrateLegacyP2P (v2-retirement ticket 03): the
// upgrade path must carry the pre-v3 libp2p plane across -- identity,
// user-intent config, and the swarm tables -- from a read-only hyfae.db
// into the v3 store, idempotently and without clobbering anything the
// fresh store already holds.

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func newMigrateTestStore(t *testing.T) *sqlstore.SQLStore {
	t.Helper()
	s, err := sqlstore.NewStore(":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// legacyDDL is the legacy hyfae.db schema, reduced to the p2p plane's
// tables with exactly the columns the migrator reads (the v3 schema port
// was verbatim, so these match the live definitions in schema.sql).
const legacyDDL = `
CREATE TABLE p2p_identity (
    id              INTEGER PRIMARY KEY CHECK (id = 1),
    peer_id         TEXT NOT NULL,
    private_key     BLOB NOT NULL,
    ygg_private_key BLOB,
    created_at      INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE config (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE p2p_block (
    cid         TEXT PRIMARY KEY,
    sha256_hash TEXT NOT NULL,
    data_path   TEXT NOT NULL,
    size_bytes  INTEGER NOT NULL DEFAULT 0,
    pinned      INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE p2p_peer (
    peer_id      TEXT PRIMARY KEY,
    nostr_pub    TEXT NOT NULL,
    multiaddr    TEXT NOT NULL DEFAULT '',
    http_gateway TEXT NOT NULL DEFAULT '',
    role         TEXT NOT NULL DEFAULT 'desktop',
    last_seen    INTEGER NOT NULL DEFAULT 0,
    created_at   INTEGER NOT NULL DEFAULT (unixepoch())
);
CREATE TABLE p2p_peer_addr (
    nostr_pub    TEXT    PRIMARY KEY,
    peer_id      TEXT    NOT NULL DEFAULT '',
    multiaddrs   TEXT    NOT NULL DEFAULT '',
    http_gateway TEXT    NOT NULL DEFAULT '',
    ygg_addr     TEXT    NOT NULL DEFAULT '',
    updated_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    expires_at   INTEGER NOT NULL DEFAULT 0
);
CREATE TABLE p2p_route (
    sha256_hash  TEXT    NOT NULL,
    peer_pub     TEXT    NOT NULL,
    source       TEXT    NOT NULL DEFAULT 'download',
    confidence   REAL    NOT NULL DEFAULT 1.0,
    learned_at   INTEGER NOT NULL DEFAULT (unixepoch()),
    expires_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (sha256_hash, peer_pub)
);
CREATE TABLE p2p_seeder (
    cid          TEXT NOT NULL,
    peer_id      TEXT NOT NULL,
    http_gateway TEXT NOT NULL DEFAULT '',
    announced_at INTEGER NOT NULL DEFAULT 0,
    expires_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (cid, peer_id)
);
CREATE TABLE p2p_reputation (
    subject_pub     TEXT NOT NULL,
    attester_pub    TEXT NOT NULL,
    bytes_received  INTEGER NOT NULL DEFAULT 0,
    blocks_received INTEGER NOT NULL DEFAULT 0,
    event_id        TEXT NOT NULL DEFAULT '',
    updated_at      INTEGER NOT NULL DEFAULT (unixepoch()),
    PRIMARY KEY (subject_pub, attester_pub)
);
`

func seedLegacyDB(t *testing.T, dir string) string {
	t.Helper()
	path := filepath.Join(dir, "hyfae.db")
	db, err := sql.Open("sqlite3", path)
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(legacyDDL)
	require.NoError(t, err)

	_, err = db.Exec("INSERT INTO p2p_identity (id, peer_id, private_key, ygg_private_key) VALUES (1, '12D3KooWlegacy', X'010203', X'090807')")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO config (key, value) VALUES ('ygg.ed25519_seed', 'deadbeef'), ('swarm.enabled', 'false'), ('swarm.port', '4001')")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO p2p_block (cid, sha256_hash, data_path, size_bytes, pinned, created_at) VALUES ('bafylegacy', 'aa11', '/data/blocks/bafylegacy', 42, 1, 111)")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO p2p_peer (peer_id, nostr_pub, multiaddr, http_gateway, role) VALUES ('12D3KooWpeer', 'pub-peer', '/ip4/1.2.3.4/tcp/4001', 'https://gw.example', 'desktop')")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO p2p_peer_addr (nostr_pub, peer_id, multiaddrs, ygg_addr, expires_at) VALUES ('pub-friend', '12D3KooWfriend', '[\"/ip4/5.6.7.8/tcp/4001\"]', 'yggaddr', 2000000000)")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO p2p_route (sha256_hash, peer_pub, source, confidence, expires_at) VALUES ('aa11', 'pub-peer', 'download', 1.0, 2000000000)")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO p2p_seeder (cid, peer_id, http_gateway, announced_at, expires_at) VALUES ('bafylegacy', '12D3KooWpeer', 'https://gw.example', 100, 2000000000)")
	require.NoError(t, err)
	_, err = db.Exec("INSERT INTO p2p_reputation (subject_pub, attester_pub, bytes_received, blocks_received, event_id, updated_at) VALUES ('pub-peer', 'pub-friend', 1000, 3, 'evt-1', 500)")
	require.NoError(t, err)
	return path
}

func TestMigrateLegacyP2P_CarriesEverythingOnce(t *testing.T) {
	dir := t.TempDir()
	legacyPath := seedLegacyDB(t, dir)
	store := newMigrateTestStore(t)
	ctx := context.Background()

	require.NoError(t, sqlstore.MigrateLegacyP2P(ctx, store, legacyPath))

	// The trap the whole migrator exists for: the swarm identity must
	// survive the database swap, ygg vault included.
	id, err := store.P2P().GetIdentity(ctx)
	require.NoError(t, err)
	assert.Equal(t, "12D3KooWlegacy", id.PeerID)
	assert.Equal(t, []byte{1, 2, 3}, id.PrivateKey)
	assert.Equal(t, []byte{9, 8, 7}, id.YggPrivateKey)

	// User-intent config keys land in the v3 settings store.
	seed, err := store.Settings().Get(ctx, "ygg.ed25519_seed")
	require.NoError(t, err)
	assert.Equal(t, "deadbeef", seed)
	enabled, err := store.Settings().Get(ctx, "swarm.enabled")
	require.NoError(t, err)
	assert.Equal(t, "false", enabled)

	block, err := store.P2P().GetBlock(ctx, "bafylegacy")
	require.NoError(t, err)
	assert.Equal(t, "aa11", block.SHA256)
	assert.True(t, block.Pinned)
	assert.Equal(t, int64(42), block.Size)
	// Like peers/addrs, blocks restamp their freshness clock (created_at)
	// at migration time -- the columns the upserts carry are the only ones
	// whose values survive verbatim (documented on MigrateLegacyP2P).

	peer, err := store.P2P().GetPeer(ctx, "12D3KooWpeer")
	require.NoError(t, err)
	assert.Equal(t, "pub-peer", peer.NostrPub)
	assert.Equal(t, "https://gw.example", peer.HTTPGateway)

	addr, err := store.P2P().GetPeerAddr(ctx, "pub-friend")
	require.NoError(t, err)
	assert.Equal(t, "12D3KooWfriend", addr.PeerID)
	assert.Equal(t, int64(2000000000), addr.ExpiresAt)

	routes, err := store.P2P().GetRoutesForBlock(ctx, "aa11")
	require.NoError(t, err)
	require.Len(t, routes, 1)
	assert.Equal(t, "pub-peer", routes[0].PeerPub)
	assert.Equal(t, 1.0, routes[0].Confidence)

	seeders, err := store.P2P().GetSeedersForCID(ctx, "bafylegacy")
	require.NoError(t, err)
	require.Len(t, seeders, 1)
	assert.Equal(t, "12D3KooWpeer", seeders[0].PeerID)

	rep, err := store.P2P().ListReputation(ctx, 10)
	require.NoError(t, err)
	require.Len(t, rep, 1)
	assert.Equal(t, "pub-peer", rep[0].NostrPub)
	assert.Equal(t, int64(1000), rep[0].BytesServed)
	assert.Equal(t, int64(1), rep[0].Attesters)

	// Idempotent: a second run must not clobber the v3 identity (say the
	// node re-keyed after migration).
	require.NoError(t, store.P2P().SaveIdentity(ctx, repository.P2PIdentity{
		PeerID:        "12D3KooWlegacy",
		PrivateKey:    []byte{4, 5, 6},
		YggPrivateKey: nil,
	}))
	require.NoError(t, sqlstore.MigrateLegacyP2P(ctx, store, legacyPath))
	after, err := store.P2P().GetIdentity(ctx)
	require.NoError(t, err)
	assert.Equal(t, []byte{4, 5, 6}, after.PrivateKey, "second run must not overwrite an existing v3 identity")

	// ...nor clobber a setting the user changed post-upgrade.
	require.NoError(t, store.Settings().Save(ctx, "swarm.enabled", "true"))
	require.NoError(t, sqlstore.MigrateLegacyP2P(ctx, store, legacyPath))
	enabled, err = store.Settings().Get(ctx, "swarm.enabled")
	require.NoError(t, err)
	assert.Equal(t, "true", enabled, "a post-upgrade setting wins over the legacy value")
}

func TestMigrateLegacyP2P_NoLegacyFileIsANoop(t *testing.T) {
	store := newMigrateTestStore(t)
	require.NoError(t, sqlstore.MigrateLegacyP2P(context.Background(), store, filepath.Join(t.TempDir(), "hyfae.db")))
}
