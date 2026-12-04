package sql

import (
	"context"
)

// ListLabelValueCounts backs the CW picker's local vocabulary. It is a
// count over held NIP-32 annotation labels, not a global CW registry or
// a truth ranking. Values are frequency-ordered with category spelling
// as a stable tie-breaker. This is an optional narrow repository
// capability; lightweight NoteRepository doubles do not have to grow
// the entire moderation-store interface.
func (r *sqlNoteRepo) ListLabelValueCounts(
	ctx context.Context, prefix string, limit int,
) (map[string]int, error) {
	if r.pool == nil {
		return map[string]int{}, nil
	}
	// Both label tables: a CW category reaches the picker's seen list
	// through a post flag AND through a person flag (the profile-report
	// path writes person_labels) — the user report "after I added a
	// content warning it wasn't added to the ones" was the picker
	// counting only the post table while the addition rode the person
	// one. UNION ALL keeps both counts, merged in Go.
	rows, err := r.pool.QueryContext(ctx, `
		SELECT value, SUM(n) AS n
		FROM (
			SELECT value, COUNT(*) AS n
			FROM post_labels
			WHERE namespace = 'annotation' AND value LIKE ?
			GROUP BY value
			UNION ALL
			SELECT value, COUNT(*) AS n
			FROM person_labels
			WHERE namespace = 'annotation' AND value LIKE ?
			GROUP BY value
		)
		GROUP BY value
		ORDER BY n DESC, value ASC
		LIMIT ?`, prefix+"%", prefix+"%", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int)
	for rows.Next() {
		var value string
		var count int
		if err := rows.Scan(&value, &count); err != nil {
			return nil, err
		}
		out[value] = count
	}
	return out, rows.Err()
}
