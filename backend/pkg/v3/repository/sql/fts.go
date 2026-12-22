package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// This file is the deliberate exception to the repository's sqlc-only query
// rule: sqlc cannot parse FTS5 MATCH and bm25 expressions. The FTS virtual
// tables live here rather than schema.sql for the same reason. They are
// external-content indexes, so note and revision text remains only in the
// content tables and SQL triggers keep each index synchronized.

func searchableKindPredicate(alias string) string {
	kinds := network.SearchableContentKinds()
	parts := make([]string, len(kinds))
	for i, kind := range kinds {
		parts[i] = fmt.Sprintf("%s.kind = %d", alias, kind)
	}
	return strings.Join(parts, " OR ")
}

func primaryContentKindPredicate(alias string) string {
	kinds := network.PrimaryContentKinds()
	parts := make([]string, len(kinds))
	for i, kind := range kinds {
		parts[i] = fmt.Sprintf("%s.kind = %d", alias, kind)
	}
	return strings.Join(parts, " OR ")
}

// contentSearchTextSQL extracts target text from signed JSON inside SQLite,
// keeping every write path on the same index without a second Go save hook.
// JSON validity guards make malformed wrappers unsearchable rather than
// failing the note upsert.
func contentSearchTextSQL(alias string) string {
	tagValue := func(raw, name string) string {
		return fmt.Sprintf(`COALESCE((SELECT json_extract(j.value, '$[1]')
			FROM json_each(%s, '$.tags') AS j
			WHERE json_extract(j.value, '$[0]') = '%s' LIMIT 1), '')`, raw, name)
	}
	raw := alias + ".raw_event"
	calendarText := fmt.Sprintf(`(%s.content || ' ' || %s || ' ' || %s || ' ' || %s)`,
		alias, tagValue(raw, "title"), tagValue(raw, "location"), tagValue(raw, "g"))
	targetRaw := fmt.Sprintf(`json_extract(%s, '$.content')`, raw)
	repostText := fmt.Sprintf(`(COALESCE(json_extract(%s, '$.content'), '') || ' ' || %s || ' ' || %s || ' ' || %s)`,
		targetRaw, tagValue(targetRaw, "title"), tagValue(targetRaw, "location"), tagValue(targetRaw, "g"))
	postText := fmt.Sprintf(`CASE WHEN json_valid(%s) THEN (%s.content || ' ' || %s) ELSE %s.content END`,
		raw, alias, tagValue(raw, "g"), alias)
	return fmt.Sprintf(`CASE
		WHEN %s.kind = %d THEN CASE WHEN json_valid(%s) THEN %s ELSE %s.content END
		WHEN %s.kind IN (%d, %d) THEN CASE
			WHEN json_valid(%s) AND json_valid(%s) THEN %s ELSE '' END
		ELSE %s END`,
		alias, network.KindCalendarEvent, raw, calendarText, alias,
		alias, network.KindRepost, network.KindGenericRepost,
		raw, targetRaw, repostText, postText)
}

func buildNotesFTSSchema() string {
	predicate := searchableKindPredicate("new")
	oldPredicate := searchableKindPredicate("old")
	return fmt.Sprintf(`
CREATE VIRTUAL TABLE notes_fts USING fts5(content);
DROP TRIGGER IF EXISTS notes_fts_ai;
DROP TRIGGER IF EXISTS notes_fts_ad;
DROP TRIGGER IF EXISTS notes_fts_au;
CREATE TRIGGER notes_fts_ai AFTER INSERT ON notes WHEN %s BEGIN
    INSERT INTO notes_fts(rowid, content) SELECT new.rowid, %s;
END;
CREATE TRIGGER notes_fts_ad AFTER DELETE ON notes WHEN %s BEGIN
    DELETE FROM notes_fts WHERE rowid = old.rowid;
END;
CREATE TRIGGER notes_fts_au AFTER UPDATE OF content, kind, raw_event ON notes BEGIN
    DELETE FROM notes_fts WHERE rowid = old.rowid;
    INSERT INTO notes_fts(rowid, content)
    SELECT new.rowid, %s WHERE %s;
END;
INSERT INTO notes_fts(rowid, content)
SELECT rowid, %s FROM notes WHERE %s;
`, predicate, contentSearchTextSQL("new"), oldPredicate,
		contentSearchTextSQL("new"), predicate,
		contentSearchTextSQL("notes"), searchableKindPredicate("notes"))
}

