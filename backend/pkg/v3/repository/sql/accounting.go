package sql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

type sqlAccountingRepo struct {
	pool *sql.DB
}

type accountingFile struct {
	path     string
	optional bool
}

func availableBytes(v int64) repository.ByteMeasurement {
	return repository.ByteMeasurement{State: repository.MeasurementAvailable, Bytes: &v}
}

func unavailableBytes(reason string) repository.ByteMeasurement {
	return repository.ByteMeasurement{State: repository.MeasurementUnavailable, Reason: reason}
}

func availableInt(v int64) repository.IntMeasurement {
	return repository.IntMeasurement{State: repository.MeasurementAvailable, Value: &v}
}

func unavailableInt(reason string) repository.IntMeasurement {
	return repository.IntMeasurement{State: repository.MeasurementUnavailable, Reason: reason}
}

func measureFiles(files []accountingFile) repository.ByteMeasurement {
	if !platformFileMeasurementsSupported() {
		return unavailableBytes("browser OPFS/IndexedDB file sizes are not exposed by the active storage driver")
	}
	unique := make(map[string]bool, len(files))
	for _, file := range files {
		if file.path != "" {
			unique[file.path] = unique[file.path] || file.optional
		}
	}
	if len(unique) == 0 {
		return availableBytes(0)
	}
	var total int64
	missing := 0
	unsupported := 0
	var reason string
	for path, optional := range unique {
		size, supported, err := platformFileSize(path)
		if !supported {
			unsupported++
			reason = err.Error()
			continue
		}
		if err != nil {
			if optional && errors.Is(err, fs.ErrNotExist) {
				continue
			}
			missing++
			if reason == "" {
				reason = "one or more known files could not be measured"
			}
			continue
		}
		total += size
	}
	switch {
	case unsupported+missing == 0:
		return availableBytes(total)
	case total == 0 && unsupported+missing > 0:
		return repository.ByteMeasurement{State: repository.MeasurementUnavailable, Missing: missing, Reason: reason}
	default:
		return repository.ByteMeasurement{State: repository.MeasurementPartial, Bytes: &total, Missing: missing, Reason: reason}
	}
}

func combineFileMeasurements(measurements ...repository.ByteMeasurement) repository.ByteMeasurement {
	var total int64
	missing := 0
	partial := false
	reasons := make([]string, 0)
	for _, measurement := range measurements {
		if measurement.Bytes != nil {
			total += *measurement.Bytes
		}
		missing += measurement.Missing
		if measurement.State != repository.MeasurementAvailable {
			partial = true
			if measurement.Reason != "" {
				reasons = append(reasons, measurement.Reason)
			}
		}
	}
	if !partial {
		return availableBytes(total)
	}
	if total == 0 {
		return repository.ByteMeasurement{State: repository.MeasurementUnavailable, Missing: missing, Reason: strings.Join(reasons, "; ")}
	}
	return repository.ByteMeasurement{State: repository.MeasurementPartial, Bytes: &total, Missing: missing, Reason: strings.Join(reasons, "; ")}
}

