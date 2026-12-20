// Package sql provides a SQLite-backed implementation of repository.Store
// using sqlc-generated type-safe query methods.
package sql

import (
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
	"nod3zer0/hyfae-v2/backend/pkg/v3/wot"
)

// schema is applied once on NewStore via PRAGMA + CREATE TABLE IF NOT EXISTS.
// Embedded from schema.sql so sqlc codegen and the runtime schema can never
// drift apart.
//
//go:embed schema.sql
var schema string

// SQLStore is the SQLite implementation of repository.Store.
type SQLStore struct {
	pool *sql.DB
	q    *db.Queries
	// mirror is the js tier's snapshot plane (mirror_js.go): nil on every
	// other tier, and nil on js for in-memory test shapes — every caller
	// touches it through the store's own Checkpoint/Dirty helpers, which
	// no-op on nil.
	mirror              *mirrorPlane
	nodes               *sqlNodeRepo
	notes               *sqlNoteRepo
	wot                 *sqlWoTRepo
	ratings             *sqlRatingRepo
	reposts             *sqlRepostRepo
	disputes            *sqlDisputeRepo
	relay               *sqlRelayRepo
	media               *sqlMediaRepo
	accounting          *sqlAccountingRepo
	retention           *sqlRetentionRepo
	pins                *sqlPinRepo
	purge               *sqlCachePurgeRepo
	compaction          *sqlCompactionRepo
	retentionController repository.RetentionController
	follows             *sqlFollowRepo
	// nodeRelays persists peers' advertised NIP-65 relay lists
	// (network-map-v2 ticket 01); pool is nil in the tx store, same
	// as follows, so ReplaceAll reuses the tx's Queries.
	nodeRelays *sqlNodeRelayListRepo
	dms        *sqlDMRepo
	mutes      *sqlMuteRepo
	exclusions *sqlFlaggerExclusionRepo
	notifs     *sqlNotificationRepo
	// postReads is the per-viewer read state (ADR 0031); pool is nil in
	// the tx store, same shape as follows — the feed's ReadSet runs
	// outside transactions in practice.
	postReads      *sqlPostReadRepo
	documents      *sqlDocumentRepo
	settings       *sqlSettingsRepo
	contribs       *sqlContributionRepo
	participation  *sqlParticipationRepo
	requestHistory *sqlRequestHistoryRepo
	p2p            *sqlP2PRepo
	tagActivity    *sqlTagActivityRepo
	firstSeen      *sqlFirstSeenRepo
	vouches        *sqlVouchListRepo
	artifacts      *sqlModerationArtifactRepo
	pools          *sqlFeedPoolRepo
	asks           *sqlFeedAskRepo
}

// NewStore opens (or creates) the SQLite database at dsn and applies the
// schema. dsn follows go-sqlite3 format, e.g. "file:app.db?_busy_timeout=5000".
// Options: WithLocalPubkey wires the blocked-tag gate's own-content
// exception (wayfinder ticket 03); without it the gate is inert.
func NewStore(dsn string, opts ...StoreOption) (*SQLStore, error) {
	// The js mirror branch (mirror_js.go): when the caller passes an OPFS
	// DSN, the live database becomes in-memory and the OPFS file becomes
	// its snapshot — restore the snapshot into the fresh pool before the
	// schema/ensure passes read or write anything. An in-memory DSN (the
	// demo seed's scripted personas, tests) stays the plain path with no
	// mirror plane: those databases are process-local by contract.
	if mirrorDSNNeeded(dsn) {
		return newMirroredStore(dsn, opts...)
	}
	// The :memory: shape the store's own tests use gets the
	// shared-cache URI — a bare :memory: is per-connection private and
	// the multi-connection pool below would hand a second connection an
	// empty database (the exact hazard the old single-connection rule
	// existed for, documented here so it does not come back). Real DSNs
	// pass through untouched; the js tier keeps its OPFS DSN.
	dsn = sharedMemoryDSN(dsn)
	pool, err := sql.Open("sqlite3", sqliteDSN(dsn))
	if err != nil {
		return nil, fmt.Errorf("sql.Open: %w", err)
	}
	// The pool width is a tier decision, not a constant (poolwidth_*.go):
	// native runs WAL (schema.sql) with a handful of connections —
	// snapshot-isolated reads run concurrent with the one writer, so a
	// write storm no longer starves foreground reads past their
	// deadlines — while the js tier's OPFS VFS requires
	// locking_mode(EXCLUSIVE) and stays at exactly one connection.
	// DSNs that cannot share the schema across connections (a bare
	// ":memory:", the test shape) stay single-connection on every tier
	// by the same rule that motivated the old constant.
	return finishStore(pool, multiConnDsn(dsn), opts...)
}

// StoreOption is one NewStore configuration (the functional-options
// idiom, so each addition stays a one-line call at the composition
// root instead of a NewStore signature every caller must update).
type StoreOption func(*SQLStore)