var notesFTSSchema = buildNotesFTSSchema()

// ensureFullTextSearch makes a missing native build tag a boot failure. On an
// existing database, querying the virtual table performs the same module
// check; on a pre-FTS database, creating it does. Each table's one-time
// backfill is inside its creation script, so reopening a store never inserts
// duplicate index rows.
func ensureFullTextSearch(pool schemaDB) error {
	for _, table := range []struct {
		name   string
		schema string
	}{
		{name: "notes_fts", schema: notesFTSSchema},
	} {
		var ddl string
		err := pool.QueryRowContext(
			context.Background(),
			"SELECT sql FROM sqlite_master WHERE type='table' AND name=?", table.name,
		).Scan(&ddl)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if _, err := pool.ExecContext(context.Background(), table.schema); err != nil {
				return ftsUnavailable(table.name, err)
			}
		case err != nil:
			return fmt.Errorf("check %s: %w", table.name, err)
		case !strings.Contains(ddl, "json_extract"):
			// The former external-content, kind-1-only index is derived data.
			// Rebuild it once so existing accounts gain calendar and repost
			// target search without touching their authored notes.
			if _, err := pool.ExecContext(context.Background(), "DROP TABLE "+table.name); err != nil {
				return fmt.Errorf("replace legacy %s: %w", table.name, err)
			}
			if _, err := pool.ExecContext(context.Background(), table.schema); err != nil {
				return ftsUnavailable(table.name, err)
			}
		default:
			if _, err := pool.ExecContext(context.Background(), "SELECT rowid FROM "+table.name+" LIMIT 0"); err != nil {
				return ftsUnavailable(table.name, err)
			}
		}
	}
	return nil
}

func ftsUnavailable(table string, err error) error {
	return fmt.Errorf(
		"SQLite FTS5 is required for %s; native Go builds must use the sqlite_fts5 build tag (use the repository Makefiles): %w",
		table, err,
	)
}

// ftsExpression turns user text into literal FTS terms instead of exposing
// FTS's query language. Each whitespace-separated term is a quoted phrase;
// joining them with spaces gives AND semantics, and embedded quotes cannot
// break out into a malformed MATCH expression.
func ftsExpression(query string) string {
	terms := strings.Fields(query)
	for i, term := range terms {
		terms[i] = `"` + strings.ReplaceAll(term, `"`, `""`) + `"`
	}
	return strings.Join(terms, " ")
}

// SearchPosts searches target-shaped content and repost wrappers whose
// embedded targets match. Comments have no index rows even though they share
// the notes content table.
func (r *sqlNoteRepo) SearchPosts(ctx context.Context, query string, limit int) ([]network.Note, error) {
	return r.searchPostsKind(ctx, query, 0, limit)
}

func (r *sqlNoteRepo) SearchPostsKind(ctx context.Context, query string, kind, limit int) ([]network.Note, error) {
	return r.searchPostsKind(ctx, query, kind, limit)
}

func (r *sqlNoteRepo) searchPostsKind(ctx context.Context, query string, kind, limit int) ([]network.Note, error) {
	expression := ftsExpression(query)
	if expression == "" || limit <= 0 {
		return []network.Note{}, nil
	}
	rows, err := r.pool.QueryContext(ctx, `
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind,
       n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered
FROM notes_fts AS f
JOIN notes AS n ON n.rowid = f.rowid
WHERE notes_fts MATCH ? AND (`+searchableKindPredicate("n")+`)
  AND (? = 0 OR n.kind = ?)
ORDER BY bm25(notes_fts), n.id
LIMIT ?`, expression, kind, kind, limit)
	if err != nil {
		return nil, fmt.Errorf("search post FTS index: %w", err)
	}
	var matched []db.Note
	for rows.Next() {
		var row db.Note
		if err := rows.Scan(
			&row.ID, &row.Content, &row.Timestamp, &row.AuthorPubkey, &row.Kind,
			&row.RootID, &row.ParentID, &row.ParentAuthor, &row.RawEvent, &row.Discovered,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan post search result: %w", err)
		}
		matched = append(matched, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate post search results: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close post search results: %w", err)
	}
	out, err := r.attachTagsToAll(ctx, r.q, notesFromRows(matched))
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []network.Note{}
	}
	return out, nil
}

