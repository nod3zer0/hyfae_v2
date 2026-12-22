package sql

import (
	"context"
	"fmt"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// ListBoosted resolves repost acts to one target row per post. Calendar boosts
// intentionally use calendar.feed's target-shaped event read instead.
func (r *sqlNoteRepo) ListBoosted(ctx context.Context, reposters []string, limit int) ([]network.Note, error) {
	if len(reposters) == 0 {
		return []network.Note{}, nil
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	seen := map[string]bool{}
	authors := make([]string, 0, len(reposters))
	for _, pubkey := range reposters {
		if pubkey != "" && !seen[pubkey] {
			seen[pubkey] = true
			authors = append(authors, pubkey)
		}
	}
	if len(authors) == 0 {
		return []network.Note{}, nil
	}
	marks := make([]string, len(authors))
	args := make([]any, 0, len(authors)+1)
	for i, pubkey := range authors {
		marks[i] = "?"
		args = append(args, pubkey)
	}
	args = append(args, limit)
	rows, err := r.raw.QueryContext(ctx, `
SELECT n.id, n.content, n.timestamp, n.author_pubkey, n.kind,
       n.root_id, n.parent_id, n.parent_author, n.raw_event, n.discovered
FROM notes AS n
JOIN post_reposts AS r ON r.post_id = n.id
WHERE n.kind = 1 AND r.reposter_pubkey IN (`+strings.Join(marks, ",")+`)
GROUP BY n.id
ORDER BY MAX(r.created_at) DESC, n.id DESC
LIMIT ?`, args...)
	if err != nil {
		return nil, fmt.Errorf("list boosted targets: %w", err)
	}
	var matched []db.Note
	for rows.Next() {
		var row db.Note
		if err := rows.Scan(
			&row.ID, &row.Content, &row.Timestamp, &row.AuthorPubkey, &row.Kind,
			&row.RootID, &row.ParentID, &row.ParentAuthor, &row.RawEvent, &row.Discovered,
		); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan boosted target: %w", err)
		}
		matched = append(matched, row)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	out, err := r.attachTagsToAll(ctx, r.q, notesFromRows(matched))
	if out == nil {
		out = []network.Note{}
	}
	return out, err
}

// RepostersForPosts loads target attribution without creating wrapper feed
// rows. Each target is capped at 16 newest reposters; RepostCount retains the
// full observed count independently.
func (r *sqlRepostRepo) RepostersForPosts(ctx context.Context, postIDs []string) (map[string][]repository.Repost, error) {
	out := make(map[string][]repository.Repost, len(postIDs))
	for _, id := range postIDs {
		rows, err := r.raw.QueryContext(ctx, `
SELECT post_id, reposter_pubkey, repost_event_id, created_at
FROM post_reposts
WHERE post_id = ?
ORDER BY created_at DESC, reposter_pubkey ASC
LIMIT 16`, id)
		if err != nil {
			return nil, err
		}
		var boosts []repository.Repost
		for rows.Next() {
			var boost repository.Repost
			if err := rows.Scan(&boost.PostID, &boost.ReposterPubkey, &boost.RepostEventID, &boost.CreatedAt); err != nil {
				rows.Close()
				return nil, err
			}
			boosts = append(boosts, boost)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		if len(boosts) > 0 {
			out[id] = boosts
		}
	}
	return out, nil
}