// WithLocalPubkey sets this device's own identity for the repository
// gates' own-content exceptions: notes the local user authored survive
// their own verdicts and purges (wayfinder ticket 03's blocked-tag
// gate), and the local user's own DM rows are never gated
// (block-and-report ticket 01's muted-author gate). The composition
// root calls this with the same signer pubkey the engine gets; module
// tests keep the zero value, where the gates are inert (nothing is
// ever blocked, no note is ever excepted).
func WithLocalPubkey(pubkey string) StoreOption {
	return func(s *SQLStore) {
		s.notes.localPubkey = pubkey
		s.dms.localPubkey = pubkey
		s.pools.self = pubkey
		s.asks.self = pubkey
	}
}

// ensureNoteColumns adds the ticket 11 thread-linkage columns (root_id,
// parent_id, parent_author) and the ticket 13 raw_event column to a notes
// table that was created by a build predating them — a data-preserving
// column addition, the same PRAGMA table_info convention the pre-v3 pkg/store (retired, ADR 0045) used for its own
// ensureRawEventColumn uses, rather than bumping some schema version and
// wiping the database.
//
// ingested_at carries the node's own arrival clock (unix seconds, stamped
// in saveUngated — the seam every content arrival converges on), and it
// is deliberately NOT a copy of the wire timestamp: a backfilled old post
// ingested today has a two-year-old timestamp and a now ingested_at. Two
// consumers need arrival, not claim: the standing-query gather (a want
// must count what it caused to be HELD, however old the event claims to
// be) and the discovery-ring trim (a just-rendered card must not be
// evicted because its claimed timestamp sorts old). Existing rows read
// 0 — the honest unknown; consumers treat 0 as "arrival unrecorded" and
// fall back to the wire timestamp rather than the epoch.
func ensureNoteColumns(pool *sql.DB) error {
	return ensureColumns(pool, "notes",
		columnDef{"root_id", "TEXT"},
		columnDef{"parent_id", "TEXT"},
		columnDef{"parent_author", "TEXT"},
		columnDef{"raw_event", "BLOB"},
		columnDef{"discovered", "INTEGER NOT NULL DEFAULT 0"},
		columnDef{"ingested_at", "INTEGER NOT NULL DEFAULT 0"},
	)
}

// ensureRelayColumns adds lvp-finishing ticket 02's user_disabled flag to
// a relays table created by a build predating it -- same data-preserving
// PRAGMA convention as ensureNoteColumns.
func ensureRelayColumns(pool *sql.DB) error {
	return ensureColumns(pool, "relays", columnDef{"user_disabled", "INTEGER NOT NULL DEFAULT 0"})
}

func ensureDMColumns(pool *sql.DB) error {
	return ensureColumns(pool, "dm_messages", columnDef{"refs", "TEXT NOT NULL DEFAULT '[]'"})
}

// ensureRatingColumns adds the implicit-endorsement spec's source column
// to a ratings table created by a build predating it -- same data-preserving
// PRAGMA convention as ensureNoteColumns. Existing rows are all compass
// ratings, which is exactly what the column's default asserts.
func ensureRatingColumns(pool *sql.DB) error {
	return ensureColumns(pool, "ratings",
		columnDef{"source", "TEXT NOT NULL DEFAULT 'compass'"},
		columnDef{"source_event_id", "TEXT"},
	)
}

// ensureContributionColumns adds media-webrtc ticket 09's plane and
// requester columns to a contribution_ledger created by a build
// predating them -- same data-preserving PRAGMA convention as
// ensureNoteColumns. Existing rows are all event-plane relay fetches,
// which is what the kind default asserts; their writers recorded no
// requester, which is what the empty default asserts.
func ensureContributionColumns(pool *sql.DB) error {
	return ensureColumns(pool, "contribution_ledger",
		columnDef{"kind", "TEXT NOT NULL DEFAULT 'event'"},
		columnDef{"requester", "TEXT NOT NULL DEFAULT ''"},
	)
}

// ensureWoTSelfColumns adds the ticket 08 forgetting stamp to a
// wot_self table created by a build predating it -- same
// data-preserving PRAGMA convention as ensureNoteColumns. Rows from
// before decay bookkeeping get stamp zero: ancient testimony by
// construction, retiring itself on first rewrite (see schema.sql).
func ensureWoTSelfColumns(pool *sql.DB) error {
	return ensureColumns(pool, "wot_self",
		columnDef{"materialized_at", "INTEGER NOT NULL DEFAULT 0"},
	)
}