// SearchPostsSince is SearchPosts with an arrival bound (moderation-
// standing follow-up, 2026-12-04): only posts whose ingested_at — the
// node's own arrival clock, stamped in saveUngated — is at or after
// since. The wire timestamp is the event's CLAIM; a two-year-old post
// the want fetched today must count for the standing-query gather,
// because the want is what caused it to be held. Rows predating the
// ingested_at column (arrival 0) fall back to their wire timestamp —
// the honest unknown — through COALESCE.
func (r *sqlNoteRepo) SearchPostsSince(ctx context.Context, query string, since time.Time, limit int) ([]network.Note, error) {
	return r.searchPostsSinceKind(ctx, query, since, 0, limit)
}

func (r *sqlNoteRepo) SearchPostsSinceKind(ctx context.Context, query string, since time.Time, kind, limit int) ([]network.Note, error) {
	return r.searchPostsSinceKind(ctx, query, since, kind, limit)
}

func (r *sqlNoteRepo) searchPostsSinceKind(ctx context.Context, query string, since time.Time, kind, limit int) ([]network.Note, error) {
	expression := ftsExpression(query)
	if expression == "" || limit <= 0 {
		return []network.Note{}, nil
	}
	rows, err := r.pool.QueryContext(ctx, `
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind,
       n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered
FROM notes_fts AS f
JOIN notes AS n ON n.rowid = f.rowid
WHERE notes_fts MATCH ? AND (`+searchableKindPredicate("n")+`)
  AND COALESCE(NULLIF(n.ingested_at, 0), n.timestamp) >= ?
  AND (? = 0 OR n.kind = ?)
ORDER BY bm25(notes_fts), n.id
LIMIT ?`, expression, since.UTC().Unix(), kind, kind, limit)
	if err != nil {
		return nil, fmt.Errorf("search post FTS index since: %w", err)
	}
	var matched []db.Note
	for rows.Next() {
		var row db.Note
		if err := rows.Scan(
			&row.ID, &row.Content, &row.Timestamp, &row.AuthorPubkey, &row.Kind,
			&row.RootID, &row.ParentID, &row.ParentAuthor, &row.RawEvent, &row.Discovered,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan post search result: %w", err)
		}
		matched = append(matched, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate post search results: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close post search results: %w", err)
	}
	out, err := r.attachTagsToAll(ctx, r.q, notesFromRows(matched))
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []network.Note{}
	}
	return out, nil
}

// SearchPostsByURL is the objects feature's search leg (grilling Q7):
// kind:1 posts whose r-tagged links carry the fragment anywhere in the
// normalized URL. The fragment is escaped against LIKE metacharacters —
// the searcher's text is a substring, never a pattern — and a post
// carrying several matching links appears once (the GROUP BY).
func (r *sqlNoteRepo) SearchPostsByURL(ctx context.Context, fragment string, limit int) ([]network.Note, error) {
	fragment = strings.TrimSpace(fragment)
	if fragment == "" || limit <= 0 {
		return []network.Note{}, nil
	}
	escaper := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")
	pattern := "%" + escaper.Replace(fragment) + "%"
	// Raw on the pool (the commentCountsSQL precedent): sqlc's SQLite
	// analyzer cannot type a LIKE-bound fragment parameter.
	rows, err := r.pool.QueryContext(ctx, `
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind,
       n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered
FROM notes n
JOIN note_urls u ON u.note_id = n.id
WHERE u.url LIKE ? ESCAPE '\' AND (`+primaryContentKindPredicate("n")+`) AND n.discovered = 0
GROUP BY n.id
ORDER BY n.timestamp DESC, n.id DESC
LIMIT ?`, pattern, limit)
	if err != nil {
		return nil, fmt.Errorf("search posts by url: %w", err)
	}
	var matched []db.Note
	for rows.Next() {
		var row db.Note
		if err := rows.Scan(
			&row.ID, &row.Content, &row.Timestamp, &row.AuthorPubkey, &row.Kind,
			&row.RootID, &row.ParentID, &row.ParentAuthor, &row.RawEvent, &row.Discovered,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan url search result: %w", err)
		}
		matched = append(matched, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate url search results: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close url search results: %w", err)
	}
	out, err := r.attachTagsToAll(ctx, r.q, notesFromRows(matched))
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []network.Note{}
	}
	return out, nil
}
