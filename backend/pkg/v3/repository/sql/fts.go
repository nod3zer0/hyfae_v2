package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// This file is the deliberate exception to the repository's sqlc-only query
// rule: sqlc cannot parse FTS5 MATCH and bm25 expressions. The FTS virtual
// tables live here rather than schema.sql for the same reason. They are
// external-content indexes, so note and revision text remains only in the
// content tables and SQL triggers keep each index synchronized.

const notesFTSSchema = `
CREATE VIRTUAL TABLE notes_fts USING fts5(
    content,
    content='notes',
    content_rowid='rowid'
);
DROP TRIGGER IF EXISTS notes_fts_ai;
DROP TRIGGER IF EXISTS notes_fts_ad;
DROP TRIGGER IF EXISTS notes_fts_au;
CREATE TRIGGER notes_fts_ai AFTER INSERT ON notes WHEN new.kind = 1 BEGIN
    INSERT INTO notes_fts(rowid, content) VALUES (new.rowid, new.content);
END;
CREATE TRIGGER notes_fts_ad AFTER DELETE ON notes WHEN old.kind = 1 BEGIN
    INSERT INTO notes_fts(notes_fts, rowid, content)
    VALUES ('delete', old.rowid, old.content);
END;
CREATE TRIGGER notes_fts_au AFTER UPDATE OF content, kind ON notes BEGIN
    INSERT INTO notes_fts(notes_fts, rowid, content)
    SELECT 'delete', old.rowid, old.content WHERE old.kind = 1;
    INSERT INTO notes_fts(rowid, content)
    SELECT new.rowid, new.content WHERE new.kind = 1;
END;
INSERT INTO notes_fts(rowid, content)
SELECT rowid, content FROM notes WHERE kind = 1;
`

const wikiFTSSchema = `
CREATE VIRTUAL TABLE wiki_revisions_fts USING fts5(
    title,
    content,
    content='wiki_revisions',
    content_rowid='rowid'
);
DROP TRIGGER IF EXISTS wiki_revisions_fts_ai;
DROP TRIGGER IF EXISTS wiki_revisions_fts_ad;
DROP TRIGGER IF EXISTS wiki_revisions_fts_au;
CREATE TRIGGER wiki_revisions_fts_ai AFTER INSERT ON wiki_revisions BEGIN
    INSERT INTO wiki_revisions_fts(rowid, title, content)
    VALUES (new.rowid, new.title, new.content);
END;
CREATE TRIGGER wiki_revisions_fts_ad AFTER DELETE ON wiki_revisions BEGIN
    INSERT INTO wiki_revisions_fts(wiki_revisions_fts, rowid, title, content)
    VALUES ('delete', old.rowid, old.title, old.content);
END;
CREATE TRIGGER wiki_revisions_fts_au AFTER UPDATE OF title, content ON wiki_revisions BEGIN
    INSERT INTO wiki_revisions_fts(wiki_revisions_fts, rowid, title, content)
    VALUES ('delete', old.rowid, old.title, old.content);
    INSERT INTO wiki_revisions_fts(rowid, title, content)
    VALUES (new.rowid, new.title, new.content);
END;
INSERT INTO wiki_revisions_fts(rowid, title, content)
SELECT rowid, title, content FROM wiki_revisions;
`