func (r *sqlAccountingRepo) databaseUsage(ctx context.Context) (repository.DatabasePhysicalUsage, []accountingFile, error) {
	usage := repository.DatabasePhysicalUsage{}
	var mainPath string
	var seq int
	var name string
	if err := r.pool.QueryRowContext(ctx, `PRAGMA database_list`).Scan(&seq, &name, &mainPath); err != nil {
		return usage, nil, fmt.Errorf("storage accounting: database list: %w", err)
	}
	files := []accountingFile{}
	if mainPath != "" {
		usage.FileBytes = measureFiles([]accountingFile{{path: mainPath}})
		files = append(files,
			accountingFile{path: mainPath},
			accountingFile{path: mainPath + "-wal", optional: true},
			accountingFile{path: mainPath + "-shm", optional: true})
		usage.WALBytes = measureFiles([]accountingFile{{path: mainPath + "-wal", optional: true}})
		usage.SHMBytes = measureFiles([]accountingFile{{path: mainPath + "-shm", optional: true}})
	} else {
		reason := "in-memory or opaque SQLite databases have no measurable database/WAL/SHM files"
		usage.FileBytes = unavailableBytes(reason)
		usage.WALBytes = unavailableBytes(reason)
		usage.SHMBytes = unavailableBytes(reason)
	}
	usage.TempBytes = unavailableBytes("SQLite temporary storage has no enumerable file inventory on this connection")
	var pageSize, pageCount, freePages int64
	if err := r.pool.QueryRowContext(ctx, `PRAGMA page_size`).Scan(&pageSize); err != nil {
		return usage, files, fmt.Errorf("storage accounting: page size: %w", err)
	}
	if err := r.pool.QueryRowContext(ctx, `PRAGMA page_count`).Scan(&pageCount); err != nil {
		return usage, files, fmt.Errorf("storage accounting: page count: %w", err)
	}
	if err := r.pool.QueryRowContext(ctx, `PRAGMA freelist_count`).Scan(&freePages); err != nil {
		return usage, files, fmt.Errorf("storage accounting: freelist count: %w", err)
	}
	usage.PageSize = availableInt(pageSize)
	usage.PageCount = availableInt(pageCount)
	usage.FreelistPages = availableInt(freePages)
	usage.FreelistBytes = availableBytes(pageSize * freePages)

	rows, err := r.pool.QueryContext(ctx, `SELECT name, count(*) FROM dbstat GROUP BY name`)
	if err != nil {
		reason := "SQLite dbstat virtual table is unavailable"
		usage.IndexPages = unavailableInt(reason)
		usage.TableAndOtherPages = unavailableInt(reason)
		return usage, files, nil
	}
	type dbstatRow struct {
		name  string
		pages int64
	}
	dbstatRows := make([]dbstatRow, 0)
	for rows.Next() {
		var row dbstatRow
		if err := rows.Scan(&row.name, &row.pages); err != nil {
			rows.Close()
			return usage, files, fmt.Errorf("storage accounting: dbstat: %w", err)
		}
		dbstatRows = append(dbstatRows, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return usage, files, fmt.Errorf("storage accounting: dbstat rows: %w", err)
	}
	rows.Close()
	var indexPages int64
	for _, row := range dbstatRows {
		var objectType string
		err := r.pool.QueryRowContext(ctx, `SELECT type FROM sqlite_master WHERE name = ?`, row.name).Scan(&objectType)
		if errors.Is(err, sql.ErrNoRows) {
			objectType = ""
		} else if err != nil {
			return usage, files, fmt.Errorf("storage accounting: dbstat object type: %w", err)
		}
		if objectType == "index" || strings.HasPrefix(row.name, "sqlite_autoindex_") {
			indexPages += row.pages
		}
	}
	usage.IndexPages = availableInt(indexPages)
	contentPages := pageCount - freePages - indexPages
	if contentPages < 0 {
		contentPages = 0
	}
	usage.TableAndOtherPages = availableInt(contentPages)
	return usage, files, nil
}

func (r *sqlAccountingRepo) loadNotes(ctx context.Context, self string) ([]repository.LogicalObject, error) {
	rows, err := r.pool.QueryContext(ctx, `SELECT rowid, id, kind, author_pubkey, timestamp,
COALESCE((SELECT read_at FROM post_reads pr WHERE pr.note_id = notes.id), 0),
CASE WHEN raw_event IS NOT NULL THEN length(raw_event) ELSE length(content) END,
CASE WHEN author_pubkey = ? OR discovered != 0
OR EXISTS (SELECT 1 FROM ratings p WHERE p.post_id = notes.id AND p.rater_pubkey = ?)
OR EXISTS (SELECT 1 FROM post_reposts p WHERE p.post_id = notes.id AND p.reposter_pubkey = ?)
OR EXISTS (SELECT 1 FROM notes own WHERE own.root_id = notes.id AND own.author_pubkey = ?)
OR EXISTS (SELECT 1 FROM post_labels p WHERE p.post_id = notes.id AND p.labeler_pubkey = ?)
OR EXISTS (SELECT 1 FROM post_wiki_context p WHERE p.post_id = notes.id AND p.attacher_pubkey = ?)
OR EXISTS (SELECT 1 FROM tag_disputes p WHERE p.post_id = notes.id AND p.disputer_pubkey = ?)
OR EXISTS (SELECT 1 FROM check_votes p WHERE p.post_id = notes.id AND p.voter_pubkey = ?)
OR EXISTS (SELECT 1 FROM flag_votes p WHERE p.post_id = notes.id AND p.voter_pubkey = ?)
OR EXISTS (SELECT 1 FROM post_reads p WHERE p.note_id = notes.id) THEN 1 ELSE 0 END
FROM notes`, self, self, self, self, self, self, self, self, self)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := make(map[string]int)
	objects := make([]repository.LogicalObject, 0)
	for rows.Next() {
		var id string
		var kind int
		var object repository.LogicalObject
		var protected int
		if err := rows.Scan(&object.RowID, &id, &kind, &object.Author, &object.AuthoredAt, &object.LastAccess, &object.ContentBytes, &protected); err != nil {
			return nil, err
		}
		object.Kind = "note:kind-" + strconv.Itoa(kind)
		object.ObjectID = object.Kind + ":" + id
		object.SourceTable = "notes"
		object.Protected = object.Author == self || protected != 0
		objects = append(objects, object)
		byID[id] = len(objects) - 1
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	tags, err := r.pool.QueryContext(ctx, `SELECT note_id, tag FROM note_tags`)
	if err != nil {
		return nil, err
	}
	defer tags.Close()
	for tags.Next() {
		var id, tag string
		if err := tags.Scan(&id, &tag); err != nil {
			return nil, err
		}
		if index, ok := byID[id]; ok {
			objects[index].Tags = append(objects[index].Tags, tag)
		}
	}
	if err := tags.Err(); err != nil {
		return nil, err
	}
	// Object memberships (the objects feature): the note_urls junction
	// and the media module's attachment evidence, scope-prefixed so a
	// subscribed object protects its carriers exactly like a subscribed
	// tag does. Ghost media rows (evidence outliving its note) drop out
	// on the byID lookup, the same cleanup the census join gives.
	links, err := r.pool.QueryContext(ctx, `SELECT note_id, url FROM note_urls`)
	if err != nil {
		return nil, err
	}
	defer links.Close()
	for links.Next() {
		var id, link string
		if err := links.Scan(&id, &link); err != nil {
			return nil, err
		}
		if index, ok := byID[id]; ok {
			objects[index].Objects = append(objects[index].Objects, "url:"+link)
		}
	}
	if err := links.Err(); err != nil {
		return nil, err
	}
	hashes, err := r.pool.QueryContext(ctx, `SELECT reference_id, sha256 FROM media_attachments WHERE sha256 != ''`)
	if err != nil {
		return nil, err
	}
	defer hashes.Close()
	for hashes.Next() {
		var id, hash string
		if err := hashes.Scan(&id, &hash); err != nil {
			return nil, err
		}
		if index, ok := byID[id]; ok {
			objects[index].Objects = append(objects[index].Objects, "sha256:"+hash)
		}
	}
	return objects, hashes.Err()
}

func (r *sqlAccountingRepo) loadWiki(ctx context.Context, self string) ([]repository.LogicalObject, error) {
	rows, err := r.pool.QueryContext(ctx, `SELECT rowid, id, author_pubkey, created_at,
CASE WHEN raw_event IS NOT NULL THEN length(raw_event) ELSE length(title) + length(content) END,
CASE WHEN author_pubkey = ?
OR EXISTS (SELECT 1 FROM notes own WHERE own.root_id = wiki_revisions.id AND own.author_pubkey = ?)
OR EXISTS (SELECT 1 FROM wiki_endorsements own WHERE own.revision_id = wiki_revisions.id AND own.labeler_pubkey = ?)
OR EXISTS (SELECT 1 FROM post_wiki_context own WHERE own.revision_id = wiki_revisions.id AND own.attacher_pubkey = ?)
OR EXISTS (SELECT 1 FROM wiki_merge_requests own WHERE (own.base_revision_id = wiki_revisions.id OR own.proposed_revision_id = wiki_revisions.id) AND own.proposer_pubkey = ?)
OR EXISTS (SELECT 1 FROM wiki_reads own WHERE own.author_pubkey = wiki_revisions.author_pubkey AND own.d_tag = wiki_revisions.d_tag)
OR EXISTS (SELECT 1 FROM wiki_library own WHERE own.author_pubkey = wiki_revisions.author_pubkey AND own.d_tag = wiki_revisions.d_tag) THEN 1 ELSE 0 END
FROM wiki_revisions`, self, self, self, self, self)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := make(map[string]int)
	objects := make([]repository.LogicalObject, 0)
	for rows.Next() {
		var id string
		var object repository.LogicalObject
		var protected int
		object.Kind = "wiki:revision"
		object.SourceTable = "wiki_revisions"
		if err := rows.Scan(&object.RowID, &id, &object.Author, &object.AuthoredAt, &object.ContentBytes, &protected); err != nil {
			return nil, err
		}
		object.ObjectID = object.Kind + ":" + id
		object.Protected = object.Author == self || protected != 0
		objects = append(objects, object)
		byID[id] = len(objects) - 1
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	tags, err := r.pool.QueryContext(ctx, `SELECT revision_id, tag FROM wiki_revision_tags`)
	if err != nil {
		return nil, err
	}
	defer tags.Close()
	for tags.Next() {
		var id, tag string
		if err := tags.Scan(&id, &tag); err != nil {
			return nil, err
		}
		if index, ok := byID[id]; ok {
			objects[index].Tags = append(objects[index].Tags, tag)
		}
	}
	return objects, tags.Err()
}

type logicalQuery struct {
	kind  string
	table string
	sql   string
}

func (r *sqlAccountingRepo) loadLogicalRows(ctx context.Context, self string) ([]repository.LogicalObject, error) {
	queries := []logicalQuery{
		{kind: "rating", table: "ratings", sql: `SELECT rowid, rater_pubkey, created_at, 0 FROM ratings`},
		{kind: "label:post", table: "post_labels", sql: `SELECT rowid, labeler_pubkey, created_at, length(value) + length(reason) FROM post_labels`},
		{kind: "label:person", table: "person_labels", sql: `SELECT rowid, labeler_pubkey, created_at, length(value) + length(reason) FROM person_labels`},
		{kind: "label:media", table: "media_labels", sql: `SELECT rowid, labeler_pubkey, created_at, length(value) + length(reason) FROM media_labels`},
		{kind: "repost", table: "post_reposts", sql: `SELECT rowid, reposter_pubkey, created_at, 0 FROM post_reposts`},
		{kind: "wiki:merge-request", table: "wiki_merge_requests", sql: `SELECT rowid, proposer_pubkey, created_at, 0 FROM wiki_merge_requests`},
		{kind: "wiki:merge-response", table: "wiki_merge_responses", sql: `SELECT rowid, responder_pubkey, created_at, 0 FROM wiki_merge_responses`},
		{kind: "wiki:endorsement", table: "wiki_endorsements", sql: `SELECT rowid, labeler_pubkey, created_at, length(reason) FROM wiki_endorsements`},
		{kind: "wiki:resolution", table: "wiki_resolutions", sql: `SELECT rowid, resolver_pubkey, resolved_at, 0 FROM wiki_resolutions`},
		{kind: "wiki:context", table: "post_wiki_context", sql: `SELECT rowid, attacher_pubkey, attached_at, 0 FROM post_wiki_context`},
		{kind: "check-vote", table: "check_votes", sql: `SELECT rowid, voter_pubkey, created_at, 0 FROM check_votes`},
		{kind: "flag-vote", table: "flag_votes", sql: `SELECT rowid, voter_pubkey, created_at, 0 FROM flag_votes`},
		{kind: "dm", table: "dm_messages", sql: `SELECT rowid, author, created_at, length(content) FROM dm_messages`},
	}
	objects := make([]repository.LogicalObject, 0)
	for _, query := range queries {
		rows, err := r.pool.QueryContext(ctx, query.sql)
		if err != nil {
			return nil, fmt.Errorf("storage accounting: %s: %w", query.kind, err)
		}
		for rows.Next() {
			object := repository.LogicalObject{Kind: query.kind, SourceTable: query.table}
			if err := rows.Scan(&object.RowID, &object.Author, &object.AuthoredAt, &object.ContentBytes); err != nil {
				rows.Close()
				return nil, err
			}
			object.ObjectID = query.kind + ":" + strconv.Itoa(len(objects))
			object.Protected = object.Author == self || query.kind == "dm"
			objects = append(objects, object)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return objects, nil
}

// Alias choices are protected state, and the signed declaration/withdrawal
// evidence needed to interpret each choice remains protected with it even when
// its signer is foreign. Other foreign declarations remain refetchable cache.
func (r *sqlAccountingRepo) loadAliasAccounting(ctx context.Context, self string) ([]repository.LogicalObject, error) {
	objects := make([]repository.LogicalObject, 0)
	repairRows, err := r.pool.QueryContext(ctx, `SELECT rowid, post_id || ':' || tag || ':' || disputer_pubkey,
disputer_pubkey, created_at, length(tag), tag FROM tag_disputes`)
	if err != nil {
		return nil, fmt.Errorf("storage accounting: tag repairs: %w", err)
	}
	for repairRows.Next() {
		var id, tag string
		object := repository.LogicalObject{Kind: "declaration:tag-repair", SourceTable: "tag_disputes"}
		if err := repairRows.Scan(&object.RowID, &id, &object.Author, &object.AuthoredAt, &object.ContentBytes, &tag); err != nil {
			repairRows.Close()
			return nil, err
		}
		object.ObjectID = object.Kind + ":" + id
		object.Tags = []string{tag}
		object.Protected = object.Author == self
		objects = append(objects, object)
	}
	if err := repairRows.Err(); err != nil {
		repairRows.Close()
		return nil, err
	}
	repairRows.Close()
	legacyRows, err := r.pool.QueryContext(ctx, `SELECT rowid, tag_a || ':' || tag_b || ':' || declarer_pubkey,
declarer_pubkey, created_at, length(tag_a) + length(tag_b), tag_a, tag_b FROM tag_aliases`)
	if err != nil {
		return nil, fmt.Errorf("storage accounting: legacy aliases: %w", err)
	}
	for legacyRows.Next() {
		var id, tagA, tagB string
		object := repository.LogicalObject{Kind: "declaration:alias-legacy", SourceTable: "tag_aliases"}
		if err := legacyRows.Scan(&object.RowID, &id, &object.Author, &object.AuthoredAt, &object.ContentBytes, &tagA, &tagB); err != nil {
			legacyRows.Close()
			return nil, err
		}
		object.ObjectID = object.Kind + ":" + id
		object.Tags = []string{tagA, tagB}
		object.Protected = object.Author == self
		objects = append(objects, object)
	}
	if err := legacyRows.Err(); err != nil {
		legacyRows.Close()
		return nil, err
	}
	legacyRows.Close()
	rows, err := r.pool.QueryContext(ctx, `SELECT d.rowid, d.event_id, d.declarer_pubkey, d.created_at,
length(d.tag_a) + length(d.tag_b), d.tag_a, d.tag_b,
CASE WHEN EXISTS (SELECT 1 FROM tag_alias_local_states s WHERE s.event_id = d.event_id) THEN 1 ELSE 0 END
FROM tag_alias_declarations d`)
	if err != nil {
		return nil, fmt.Errorf("storage accounting: alias declarations: %w", err)
	}
	for rows.Next() {
		var id, tagA, tagB string
		var chosen int
		object := repository.LogicalObject{Kind: "declaration:alias", SourceTable: "tag_alias_declarations"}
		if err := rows.Scan(&object.RowID, &id, &object.Author, &object.AuthoredAt, &object.ContentBytes, &tagA, &tagB, &chosen); err != nil {
			rows.Close()
			return nil, err
		}
		object.ObjectID = object.Kind + ":" + id
		object.Tags = []string{tagA, tagB}
		object.Protected = object.Author == self || chosen != 0
		objects = append(objects, object)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	withdrawals, err := r.pool.QueryContext(ctx, `SELECT w.rowid, w.event_id, w.withdrawer_pubkey, w.created_at,
length(w.tag_a) + length(w.tag_b), w.tag_a, w.tag_b,
CASE WHEN EXISTS (SELECT 1 FROM tag_alias_local_states s WHERE s.event_id = w.original_event_id) THEN 1 ELSE 0 END
FROM tag_alias_withdrawals w`)
	if err != nil {
		return nil, fmt.Errorf("storage accounting: alias withdrawals: %w", err)
	}
	defer withdrawals.Close()
	for withdrawals.Next() {
		var id, tagA, tagB string
		var chosen int
		object := repository.LogicalObject{Kind: "declaration:alias-withdrawal", SourceTable: "tag_alias_withdrawals"}
		if err := withdrawals.Scan(&object.RowID, &id, &object.Author, &object.AuthoredAt, &object.ContentBytes, &tagA, &tagB, &chosen); err != nil {
			return nil, err
		}
		object.ObjectID = object.Kind + ":" + id
		object.Tags = []string{tagA, tagB}
		object.Protected = object.Author == self || chosen != 0
		objects = append(objects, object)
	}
	return objects, withdrawals.Err()
}

func (r *sqlAccountingRepo) protectedState(ctx context.Context) ([]repository.ProtectedState, error) {
	type descriptor struct {
		kind, table, bytes, includes string
	}
	descriptors := []descriptor{
		{"read-state:posts", "post_reads", "0", "local post-read timestamps"},
		{"read-state:wiki", "wiki_reads", "0", "local article-read timestamps"},
		{"curated:wiki-library", "wiki_library", "0", "saved article coordinates"},
		{"curated:wiki-mutes", "wiki_mutes", "0", "local wiki visibility choices"},
		{"settings", "settings", "0", "local settings values are neither serialized nor disclosed"},
		{"curated:blocked-tags", "blocked_tags", "0", "local tag verdicts"},
		{"curated:blocked-people", "blocked_people", "0", "local person verdicts"},
		{"evidence:blocked-tag-tombstones", "note_tombstones", "0", "evidence explaining locally withheld roots"},
		{"curated:alias-local-state", "tag_alias_local_states", "0", "accepted/dismissed/removed alias choices and undo evidence"},
		{"curated:alias-displays", "tag_alias_displays", "length(replacement)", "local display replacement keyed by exact group membership"},
		{"curated:follow-edges", "follow_edges", "0", "current follow declarations"},
		{"curated:follow-versions", "follow_lists", "0", "replaceable follow-list version evidence"},
		{"curated:relays", "relays", "0", "explicit relay choices"},
		{"local:notifications", "notifications", "length(payload)", "account-local notification records"},
		{"trust:self", "wot_self", "0", "local subjective-trust evidence"},
		{"device:p2p-identity", "p2p_identity", "0", "device public peer identity and private-key envelope location; secret columns are never selected"},
	}
	shared := unavailableBytes("protected records share SQLite data/index pages; per-row physical allocation is unavailable")
	states := make([]repository.ProtectedState, 0, len(descriptors))
	for _, item := range descriptors {
		var count int64
		var bytes int64
		query := fmt.Sprintf(`SELECT count(*), COALESCE(SUM(%s), 0) FROM %s`, item.bytes, item.table)
		if err := r.pool.QueryRowContext(ctx, query).Scan(&count, &bytes); err != nil {
			return nil, fmt.Errorf("storage accounting: protected %s: %w", item.kind, err)
		}
		states = append(states, repository.ProtectedState{Kind: item.kind, ObjectCount: count, LogicalBytes: bytes, PhysicalBytes: shared, Includes: item.includes})
	}
	return states, nil
}

func (r *sqlAccountingRepo) rebuildable(ctx context.Context) ([]repository.RebuildableArtifact, error) {
	shared := unavailableBytes("derived rows share SQLite pages; physical allocation is reported by database/index measurements instead")
	rows := make([]repository.RebuildableArtifact, 0, 4)
	var count, bytes int64
	if err := r.pool.QueryRowContext(ctx, `SELECT count(*), COALESCE(SUM(length(vector)), 0) FROM note_embeddings`).Scan(&count, &bytes); err != nil {
		return nil, err
	}
	rows = append(rows, repository.RebuildableArtifact{Kind: "note-embeddings", ObjectCount: count, LogicalBytes: bytes, LogicalBytesKnown: true, PhysicalBytes: shared, RebuildSource: "embedding model over held notes"})
	if err := r.pool.QueryRowContext(ctx, `SELECT count(*) FROM co_ratings`).Scan(&count); err != nil {
		return nil, err
	}
	rows = append(rows, repository.RebuildableArtifact{Kind: "co-ratings", ObjectCount: count, LogicalBytesKnown: true, PhysicalBytes: shared, RebuildSource: "ratings"})
	for _, table := range []string{"notes_fts", "wiki_revisions_fts"} {
		if err := r.pool.QueryRowContext(ctx, `SELECT count(*) FROM `+table).Scan(&count); err != nil {
			return nil, err
		}
		rows = append(rows, repository.RebuildableArtifact{Kind: table, ObjectCount: count, PhysicalBytes: shared, RebuildSource: "signed note/wiki content"})
	}
	return rows, nil
}

func (r *sqlAccountingRepo) orphans(ctx context.Context, self string) ([]repository.OrphanAnnotation, error) {
	queries := []struct {
		kind, table, sql string
	}{
		{"orphan:comment", "notes", `SELECT n.rowid, id, author_pubkey, timestamp, CASE WHEN raw_event IS NOT NULL THEN length(raw_event) ELSE length(content) END FROM notes n WHERE kind = 1111 AND root_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM notes root WHERE root.id = n.root_id) AND NOT EXISTS (SELECT 1 FROM wiki_revisions root WHERE root.id = n.root_id)`},
		{"orphan:post-label", "post_labels", `SELECT l.rowid, post_id || ':' || labeler_pubkey || ':' || namespace || ':' || value, labeler_pubkey, l.created_at, length(value) + length(reason) FROM post_labels l WHERE NOT EXISTS (SELECT 1 FROM notes n WHERE n.id = l.post_id)`},
		{"orphan:rating", "ratings", `SELECT a.rowid, a.post_id || ':' || a.rater_pubkey, a.rater_pubkey, a.created_at, 0 FROM ratings a WHERE NOT EXISTS (SELECT 1 FROM notes n WHERE n.id = a.post_id)`},
		{"orphan:tag-repair", "tag_disputes", `SELECT d.rowid, d.post_id || ':' || d.tag || ':' || d.disputer_pubkey, d.disputer_pubkey, d.created_at, length(d.tag) FROM tag_disputes d WHERE NOT EXISTS (SELECT 1 FROM notes n WHERE n.id = d.post_id)`},
		{"orphan:wiki-merge-request", "wiki_merge_requests", `SELECT m.rowid, m.id, m.proposer_pubkey, m.created_at, 0 FROM wiki_merge_requests m WHERE NOT EXISTS (SELECT 1 FROM wiki_revisions w WHERE w.id = m.base_revision_id) OR NOT EXISTS (SELECT 1 FROM wiki_revisions w WHERE w.id = m.proposed_revision_id)`},
		{"orphan:wiki-merge-response", "wiki_merge_responses", `SELECT r.rowid, r.merge_request_id || ':' || r.responder_pubkey, r.responder_pubkey, r.created_at, 0 FROM wiki_merge_responses r WHERE NOT EXISTS (SELECT 1 FROM wiki_merge_requests m WHERE m.id = r.merge_request_id)`},
		{"orphan:media-label", "media_labels", `SELECT l.rowid, sha256 || ':' || labeler_pubkey || ':' || namespace || ':' || value, labeler_pubkey, l.created_at, length(value) + length(reason) FROM media_labels l WHERE NOT EXISTS (SELECT 1 FROM media_blobs m WHERE m.sha256 = l.sha256)`},
		{"orphan:wiki-endorsement", "wiki_endorsements", `SELECT e.rowid, revision_id || ':' || labeler_pubkey, labeler_pubkey, e.created_at, length(reason) FROM wiki_endorsements e WHERE NOT EXISTS (SELECT 1 FROM wiki_revisions w WHERE w.id = e.revision_id)`},
		{"orphan:post-wiki-context", "post_wiki_context", `SELECT c.rowid, post_id || ':' || attacher_pubkey, attacher_pubkey, c.attached_at, 0 FROM post_wiki_context c WHERE NOT EXISTS (SELECT 1 FROM notes n WHERE n.id = c.post_id) OR NOT EXISTS (SELECT 1 FROM wiki_revisions w WHERE w.id = c.revision_id)`},
	}
	orphans := make([]repository.OrphanAnnotation, 0)
	for _, query := range queries {
		rows, err := r.pool.QueryContext(ctx, query.sql)
		if err != nil {
			return nil, fmt.Errorf("storage accounting: %s: %w", query.kind, err)
		}
		for rows.Next() {
			item := repository.OrphanAnnotation{Kind: query.kind, SourceTable: query.table, MissingRoot: true, RootState: "missing-locally", NetworkState: "unknown"}
			if err := rows.Scan(&item.RowID, &item.ReferenceID, &item.Author, &item.AuthoredAt, &item.LogicalBytes); err != nil {
				rows.Close()
				return nil, err
			}
			item.Protected = item.Author == self
			orphans = append(orphans, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return orphans, nil
}

func (r *sqlAccountingRepo) loadMedia(ctx context.Context, dataDir string) ([]repository.MediaObject, repository.MediaPhysicalUsage, []accountingFile, error) {
	objects := make([]repository.MediaObject, 0)
	rows, err := r.pool.QueryContext(ctx, `SELECT cid, sha256, data_path, size_bytes, pinned, last_access FROM media_blobs ORDER BY sha256, cid`)
	if err != nil {
		return nil, repository.MediaPhysicalUsage{}, nil, err
	}
	defer rows.Close()
	payloads := make([]accountingFile, 0)
	bySHA := make(map[string]int)
	byCID := make(map[string]int)
	for rows.Next() {
		var path string
		var pinned int
		object := repository.MediaObject{}
		if err := rows.Scan(&object.CID, &object.SHA256, &path, &object.LogicalSize, &pinned, &object.LastAccess); err != nil {
			return nil, repository.MediaPhysicalUsage{}, nil, err
		}
		object.Pinned = pinned != 0
		index := len(objects)
		objects = append(objects, object)
		bySHA[object.SHA256] = index
		byCID[object.CID] = index
		payloads = append(payloads, accountingFile{path: path})
	}
	if err := rows.Err(); err != nil {
		return nil, repository.MediaPhysicalUsage{}, nil, err
	}
	physical := repository.MediaPhysicalUsage{}
	physical.PayloadBytes = measureFiles(payloads)
	for i, payload := range payloads {
		size, supported, err := platformFileSize(payload.path)
		if supported && err == nil {
			objects[i].ActualBytes = &size
		}
	}

	attachmentRows, err := r.pool.QueryContext(ctx, `SELECT reference_id, sha256, cid, author_pubkey, tags_json, created_at FROM media_attachments ORDER BY reference_id, sha256`)
	if err != nil {
		return nil, physical, nil, err
	}
	defer attachmentRows.Close()
	for attachmentRows.Next() {
		var ref repository.MediaReference
		var sha256, cid, tagsJSON string
		if err := attachmentRows.Scan(&ref.ReferenceID, &sha256, &cid, &ref.Author, &tagsJSON, &ref.AuthoredAt); err != nil {
			return nil, physical, nil, err
		}
		if err := json.Unmarshal([]byte(tagsJSON), &ref.Tags); err != nil {
			return nil, physical, nil, fmt.Errorf("storage accounting: attachment tags: %w", err)
		}
		index, found := bySHA[sha256]
		if !found {
			index, found = byCID[cid]
		}
		if found {
			objects[index].References = append(objects[index].References, ref)
		}
	}
	if err := attachmentRows.Err(); err != nil {
		return nil, physical, nil, err
	}

	chunkRoots := make(map[string]map[string]struct{})
	chunkRows, err := r.pool.QueryContext(ctx, `SELECT root_cid, chunk_cid FROM media_chunk_references`)
	if err != nil {
		return nil, physical, nil, err
	}
	defer chunkRows.Close()
	for chunkRows.Next() {
		var root, chunk string
		if err := chunkRows.Scan(&root, &chunk); err != nil {
			return nil, physical, nil, err
		}
		if chunkRoots[chunk] == nil {
			chunkRoots[chunk] = map[string]struct{}{}
		}
		chunkRoots[chunk][root] = struct{}{}
	}
	if err := chunkRows.Err(); err != nil {
		return nil, physical, nil, err
	}
	blockRows, err := r.pool.QueryContext(ctx, `SELECT cid, data_path FROM p2p_block`)
	if err != nil {
		return nil, physical, nil, err
	}
	defer blockRows.Close()
	chunks := map[string]accountingFile{}
	for blockRows.Next() {
		var cid, path string
		if err := blockRows.Scan(&cid, &path); err != nil {
			return nil, physical, nil, err
		}
		chunks[cid] = accountingFile{path: path}
	}
	if err := blockRows.Err(); err != nil {
		return nil, physical, nil, err
	}
	shared := make([]accountingFile, 0)
	unshared := make([]accountingFile, 0)
	manifests := make([]accountingFile, 0)
	for chunk, roots := range chunkRoots {
		file, ok := chunks[chunk]
		if !ok && dataDir != "" {
			file = accountingFile{path: filepath.Join(dataDir, "media", "blocks", chunk)}
		}
		if len(roots) > 1 {
			shared = append(shared, file)
		} else {
			unshared = append(unshared, file)
		}
		for root := range roots {
			if dataDir != "" {
				manifests = append(manifests, accountingFile{path: filepath.Join(dataDir, "media", "chunks", root, "manifest.json")})
			}
		}
	}
	for cid, file := range chunks {
		if _, referenced := chunkRoots[cid]; !referenced {
			unshared = append(unshared, file)
		}
	}
	physical.SharedChunkBytes = measureFiles(shared)
	physical.UnsharedChunkBytes = measureFiles(unshared)
	physical.ManifestBytes = measureFiles(manifests)
	pinned := make([]accountingFile, 0)
	unpinned := make([]accountingFile, 0)
	for i, object := range objects {
		if object.Pinned {
			pinned = append(pinned, payloads[i])
		} else {
			unpinned = append(unpinned, payloads[i])
		}
	}
	physical.PinnedPayloadBytes = measureFiles(pinned)
	physical.UnpinnedPayloadBytes = measureFiles(unpinned)
	files := append(payloads, shared...)
	files = append(files, unshared...)
	files = append(files, manifests...)
	return objects, physical, files, nil
}

func (r *sqlAccountingRepo) Snapshot(ctx context.Context, scope repository.AccountingScope) (repository.StorageSnapshot, error) {
	if r.pool == nil {
		return repository.StorageSnapshot{}, fmt.Errorf("storage accounting: no database connection")
	}
	snapshot := repository.StorageSnapshot{}
	var err error
	if snapshot.LogicalObjects, err = r.loadNotes(ctx, scope.SelfPubkey); err != nil {
		return snapshot, fmt.Errorf("storage accounting: notes: %w", err)
	}
	wiki, err := r.loadWiki(ctx, scope.SelfPubkey)
	if err != nil {
		return snapshot, fmt.Errorf("storage accounting: wiki: %w", err)
	}
	snapshot.LogicalObjects = append(snapshot.LogicalObjects, wiki...)
	other, err := r.loadLogicalRows(ctx, scope.SelfPubkey)
	if err != nil {
		return snapshot, err
	}
	snapshot.LogicalObjects = append(snapshot.LogicalObjects, other...)
	aliases, err := r.loadAliasAccounting(ctx, scope.SelfPubkey)
	if err != nil {
		return snapshot, err
	}
	snapshot.LogicalObjects = append(snapshot.LogicalObjects, aliases...)
	if snapshot.Protected, err = r.protectedState(ctx); err != nil {
		return snapshot, err
	}
	if snapshot.Rebuildable, err = r.rebuildable(ctx); err != nil {
		return snapshot, fmt.Errorf("storage accounting: rebuildable: %w", err)
	}
	if snapshot.Orphans, err = r.orphans(ctx, scope.SelfPubkey); err != nil {
		return snapshot, err
	}
	var mediaFiles []accountingFile
	snapshot.Media, snapshot.Physical.Media, mediaFiles, err = r.loadMedia(ctx, scope.DataDir)
	if err != nil {
		return snapshot, fmt.Errorf("storage accounting: media: %w", err)
	}
	database, databaseFiles, err := r.databaseUsage(ctx)
	if err != nil {
		return snapshot, err
	}
	snapshot.Physical.Database = database
	protectedFiles := make([]accountingFile, 0)
	if scope.DataDir != "" && scope.SelfPubkey != "" {
		slot := scope.SelfPubkey
		if len(slot) > 8 {
			slot = slot[:8]
		}
		protectedFiles = append(protectedFiles,
			accountingFile{path: filepath.Join(scope.DataDir, slot, "identity.sealed.json")},
			accountingFile{path: filepath.Join(scope.DataDir, slot, "slot.json")})
	}
	snapshot.Physical.ProtectedFilesBytes = measureFiles(protectedFiles)
	allFiles := append(databaseFiles, mediaFiles...)
	allFiles = append(allFiles, protectedFiles...)
	total := measureFiles(allFiles)
	snapshot.Physical.TotalBytes = combineFileMeasurements(total, database.TempBytes)
	snapshot.Physical.Definition = "Unique active-account database/WAL/SHM/media/chunk/manifest/custody files measured by filesystem size; partial when any component is unsupported. Logical content and scoped attribution are never added."
	sort.SliceStable(snapshot.LogicalObjects, func(i, j int) bool { return snapshot.LogicalObjects[i].Kind < snapshot.LogicalObjects[j].Kind })
	return snapshot, nil
}