// ensureWoTPeerColumns adds trust-share-slices' two freshness clocks to
// wot_peers for databases created by builds predating them — same
// data-preserving PRAGMA convention as ensureNoteColumns. Legacy rows
// (the old full-snapshot protocol, which stamped nothing) get both
// clocks set to migration time: an honest received-at proxy, since the
// old wire carried no stamp and the row's only certain date is "before
// this boot". They then age and expire exactly like everything else —
// the first complete refresh from their sender re-stamps them, the 30d
// backstop retires the ones that never come. New rows always carry real
// stamps; the zero-guard makes the backfill idempotent.
func ensureWoTPeerColumns(pool *sql.DB) error {
	if err := ensureColumns(pool, "wot_peers",
		columnDef{"stamp", "INTEGER NOT NULL DEFAULT 0"},
		columnDef{"last_seen", "INTEGER NOT NULL DEFAULT 0"},
	); err != nil {
		return err
	}
	// The backfill only ever means something on a database old enough to
	// HAVE the table — a fresh one gets the columns from schema.sql below
	// and has no rows to stamp.
	var name string
	err := pool.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name='wot_peers'").Scan(&name)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("check wot_peers table: %w", err)
	}
	if _, err := pool.Exec(
		"UPDATE wot_peers SET stamp = strftime('%s','now'), " +
			"last_seen = strftime('%s','now') WHERE stamp = 0 AND last_seen = 0"); err != nil {
		return fmt.Errorf("backfill legacy wot_peers stamps: %w", err)
	}
	return nil
}

// ensureRetentionInterestScopes rebuilds retention_active_interests when it
// was created by a build predating the durable thread-content watch scope:
// the CHECK list stops at 'thread' (the notification-forwarding ticket 03
// shape), and the column list still carries notify_only — the notify-only vs
// fetch-everything plan field, retired when every notice subscription became
// a resolved-content subscription. SQLite cannot alter a CHECK constraint in
// place, so the table is rebuilt data-preserving — same shape as
// ensureLabelMultiplicityKey. Either trigger suffices: any table carrying
// notify_only predates thread-content, and any table whose CHECK lacks
// thread-content would reject the watch scope at insert time. A no-op when
// the table doesn't exist yet: the schema below creates it with the current
// shape already.
func ensureRetentionInterestScopes(pool *sql.DB) error {
	var columns int
	if err := pool.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('retention_active_interests')`).Scan(&columns); err != nil {
		return fmt.Errorf("read retention_active_interests shape: %w", err)
	}
	if columns == 0 {
		return nil
	}
	var hasLegacyShape int
	if err := pool.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = 'retention_active_interests' AND sql NOT LIKE '%thread-content%'`).Scan(&hasLegacyShape); err != nil {
		return fmt.Errorf("read retention_active_interests check: %w", err)
	}
	if hasLegacyShape == 0 {
		return nil
	}
	rebuild := `CREATE TABLE retention_active_interests_scoped (
scope TEXT PRIMARY KEY,
kind TEXT NOT NULL CHECK(kind IN ('exact-tag', 'person', 'url', 'sha256', 'person-notice', 'exact-tag-notice', 'thread', 'thread-content')),
value TEXT NOT NULL,
subscribed INTEGER NOT NULL DEFAULT 1,
updated_at INTEGER NOT NULL,
last_activity INTEGER NOT NULL
);
INSERT INTO retention_active_interests_scoped (scope, kind, value, subscribed, updated_at, last_activity)
SELECT scope, kind, value, subscribed, updated_at, last_activity FROM retention_active_interests;
DROP TABLE retention_active_interests;
ALTER TABLE retention_active_interests_scoped RENAME TO retention_active_interests;`
	if _, err := pool.Exec(rebuild); err != nil {
		return fmt.Errorf("rebuild retention_active_interests: %w", err)
	}
	return nil
}

// ensureLabelMultiplicityKey rebuilds post_labels with the (post_id,
// labeler_pubkey, namespace, value) primary key wayfinder ticket 02's
// multiplicity fix needs: a labeler can carry several labels on one
// post (a CW set plus a spam flag) instead of their newest label
// replacing all older ones. The PK change cannot be an ALTER TABLE ADD
// COLUMN, so the rebuild copies the rows over: SQLite's plain CREATE
// TABLE AS SELECT is accepted as data-preserving here because the old
// table's latest-per-(post, labeler) shape means each copied row is
// already the labeler's current label — no dedup is needed (the copy
// cannot collide on the new, wider key).
func ensureLabelMultiplicityKey(pool *sql.DB) error {
	var pkColumns sql.NullString
	err := pool.QueryRow("SELECT group_concat(name, ',') FROM pragma_table_info('post_labels') WHERE pk > 0").Scan(&pkColumns)
	switch {
	case errors.Is(err, sql.ErrNoRows), err == nil && !pkColumns.Valid:
		return nil // table doesn't exist yet: schema below creates it
	case err != nil:
		return fmt.Errorf("read post_labels pk: %w", err)
	}
	if pkColumns.String == "post_id,labeler_pubkey,namespace,value" {
		return nil // already the widened key
	}
	const rebuild = `CREATE TABLE post_labels_new (
    post_id      TEXT NOT NULL,
    labeler_pubkey TEXT NOT NULL,
    namespace    TEXT NOT NULL CHECK(namespace IN ('ugc', 'annotation', 'appreciation')),
    value        TEXT NOT NULL,
    reason       TEXT NOT NULL DEFAULT '',
    created_at   INTEGER NOT NULL,
    PRIMARY KEY (post_id, labeler_pubkey, namespace, value)
);
INSERT INTO post_labels_new (post_id, labeler_pubkey, namespace, value, reason, created_at)
    SELECT post_id, labeler_pubkey, namespace, value, reason, created_at FROM post_labels;
DROP TABLE post_labels;
ALTER TABLE post_labels_new RENAME TO post_labels;
CREATE INDEX IF NOT EXISTS idx_post_labels_labeler ON post_labels(labeler_pubkey);`
	if _, err := pool.Exec(rebuild); err != nil {
		return fmt.Errorf("rebuild post_labels: %w", err)
	}
	return nil
}