// ensureFullTextSearch makes a missing native build tag a boot failure. On an
// existing database, querying the virtual table performs the same module
// check; on a pre-FTS database, creating it does. Each table's one-time
// backfill is inside its creation script, so reopening a store never inserts
// duplicate index rows.
func ensureFullTextSearch(pool *sql.DB) error {
	for _, table := range []struct {
		name   string
		schema string
	}{
		{name: "notes_fts", schema: notesFTSSchema},
		{name: "wiki_revisions_fts", schema: wikiFTSSchema},
	} {
		var existing string
		err := pool.QueryRow(
			"SELECT name FROM sqlite_master WHERE type='table' AND name=?", table.name,
		).Scan(&existing)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if _, err := pool.Exec(table.schema); err != nil {
				return ftsUnavailable(table.name, err)
			}
		case err != nil:
			return fmt.Errorf("check %s: %w", table.name, err)
		default:
			if _, err := pool.Exec("SELECT rowid FROM " + table.name + " LIMIT 0"); err != nil {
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

// SearchPosts searches only kind:1 posts. In particular, kind:1111 comments
// have no index rows even though they share the notes content table.
func (r *sqlNoteRepo) SearchPosts(ctx context.Context, query string, limit int) ([]network.Note, error) {
	expression := ftsExpression(query)
	if expression == "" || limit <= 0 {
		return []network.Note{}, nil
	}
	rows, err := r.pool.QueryContext(ctx, `
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind,
       n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered
FROM notes_fts AS f
JOIN notes AS n ON n.rowid = f.rowid
WHERE notes_fts MATCH ? AND n.kind = 1
ORDER BY bm25(notes_fts), n.id
LIMIT ?`, expression, limit)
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
	expression := ftsExpression(query)
	if expression == "" || limit <= 0 {
		return []network.Note{}, nil
	}
	rows, err := r.pool.QueryContext(ctx, `
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind,
       n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered
FROM notes_fts AS f
JOIN notes AS n ON n.rowid = f.rowid
WHERE notes_fts MATCH ? AND n.kind = 1
  AND COALESCE(NULLIF(n.ingested_at, 0), n.timestamp) >= ?
ORDER BY bm25(notes_fts), n.id
LIMIT ?`, expression, since.UTC().Unix(), limit)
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
WHERE u.url LIKE ? ESCAPE '\' AND n.kind = 1 AND n.discovered = 0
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

// Search returns the newest matching revision per article, then orders those
// article hits by bm25. Keeping the per-article reduction after the MATCH
// means an older matching revision stays discoverable when the newest drops
// a term, without letting relevance make an older revision win over a newer
// matching one.
func (r *sqlWikiRepo) Search(ctx context.Context, query string, limit int32) ([]repository.WikiRevision, error) {
	expression := ftsExpression(query)
	if expression == "" || limit <= 0 {
		return []repository.WikiRevision{}, nil
	}
	rows, err := r.pool.QueryContext(ctx, `
WITH matches AS (
    SELECT rowid, bm25(wiki_revisions_fts) AS relevance
    FROM wiki_revisions_fts
    WHERE wiki_revisions_fts MATCH ?
), ranked AS (
    SELECT m.rowid, m.relevance,
           ROW_NUMBER() OVER (
               PARTITION BY r.author_pubkey, r.d_tag
               ORDER BY r.created_at DESC, r.id DESC
           ) AS article_rank
    FROM matches AS m
    JOIN wiki_revisions AS r ON r.rowid = m.rowid
)
SELECT r.id, r.d_tag, r.title, r.content, r.author_pubkey,
       r.created_at, r.fork_of, r.raw_event
FROM ranked AS best
JOIN wiki_revisions AS r ON r.rowid = best.rowid
WHERE best.article_rank = 1
ORDER BY best.relevance, r.created_at DESC, r.id DESC
LIMIT ?`, expression, limit)
	if err != nil {
		return nil, fmt.Errorf("search wiki FTS index: %w", err)
	}
	var matched []db.WikiRevision
	for rows.Next() {
		var row db.WikiRevision
		if err := rows.Scan(
			&row.ID, &row.DTag, &row.Title, &row.Content, &row.AuthorPubkey,
			&row.CreatedAt, &row.ForkOf, &row.RawEvent,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan wiki search result: %w", err)
		}
		matched = append(matched, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, fmt.Errorf("iterate wiki search results: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("close wiki search results: %w", err)
	}
	out, err := attachTagsToAllRevisions(ctx, r.q, matched)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []repository.WikiRevision{}
	}
	return out, nil
}
