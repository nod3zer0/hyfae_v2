package sql

import (
	"context"
	"database/sql"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func (r *sqlRatingRepo) MergedQualityHistoryForAuthor(ctx context.Context, rater, author string, tags []string) ([]repository.QualityPoint, error) {
	if len(tags) == 0 {
		return []repository.QualityPoint{}, nil
	}
	placeholders, args := "", []any{rater, author}
	for i, tag := range tags {
		if i > 0 {
			placeholders += ","
		}
		placeholders += "?"
		args = append(args, tag)
	}
	rows, err := r.aliasDB.QueryContext(ctx, `SELECT DISTINCT r.post_id, r.quality, r.created_at
		FROM ratings r JOIN note_tags nt ON nt.note_id = r.post_id
		WHERE r.rater_pubkey = ? AND r.author_pubkey = ? AND nt.tag IN (`+placeholders+`)
		ORDER BY r.created_at ASC, r.post_id ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repository.QualityPoint{}
	for rows.Next() {
		var postID string
		var point repository.QualityPoint
		if err := rows.Scan(&postID, &point.Quality, &point.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, point)
	}
	return out, rows.Err()
}

const aliasDeclarationColumns = `d.event_id, d.tag_a, d.tag_b, d.declarer_pubkey,
	d.created_at, d.withdrawn_by, d.withdrawn_at, d.publication_status,
	COALESCE(s.state, 'pending'), COALESCE(s.previous_state, '')`

func scanTagAlias(row interface{ Scan(...any) error }) (repository.TagAlias, error) {
	var a repository.TagAlias
	err := row.Scan(&a.EventID, &a.TagA, &a.TagB, &a.DeclarerPubkey,
		&a.CreatedAt, &a.WithdrawnBy, &a.WithdrawnAt, &a.PublicationStatus,
		&a.LocalState, &a.PreviousState)
	return a, err
}

// SaveAlias keeps the original repository seam for legacy users while routing
// through the event-addressed history. Callers migrating to shared aliasing use
// SaveAliasDeclaration directly.
func (r *sqlRatingRepo) SaveAlias(ctx context.Context, a repository.TagAlias) error {
	if a.EventID == "" {
		a.EventID = "legacy:" + a.DeclarerPubkey + ":" + a.TagA + ":" + a.TagB
	}
	if a.PublicationStatus == "" {
		a.PublicationStatus = "unpublished"
	}
	if err := r.SaveAliasDeclaration(ctx, a); err != nil {
		return err
	}
	return r.saveLegacyAlias(ctx, a)
}

func (r *sqlRatingRepo) SaveAliasDeclaration(ctx context.Context, a repository.TagAlias) error {
	if a.PublicationStatus == "" {
		a.PublicationStatus = "received"
	}
	_, err := r.aliasDB.ExecContext(ctx, `INSERT INTO tag_alias_declarations
		(event_id, tag_a, tag_b, declarer_pubkey, created_at, publication_status)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT(event_id) DO NOTHING`,
		a.EventID, a.TagA, a.TagB, a.DeclarerPubkey, a.CreatedAt, a.PublicationStatus)
	if err != nil {
		return err
	}
	// A withdrawal can arrive first. Apply only a valid same-signer withdrawal
	// for the repeated pair; a withdrawal for another declaration cannot match.
	_, err = r.aliasDB.ExecContext(ctx, `UPDATE tag_alias_declarations
		SET withdrawn_by = COALESCE((SELECT w.event_id FROM tag_alias_withdrawals w
			WHERE w.original_event_id = tag_alias_declarations.event_id
			  AND w.withdrawer_pubkey = tag_alias_declarations.declarer_pubkey
			  AND w.tag_a = tag_alias_declarations.tag_a
			  AND w.tag_b = tag_alias_declarations.tag_b
			ORDER BY w.created_at DESC, w.event_id DESC LIMIT 1), ''),
		    withdrawn_at = COALESCE((SELECT w.created_at FROM tag_alias_withdrawals w
			WHERE w.original_event_id = tag_alias_declarations.event_id
			  AND w.withdrawer_pubkey = tag_alias_declarations.declarer_pubkey
			  AND w.tag_a = tag_alias_declarations.tag_a
			  AND w.tag_b = tag_alias_declarations.tag_b
			ORDER BY w.created_at DESC, w.event_id DESC LIMIT 1), 0)
	 WHERE event_id = ?`, a.EventID)
	if err != nil {
		return err
	}
	if r.asks != nil {
		current, err := r.AliasDeclaration(ctx, a.EventID)
		if err != nil {
			return err
		}
		if current.WithdrawnBy == "" && current.LocalState == "pending" {
			return r.asks.Offer(ctx, repository.FeedAsk{
				ID: "alias:" + a.EventID, Kind: "alias", ReferenceID: a.EventID,
				AskedAt: a.CreatedAt, TagA: a.TagA, TagB: a.TagB,
			})
		}
	}
	return nil
}

func (r *sqlRatingRepo) AliasDeclaration(ctx context.Context, eventID string) (repository.TagAlias, error) {
	a, err := scanTagAlias(r.aliasDB.QueryRowContext(ctx, `SELECT `+aliasDeclarationColumns+`
		FROM tag_alias_declarations d
		LEFT JOIN tag_alias_local_states s ON s.event_id = d.event_id
		WHERE d.event_id = ?`, eventID))
	if err == sql.ErrNoRows {
		return repository.TagAlias{}, repository.ErrNotFound
	}
	return a, err
}

func (r *sqlRatingRepo) ListAliasDeclarations(ctx context.Context) ([]repository.TagAlias, error) {
	rows, err := r.aliasDB.QueryContext(ctx, `SELECT `+aliasDeclarationColumns+`
		FROM tag_alias_declarations d
		LEFT JOIN tag_alias_local_states s ON s.event_id = d.event_id
		ORDER BY d.created_at DESC, d.event_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repository.TagAlias{}
	for rows.Next() {
		a, err := scanTagAlias(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *sqlRatingRepo) ListAliases(ctx context.Context, tag string) ([]repository.TagAlias, error) {
	rows, err := r.aliasDB.QueryContext(ctx, `SELECT `+aliasDeclarationColumns+`
		FROM tag_alias_declarations d
		LEFT JOIN tag_alias_local_states s ON s.event_id = d.event_id
		WHERE d.tag_a = ? OR d.tag_b = ?
		ORDER BY d.created_at DESC, d.event_id`, tag, tag)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repository.TagAlias{}
	for rows.Next() {
		a, err := scanTagAlias(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (r *sqlRatingRepo) SetAliasPublication(ctx context.Context, eventID, status string) error {
	_, err := r.aliasDB.ExecContext(ctx, `UPDATE tag_alias_declarations
		SET publication_status = ? WHERE event_id = ?`, status, eventID)
	return err
}

func (r *sqlRatingRepo) SetAliasLocalState(ctx context.Context, eventID, state string) error {
	_, err := r.aliasDB.ExecContext(ctx, `INSERT INTO tag_alias_local_states
		(event_id, state, previous_state, updated_at) VALUES (?, ?, '', ?)
		ON CONFLICT(event_id) DO UPDATE SET
		  previous_state = CASE
		    WHEN excluded.state IN ('removed', 'dismissed') THEN tag_alias_local_states.state
		    ELSE '' END,
		  state = excluded.state,
		  updated_at = excluded.updated_at`, eventID, state, time.Now().Unix())
	if err == nil && r.asks != nil && state != "pending" {
		return r.asks.Resolve(ctx, "alias:"+eventID)
	}
	return err
}

func (r *sqlRatingRepo) ListAliasLocalStates(ctx context.Context) (map[string]repository.TagAliasLocalState, error) {
	rows, err := r.aliasDB.QueryContext(ctx, `SELECT event_id, state, previous_state, updated_at
		FROM tag_alias_local_states`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]repository.TagAliasLocalState{}
	for rows.Next() {
		var s repository.TagAliasLocalState
		if err := rows.Scan(&s.EventID, &s.State, &s.PreviousState, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out[s.EventID] = s
	}
	return out, rows.Err()
}

func (r *sqlRatingRepo) SaveAliasWithdrawal(ctx context.Context, w repository.TagAliasWithdrawal) error {
	if w.PublicationStatus == "" {
		w.PublicationStatus = "received"
	}
	_, err := r.aliasDB.ExecContext(ctx, `INSERT INTO tag_alias_withdrawals
		(event_id, original_event_id, tag_a, tag_b, withdrawer_pubkey, created_at, publication_status)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(event_id) DO NOTHING`,
		w.EventID, w.OriginalEventID, w.TagA, w.TagB, w.WithdrawerPubkey, w.CreatedAt, w.PublicationStatus)
	if err != nil {
		return err
	}
	_, err = r.aliasDB.ExecContext(ctx, `UPDATE tag_alias_declarations
		SET withdrawn_by = ?, withdrawn_at = ?
		WHERE event_id = ? AND declarer_pubkey = ? AND tag_a = ? AND tag_b = ?`,
		w.EventID, w.CreatedAt, w.OriginalEventID, w.WithdrawerPubkey, w.TagA, w.TagB)
	if err == nil && r.asks != nil {
		return r.asks.Resolve(ctx, "alias:"+w.OriginalEventID)
	}
	return err
}

func (r *sqlRatingRepo) SetAliasWithdrawalPublication(ctx context.Context, eventID, status string) error {
	_, err := r.aliasDB.ExecContext(ctx, `UPDATE tag_alias_withdrawals
		SET publication_status = ? WHERE event_id = ?`, status, eventID)
	return err
}

func (r *sqlRatingRepo) ListAliasWithdrawals(ctx context.Context) ([]repository.TagAliasWithdrawal, error) {
	rows, err := r.aliasDB.QueryContext(ctx, `SELECT event_id, original_event_id,
		tag_a, tag_b, withdrawer_pubkey, created_at, publication_status FROM tag_alias_withdrawals
		ORDER BY created_at, event_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repository.TagAliasWithdrawal{}
	for rows.Next() {
		var w repository.TagAliasWithdrawal
		if err := rows.Scan(&w.EventID, &w.OriginalEventID, &w.TagA, &w.TagB,
			&w.WithdrawerPubkey, &w.CreatedAt, &w.PublicationStatus); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *sqlRatingRepo) SetAliasDisplay(ctx context.Context, groupKey, replacement string) error {
	if replacement == "" {
		_, err := r.aliasDB.ExecContext(ctx, `DELETE FROM tag_alias_displays WHERE group_key = ?`, groupKey)
		return err
	}
	_, err := r.aliasDB.ExecContext(ctx, `INSERT INTO tag_alias_displays
		(group_key, replacement, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(group_key) DO UPDATE SET replacement = excluded.replacement,
		  updated_at = excluded.updated_at`, groupKey, replacement, time.Now().Unix())
	return err
}

func (r *sqlRatingRepo) ListAliasDisplays(ctx context.Context) (map[string]string, error) {
	rows, err := r.aliasDB.QueryContext(ctx, `SELECT group_key, replacement FROM tag_alias_displays`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var key, replacement string
		if err := rows.Scan(&key, &replacement); err != nil {
			return nil, err
		}
		out[key] = replacement
	}
	return out, rows.Err()
}