// ensureInterestKinds widens retention_active_interests' kind CHECK to
// accept the objects feature's subscription kinds (grilling Q6:
// identical treatment to tags). A table created by a build predating
// the url/sha256 kinds refuses every object-subscription write with a
// CHECK failure, so this rebuild runs before the schema exec and
// preserves every existing row - a reader's subscribed tags survive
// the rebuild untouched.
func ensureInterestKinds(pool *sql.DB) error {
	var tableSQL sql.NullString
	err := pool.QueryRow("SELECT sql FROM sqlite_master WHERE type = 'table' AND name = 'retention_active_interests'").Scan(&tableSQL)
	switch {
	case errors.Is(err, sql.ErrNoRows), err == nil && !tableSQL.Valid:
		return nil // table doesn't exist yet: schema below creates it
	case err != nil:
		return fmt.Errorf("read retention_active_interests schema: %w", err)
	}
	if strings.Contains(tableSQL.String, "'sha256'") {
		return nil // already the widened kinds
	}
	const rebuild = `CREATE TABLE retention_active_interests_new (
    scope TEXT PRIMARY KEY,
    kind TEXT NOT NULL CHECK(kind IN ('exact-tag', 'person', 'url', 'sha256')),
    value TEXT NOT NULL,
    subscribed INTEGER NOT NULL DEFAULT 1,
    updated_at INTEGER NOT NULL,
    last_activity INTEGER NOT NULL
);
INSERT INTO retention_active_interests_new (scope, kind, value, subscribed, updated_at, last_activity)
    SELECT scope, kind, value, subscribed, updated_at, last_activity FROM retention_active_interests;
DROP TABLE retention_active_interests;
ALTER TABLE retention_active_interests_new RENAME TO retention_active_interests;`
	if _, err := pool.Exec(rebuild); err != nil {
		return fmt.Errorf("rebuild retention_active_interests: %w", err)
	}
	return nil
}

// ensureNodeColumns adds the kind-0 profile columns (kind-0-profiles
// ticket 03) to a nodes table created by a build predating them --
// same data-preserving PRAGMA convention as ensureNoteColumns.
func ensureNodeColumns(pool *sql.DB) error {
	return ensureColumns(pool, "nodes",
		columnDef{"name", "TEXT NOT NULL DEFAULT ''"},
		columnDef{"avatar_url", "TEXT NOT NULL DEFAULT ''"},
		columnDef{"avatar_cid", "TEXT NOT NULL DEFAULT ''"},
		columnDef{"avatar_sha256", "TEXT NOT NULL DEFAULT ''"},
		columnDef{"website", "TEXT NOT NULL DEFAULT ''"},
		columnDef{"updated_at", "INTEGER NOT NULL DEFAULT 0"},
	)
}

// ensureFeedPoolColumns adds the projection's newer columns to a
// database created by an older build: reposts is the materialized
// spread signal (W2), a data-preserving column addition whose default 0
// is corrected by the next rebuild (the boot rebuild runs after these
// ensures anyway).
func ensureFeedPoolColumns(pool *sql.DB) error {
	return ensureColumns(pool, "feed_pool_posts",
		columnDef{"reposts", "INTEGER NOT NULL DEFAULT 0"},
		// The rater set the 6c bridge-agreement visibility term reads;
		// default '[]' is corrected by the next rebuild.
		columnDef{"rater_pubkeys", "TEXT NOT NULL DEFAULT '[]'"},
	)
}

// ensureWoTEvidenceTables drops legacy wot_self / wot_peers tables that
// still carry the pre-ADR-0039 scalar `score` column, so the schema below
// can recreate them with the (r, w) evidence columns. Unlike the
// data-preserving ensure*Columns migrations, this one throws the old rows
// away deliberately: a scalar trust score is a lossy projection of an
// evidence history that was never recorded anywhere else, so no faithful
// conversion exists — and the app is pre-release, so the honest answer is
// a rebuild. The evidence backfill (subjective-logic ticket 02) replays
// the dev corpus's ratings into fresh rows afterwards.
func ensureWoTEvidenceTables(pool *sql.DB) error {
	for _, table := range []string{"wot_self", "wot_peers"} {
		var scoreCol string
		err := pool.QueryRow(
			"SELECT name FROM pragma_table_info(?) WHERE name='score'", table).Scan(&scoreCol)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			// No legacy column: either the table is fresh (schema below
			// creates it) or already migrated — nothing to do.
		case err != nil:
			return fmt.Errorf("check %s legacy column: %w", table, err)
		default:
			if _, err := pool.Exec("DROP TABLE " + table); err != nil {
				return fmt.Errorf("drop legacy %s: %w", table, err)
			}
		}
	}
	return nil
}

// columnDef is one column ensureColumns can add if missing.
type columnDef struct {
	name    string
	sqlType string
}

// ensureColumns adds any of columns missing from table — a data-preserving
// column addition for a database created by a build predating them, the
// same PRAGMA table_info convention the retired pkg/store's own ensureRawEventColumn
// uses, rather than bumping some schema version and wiping the database.
// A no-op if table doesn't exist yet: schema below creates it with every
// column already.
func ensureColumns(pool schemaDB, table string, columns ...columnDef) error {
	var name string
	switch err := pool.QueryRowContext(context.Background(), "SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name); {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("check %s table: %w", table, err)
	}

	rows, err := pool.QueryContext(context.Background(), "PRAGMA table_info("+table+")")
	if err != nil {
		return fmt.Errorf("table_info(%s): %w", table, err)
	}
	defer rows.Close()
	existing := make(map[string]bool)
	for rows.Next() {
		var cid, notnull, pk int
		var colName, ctype string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &colName, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		existing[colName] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for _, col := range columns {
		if existing[col.name] {
			continue
		}
		if _, err := pool.ExecContext(context.Background(), "ALTER TABLE "+table+" ADD COLUMN "+col.name+" "+col.sqlType); err != nil {
			return fmt.Errorf("add column %s.%s: %w", table, col.name, err)
		}
	}
	return nil
}

// The DSN decoration is driver-specific and lives in the sqlite_dsn_*.go
// build-tag pair: see foreign_keys' per-connection-session semantics in
// dsn_other.go and the ncruces _pragma equivalent in dsn_js.go.

// schemaDB is the common *sql.DB / *sql.Conn surface used by schema
// verification and recovery. Live recovery holds one *sql.Conn across restore
// and every schema step so no queued reader can observe the old snapshot in
// between them.
type schemaDB interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// verifyCoreTables asserts the tables every read path assumes — the
// ones a partial-schema state starves mid-flight (the 16:17 live
// run's search failure). The list is the SQL-layer's load-bearing
// surfaces, not every table: a table only one module reads fails at
// that module with its own error; these are the ones every boot's
// first screen touches.
func verifyCoreTables(pool schemaDB) error {
	for _, table := range []string{
		"notes", "note_tags", "nodes", "ratings", "note_embeddings",
		"feed_pool_posts", "wot_self", "wot_peers", "wot_epoch",
		"tag_alias_declarations", "notes_fts",
	} {
		var name string
		if err := pool.QueryRowContext(
			context.Background(),
			"SELECT name FROM sqlite_master WHERE type IN ('table','view') AND name = ?", table,
		).Scan(&name); err != nil {
			return fmt.Errorf("core table %s missing after schema apply: %w", table, err)
		}
	}
	return nil
}

// ensureTagAliasHistory carries pre-sharing rows forward without inventing a
// wire withdrawal target or a viewer choice. Their old upsert semantics mean
// at most one legacy row per pair and signer exists.
func ensureTagAliasHistory(pool schemaDB) error {
	if err := ensureColumns(pool, "tag_alias_withdrawals", columnDef{"publication_status", "TEXT NOT NULL DEFAULT 'received'"}); err != nil {
		return err
	}
	_, err := pool.ExecContext(context.Background(), `INSERT OR IGNORE INTO tag_alias_declarations
		(event_id, tag_a, tag_b, declarer_pubkey, created_at, publication_status)
		SELECT 'legacy:' || declarer_pubkey || ':' || tag_a || ':' || tag_b,
		       tag_a, tag_b, declarer_pubkey, created_at, 'unpublished'
		FROM tag_aliases`)
	return err
}

type aliasQueryDB interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func newStore(pool *sql.DB, q *db.Queries) *SQLStore {
	s := &SQLStore{pool: pool, q: q}
	s.nodes = &sqlNodeRepo{q: q}
	s.notes = &sqlNoteRepo{pool: pool, q: q}
	s.wot = &sqlWoTRepo{pool: pool, q: q}
	s.ratings = &sqlRatingRepo{pool: pool, q: q, aliasDB: pool}
	s.reposts = &sqlRepostRepo{q: q}
	s.disputes = &sqlDisputeRepo{q: q}
	s.relay = &sqlRelayRepo{q: q}
	s.media = &sqlMediaRepo{pool: pool, q: q}
	s.accounting = &sqlAccountingRepo{pool: pool}
	s.retention = &sqlRetentionRepo{pool: pool}
	s.pins = &sqlPinRepo{pool: pool, q: q}
	s.purge = &sqlCachePurgeRepo{pool: pool}
	s.compaction = &sqlCompactionRepo{pool: pool}
	s.follows = &sqlFollowRepo{pool: pool, q: q}
	s.nodeRelays = &sqlNodeRelayListRepo{pool: pool, q: q}
	s.dms = &sqlDMRepo{q: q}
	s.mutes = &sqlMuteRepo{q: q, pool: pool}
	s.exclusions = &sqlFlaggerExclusionRepo{q: q}
	s.notifs = &sqlNotificationRepo{q: q}
	s.postReads = &sqlPostReadRepo{pool: pool, q: q}
	s.documents = &sqlDocumentRepo{q: q}
	s.settings = &sqlSettingsRepo{q: q}
	s.contribs = &sqlContributionRepo{q: q}
	s.participation = &sqlParticipationRepo{q: q}
	s.requestHistory = &sqlRequestHistoryRepo{q: q}
	s.p2p = &sqlP2PRepo{q: q}
	s.tagActivity = &sqlTagActivityRepo{q: q}
	s.firstSeen = &sqlFirstSeenRepo{q: q}
	s.vouches = &sqlVouchListRepo{q: q}
	s.artifacts = &sqlModerationArtifactRepo{pool: pool, q: q}
	s.pools = &sqlFeedPoolRepo{pool: pool, q: q, kick: make(chan struct{}, 1), wotCache: wot.NewCachedEngine()}
	s.asks = &sqlFeedAskRepo{pool: pool}
	s.notes.pools = s.pools
	s.notes.asks = s.asks
	s.ratings.pools = s.pools
	s.ratings.asks = s.asks
	s.wot.pools = s.pools
	s.follows.pools = s.pools
	s.reposts.pools = s.pools
	return s
}

// newTxStore creates a store scoped to an existing transaction.
// notes.pool, wot.pool, wiki.pool, and follows.pool are nil so their
// own internal transactions reuse the tx's Queries directly instead of
// starting a nested one.
func newTxStore(pool *sql.DB, q *db.Queries, aliasDB aliasQueryDB) *SQLStore {
	s := &SQLStore{pool: pool, q: q}
	s.nodes = &sqlNodeRepo{q: q}
	s.notes = &sqlNoteRepo{pool: nil, q: q}
	s.wot = &sqlWoTRepo{pool: nil, q: q}
	s.ratings = &sqlRatingRepo{pool: nil, q: q, aliasDB: aliasDB}
	s.reposts = &sqlRepostRepo{q: q}
	s.disputes = &sqlDisputeRepo{q: q}
	s.relay = &sqlRelayRepo{q: q}
	s.media = &sqlMediaRepo{pool: nil, q: q}
	s.accounting = &sqlAccountingRepo{pool: nil}
	s.retention = &sqlRetentionRepo{pool: nil}
	s.pins = &sqlPinRepo{pool: nil, q: q}
	s.purge = &sqlCachePurgeRepo{pool: nil}
	s.compaction = &sqlCompactionRepo{pool: nil}
	s.follows = &sqlFollowRepo{pool: nil, q: q}
	s.nodeRelays = &sqlNodeRelayListRepo{pool: nil, q: q}
	s.dms = &sqlDMRepo{q: q}
	s.mutes = &sqlMuteRepo{q: q, pool: nil}
	s.exclusions = &sqlFlaggerExclusionRepo{q: q}
	s.notifs = &sqlNotificationRepo{q: q}
	s.postReads = &sqlPostReadRepo{pool: nil, q: q}
	s.documents = &sqlDocumentRepo{q: q}
	s.settings = &sqlSettingsRepo{q: q}
	s.contribs = &sqlContributionRepo{q: q}
	s.participation = &sqlParticipationRepo{q: q}
	s.requestHistory = &sqlRequestHistoryRepo{q: q}
	s.p2p = &sqlP2PRepo{q: q}
	// tagActivity was the one repo newTxStore never wired: every WithTx
	// scope that reached for TagActivity() got a nil interface and any
	// call nil-derefed. Same wiring as newStore, tx-scoped queries.
	s.tagActivity = &sqlTagActivityRepo{q: q}
	s.firstSeen = &sqlFirstSeenRepo{q: q}
	s.vouches = &sqlVouchListRepo{q: q}
	s.artifacts = &sqlModerationArtifactRepo{pool: nil, q: q}
	s.documents = &sqlDocumentRepo{q: q}
	return s
}

func (s *SQLStore) Nodes() repository.NodeRepository       { return s.nodes }
func (s *SQLStore) Notes() repository.NoteRepository       { return s.notes }
func (s *SQLStore) Previews() repository.PreviewRepository { return s.notes }
func (s *SQLStore) Pins() repository.PinRepository         { return s.pins }
func (s *SQLStore) WoT() repository.WoTRepository          { return s.wot }
func (s *SQLStore) Ratings() repository.RatingRepository   { return s.ratings }
func (s *SQLStore) Reposts() repository.RepostRepository   { return s.reposts }
func (s *SQLStore) Disputes() repository.DisputeRepository { return s.disputes }
func (s *SQLStore) Relay() repository.RelayRepository      { return s.relay }
func (s *SQLStore) Media() repository.MediaRepository      { return s.media }
func (s *SQLStore) StorageAccounting() repository.StorageAccountingRepository {
	return s.accounting
}
func (s *SQLStore) Retention() repository.RetentionRepository { return s.retention }

// SubscriptionWants exposes the notice-subscription want ledger the Backfill
// sweep reconciles against (notification-forwarding ticket 03). The
// composition root wires it through a capability assertion, so test fakes
// that implement repository.Store without it keep compiling.
func (s *SQLStore) SubscriptionWants() network.SubscriptionWantLedger {
	return s.retention
}
func (s *SQLStore) CachePurge() repository.CachePurgeRepository                 { return s.purge }
func (s *SQLStore) DatabaseCompaction() repository.DatabaseCompactionRepository { return s.compaction }

var _ repository.CachePurgeStore = (*SQLStore)(nil)

func (s *SQLStore) SetRetentionController(controller repository.RetentionController) {
	s.retentionController = controller
	s.notes.retention = controller
}
func (s *SQLStore) RetentionController() repository.RetentionController {
	return s.retentionController
}
func (s *SQLStore) Follows() repository.FollowRepository               { return s.follows }
func (s *SQLStore) NodeRelayLists() repository.NodeRelayListRepository { return s.nodeRelays }
func (s *SQLStore) DMs() repository.DMRepository                       { return s.dms }
func (s *SQLStore) Mutes() repository.MuteRepository                   { return s.mutes }

// Verdicts returns the block-and-report ticket 03 verdict set (author
// blocks, tag mutes, per-author tag verdicts), carried by the note
// repository — the gates and purge walks are note-store concerns.
func (s *SQLStore) Verdicts() repository.VerdictRepository { return s.notes }
func (s *SQLStore) FlaggerExclusions() repository.FlaggerExclusionRepository {
	return s.exclusions
}
func (s *SQLStore) Settings() repository.SettingsRepository          { return s.settings }
func (s *SQLStore) Notifications() repository.NotificationRepository { return s.notifs }
func (s *SQLStore) PostReads() repository.PostReadRepository         { return s.postReads }
func (s *SQLStore) Documents() repository.DocumentRepository         { return s.documents }

var _ repository.DocumentStore = (*SQLStore)(nil)

// Contributions returns the contribution ledger (wayfinder ticket 05).
func (s *SQLStore) Contributions() repository.ContributionRepository { return s.contribs }

// Participation returns the participation ledger (relays-as-trackers
// ticket 05): per-day aggregate buckets, the ratios' durable half.
func (s *SQLStore) Participation() repository.ParticipationRepository { return s.participation }

var _ repository.ParticipationStore = (*SQLStore)(nil)

// RequestHistory returns the optional completed standing-request ledger.
// Keeping it outside Store lets module fakes remain small; startBackfill
// discovers this capability on the concrete SQL store.
func (s *SQLStore) RequestHistory() repository.RequestHistoryRepository {
	return s.requestHistory
}

var _ repository.RequestHistoryStore = (*SQLStore)(nil)

// P2P returns the libp2p swarm plane's storage (v2-retirement ticket 03).
func (s *SQLStore) P2P() repository.P2PRepository { return s.p2p }

// TagActivity returns the durable topic-activity atlas
// (network-resilience ticket 02).
func (s *SQLStore) TagActivity() repository.TagActivityRepository { return s.tagActivity }
func (s *SQLStore) FirstSeen() repository.FirstSeenRepository     { return s.firstSeen }

// Vouches returns the vouch-list storage (moderation-standing tickets
// 04/05): one replaceable row per author; the SELF row is the policy.
func (s *SQLStore) Vouches() repository.VouchListRepository  { return s.vouches }
func (s *SQLStore) FeedPools() repository.FeedPoolRepository { return s.pools }
func (s *SQLStore) FeedAsks() repository.FeedAskRepository   { return s.asks }

// ModerationArtifacts returns the optional public signed moderation history
// and current curated-list projection (ADR 0060).
func (s *SQLStore) ModerationArtifacts() repository.ModerationArtifactRepository {
	return s.artifacts
}

var _ repository.ModerationArtifactStore = (*SQLStore)(nil)

// WithTx runs fn inside a single SQLite transaction.
// All repository calls inside fn share the same *sql.Tx via a new db.Queries
// instance — no context embedding needed.
func (s *SQLStore) WithTx(ctx context.Context, fn func(repository.Store) error) error {
	tx, err := s.pool.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	txStore := newTxStore(s.pool, db.New(tx), tx)
	if err := fn(txStore); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

func (s *SQLStore) Close() error {
	s.pools.Close()
	return s.pool.Close()
}

// finishStore carries the plain NewStore path's tail — pool width,
// every ensure* migration, the schema apply, FTS init, and the feed
// pool rebuild — so the mirrored arm (newMirroredStore) runs the exact
// same sequence over its in-memory live database instead of a copy of
// it that could drift. The plain path calls it right after opening its
// pool; the mirrored arm calls it after its restore.
func finishStore(pool *sql.DB, multiConn bool, opts ...StoreOption) (*SQLStore, error) {
	if multiConn {
		pool.SetMaxOpenConns(maxOpenConnections)
	} else {
		pool.SetMaxOpenConns(1)
	}
	// Must run before schema below: schema's CREATE TABLE IF NOT EXISTS is a
	// no-op against a notes table that predates these columns, and the
	// CREATE INDEX on root_id that follows it would then fail outright
	// against that same pre-existing table.
	if err := ensureNoteColumns(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure notes columns: %w", err)
	}
	if err := ensureRelayColumns(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure relays columns: %w", err)
	}
	if err := ensureDMColumns(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure dm columns: %w", err)
	}
	if err := ensureWoTSelfColumns(pool); err != nil {
		return nil, err
	}
	if err := ensureRatingColumns(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure ratings columns: %w", err)
	}
	if err := ensureContributionColumns(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure contribution_ledger columns: %w", err)
	}
	if err := ensureLabelMultiplicityKey(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("rebuild post_labels for value multiplicity: %w", err)
	}
	if err := ensureInterestKinds(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("rebuild retention interests for object kinds: %w", err)
	}
	if err := ensureRetentionInterestScopes(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("rebuild retention_active_interests for notice scopes: %w", err)
	}
	if err := ensureNodeColumns(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure nodes columns: %w", err)
	}
	if err := ensureFeedPoolColumns(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure feed_pool_posts columns: %w", err)
	}
	if err := ensureWoTEvidenceTables(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("rebuild wot tables as evidence: %w", err)
	}
	if err := ensureWoTPeerColumns(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ensure wot_peers columns: %w", err)
	}
	if err := ensureAnnotationOrphanPolicy(context.Background(), pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate annotation orphan policy: %w", err)
	}
	if _, err := pool.Exec(schema); err != nil {
		pool.Close()
		return nil, fmt.Errorf("apply schema: %w", err)
	}
	if err := ensureTagAliasHistory(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("migrate tag alias history: %w", err)
	}
	if err := ensureFullTextSearch(pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("initialize full-text search: %w", err)
	}
	// The core-tables verification (the 16:17 live run: a fresh wasm
	// account's search died with "no such table: nodes"/"note_tags"
	// while feeds on the SAME store read fine — a partial schema state
	// the exec's own lack of error cannot explain, and a reload
	// healed). It runs here — after the schema exec AND the FTS init,
	// whose virtual tables are created outside schema.sql — and every
	// table the read paths assume must exist. A missing one re-runs
	// the schema exec plus the FTS init once (both idempotent) and
	// verifies again before the store is handed to any caller. A
	// second failure is fatal: an unusable schema must not boot.
	if verr := verifyCoreTables(pool); verr != nil {
		if _, reerr := pool.Exec(schema); reerr != nil {
			pool.Close()
			return nil, fmt.Errorf("apply schema (retry): %w", reerr)
		}
		if ferr := ensureFullTextSearch(pool); ferr != nil {
			pool.Close()
			return nil, fmt.Errorf("initialize full-text search (retry): %w", ferr)
		}
		if verr := verifyCoreTables(pool); verr != nil {
			pool.Close()
			return nil, fmt.Errorf("schema verification after retry: %w", verr)
		}
	}
	st := newStore(pool, db.New(pool))
	for _, opt := range opts {
		opt(st)
	}
	// The drain stands down for foreground ops with the same predicate
	// the mirror checkpoint uses (package-level because the option
	// lands before newMirroredStore builds the plane), plus the same
	// post-op quiet window the retention gate holds.
	st.pools.waitGate = waitGate
	st.pools.lastOpEnd = lastForegroundOpEnd
	if err := st.pools.Rebuild(context.Background()); err != nil {
		pool.Close()
		return nil, fmt.Errorf("rebuild materialized feed pools: %w", err)
	}
	return st, nil
}
