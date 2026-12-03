package sql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

type sqlRetentionRepo struct{ pool *sql.DB }

func (r *sqlRetentionRepo) ReplaceExactTagInterests(ctx context.Context, tags []string, at int64) error {
	if r.pool == nil {
		return fmt.Errorf("retention interests: no database connection")
	}
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE retention_active_interests SET subscribed = 0, updated_at = ? WHERE kind = 'exact-tag'`, at); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, tag := range tags {
		tag = strings.TrimSpace(strings.TrimPrefix(tag, "#"))
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		if _, err = tx.ExecContext(ctx, `INSERT INTO retention_active_interests
(scope, kind, value, subscribed, updated_at, last_activity) VALUES (?, 'exact-tag', ?, 1, ?, ?)
ON CONFLICT(scope) DO UPDATE SET subscribed = 1, updated_at = excluded.updated_at, last_activity = excluded.last_activity`,
			"exact-tag:"+tag, tag, at, at); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ReplaceObjectInterests replaces the subscribed object set (the
// objects feature): the url and sha256 kinds are each replaced wholesale
// from the request, the same semantics ReplaceExactTagInterests applies
// to tags — unsubscribed rows keep their last-activity history, scope
// remains the identity.
func (r *sqlRetentionRepo) ReplaceObjectInterests(ctx context.Context, objects []repository.ObjectRef, at int64) error {
	if r.pool == nil {
		return fmt.Errorf("retention interests: no database connection")
	}
	byKind := map[string][]string{}
	for _, obj := range objects {
		if obj.Kind != "url" && obj.Kind != "sha256" {
			return fmt.Errorf("retention interests: object kind must be url or sha256")
		}
		value := strings.TrimSpace(obj.Value)
		if value == "" {
			return fmt.Errorf("retention interests: object value is required")
		}
		byKind[obj.Kind] = append(byKind[obj.Kind], value)
	}
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, kind := range []string{"url", "sha256"} {
		if _, err = tx.ExecContext(ctx, `UPDATE retention_active_interests SET subscribed = 0, updated_at = ? WHERE kind = ?`, at, kind); err != nil {
			return err
		}
		seen := map[string]bool{}
		for _, value := range byKind[kind] {
			if seen[value] {
				continue
			}
			seen[value] = true
			if _, err = tx.ExecContext(ctx, `INSERT INTO retention_active_interests
(scope, kind, value, subscribed, updated_at, last_activity) VALUES (?, ?, ?, 1, ?, ?)
ON CONFLICT(scope) DO UPDATE SET subscribed = 1, updated_at = excluded.updated_at, last_activity = excluded.last_activity`,
				kind+":"+value, kind, value, at, at); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func (r *sqlRetentionRepo) ListActiveInterests(ctx context.Context) ([]repository.ActiveInterest, error) {
	rows, err := r.pool.QueryContext(ctx, `SELECT scope, kind, value, subscribed, updated_at, last_activity FROM retention_active_interests ORDER BY scope`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repository.ActiveInterest{}
	for rows.Next() {
		var item repository.ActiveInterest
		var subscribed int
		if err := rows.Scan(&item.Scope, &item.Kind, &item.Value, &subscribed, &item.UpdatedAt, &item.LastActivity); err != nil {
			return nil, err
		}
		item.Subscribed = subscribed != 0
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *sqlRetentionRepo) TouchActiveInterest(ctx context.Context, scope string, at int64) error {
	_, err := r.pool.ExecContext(ctx, `UPDATE retention_active_interests SET last_activity = ? WHERE scope = ?`, at, scope)
	return err
}

func (r *sqlRetentionRepo) SubscribeNoticeInterest(ctx context.Context, sub repository.NoticeSubscription, at int64) error {
	if r.pool == nil {
		return fmt.Errorf("retention interests: no database connection")
	}
	_, err := r.pool.ExecContext(ctx, `INSERT INTO retention_active_interests
(scope, kind, value, subscribed, updated_at, last_activity) VALUES (?, ?, ?, 1, ?, ?)
ON CONFLICT(scope) DO UPDATE SET subscribed = 1, updated_at = excluded.updated_at, last_activity = excluded.last_activity`,
		sub.Kind+":"+sub.Value, sub.Kind, sub.Value, at, at)
	return err
}

func (r *sqlRetentionRepo) UnsubscribeNoticeInterest(ctx context.Context, kind, value string) error {
	if r.pool == nil {
		return fmt.Errorf("retention interests: no database connection")
	}
	_, err := r.pool.ExecContext(ctx, `DELETE FROM retention_active_interests WHERE scope = ? AND kind = ?`, kind+":"+value, kind)
	return err
}

// The want ledger below is network.SubscriptionWantLedger's persistence half
// (notification-forwarding ticket 03): Backfill's sweep reconciles published
// notice-subscription wants against the subscriptions themselves, so it needs
// the desired scopes with their last-published handles, the ledger rows whose
// subscription is gone, and the record/clear writes. Kind strings come from
// the network constants so the wire shape and the SQL filter cannot drift.

func (r *sqlRetentionRepo) DesiredSubscriptionWants(ctx context.Context) ([]network.SubscriptionWant, error) {
	// updated_at rides along (post-notice forwarding ticket 05): it is
	// the publish-time anchor the renegotiation window is measured from,
	// so a want's age survives restarts instead of living only in the
	// process that published it. Zero (never published, or a pre-ticket-05
	// row) reads as "unknown age" and never rotates. thread-content is
	// the durable content watch (subscription-liveness ticket 03): its
	// want carries the actual content kinds, not the post-notice hint.
	rows, err := r.pool.QueryContext(ctx, `SELECT i.scope, i.kind, i.value, COALESCE(w.handle, ''), COALESCE(w.updated_at, 0)
FROM retention_active_interests i
LEFT JOIN retention_subscription_wants w ON w.scope = i.scope
WHERE i.subscribed = 1 AND i.kind IN (?, ?, ?, ?)
ORDER BY i.scope`, network.NoticeScopePerson, network.NoticeScopeTag, network.NoticeScopeThread, network.WatchScopeThread)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []network.SubscriptionWant{}
	for rows.Next() {
		var w network.SubscriptionWant
		if err := rows.Scan(&w.Scope, &w.Kind, &w.Value, &w.Handle, &w.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *sqlRetentionRepo) OrphanedSubscriptionWants(ctx context.Context) ([]network.SubscriptionWant, error) {
	rows, err := r.pool.QueryContext(ctx, `SELECT w.scope, w.handle
FROM retention_subscription_wants w
WHERE NOT EXISTS (SELECT 1 FROM retention_active_interests i
WHERE i.scope = w.scope AND i.subscribed = 1 AND i.kind IN (?, ?, ?, ?))
ORDER BY w.scope`, network.NoticeScopePerson, network.NoticeScopeTag, network.NoticeScopeThread, network.WatchScopeThread)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []network.SubscriptionWant{}
	for rows.Next() {
		var w network.SubscriptionWant
		if err := rows.Scan(&w.Scope, &w.Handle); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *sqlRetentionRepo) RecordSubscriptionWant(ctx context.Context, scope, handle string, at int64) error {
	_, err := r.pool.ExecContext(ctx, `INSERT INTO retention_subscription_wants (scope, handle, updated_at) VALUES (?, ?, ?)
ON CONFLICT(scope) DO UPDATE SET handle = excluded.handle, updated_at = excluded.updated_at`, scope, handle, at)
	return err
}

func (r *sqlRetentionRepo) ClearSubscriptionWant(ctx context.Context, scope string) error {
	_, err := r.pool.ExecContext(ctx, `DELETE FROM retention_subscription_wants WHERE scope = ?`, scope)
	return err
}

// Local author columns used by the same unique-object accounting inventory.
// Keeping the whitelist here also prevents table-name input crossing a public
// operation boundary.
var retentionAuthorColumns = map[string]string{
	"ratings": "rater_pubkey", "post_labels": "labeler_pubkey",
	"person_labels": "labeler_pubkey", "media_labels": "labeler_pubkey",
	"post_reposts": "reposter_pubkey", "wiki_merge_requests": "proposer_pubkey",
	"wiki_merge_responses": "responder_pubkey", "wiki_endorsements": "labeler_pubkey",
	"wiki_resolutions": "resolver_pubkey", "post_wiki_context": "attacher_pubkey",
	"check_votes": "voter_pubkey", "flag_votes": "voter_pubkey",
	"dm_messages": "author", "tag_disputes": "disputer_pubkey",
	"tag_aliases": "declarer_pubkey", "tag_alias_declarations": "declarer_pubkey",
	"tag_alias_withdrawals": "withdrawer_pubkey", "notes": "author_pubkey",
	"wiki_revisions": "author_pubkey",
}

const protectedNotePredicate = `author_pubkey <> ? AND discovered = 0
AND NOT EXISTS (SELECT 1 FROM ratings p WHERE p.post_id = notes.id AND p.rater_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM post_reposts p WHERE p.post_id = notes.id AND p.reposter_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM notes own WHERE own.root_id = notes.id AND own.author_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM post_labels p WHERE p.post_id = notes.id AND p.labeler_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM post_wiki_context p WHERE p.post_id = notes.id AND p.attacher_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM tag_disputes p WHERE p.post_id = notes.id AND p.disputer_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM check_votes p WHERE p.post_id = notes.id AND p.voter_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM flag_votes p WHERE p.post_id = notes.id AND p.voter_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM post_reads p WHERE p.note_id = notes.id)`

const protectedWikiPredicate = `author_pubkey <> ?
AND NOT EXISTS (SELECT 1 FROM notes own WHERE own.root_id = wiki_revisions.id AND own.author_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM wiki_endorsements own WHERE own.revision_id = wiki_revisions.id AND own.labeler_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM post_wiki_context own WHERE own.revision_id = wiki_revisions.id AND own.attacher_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM wiki_merge_requests own WHERE (own.base_revision_id = wiki_revisions.id OR own.proposed_revision_id = wiki_revisions.id) AND own.proposer_pubkey = ?)
AND NOT EXISTS (SELECT 1 FROM wiki_reads own WHERE own.author_pubkey = wiki_revisions.author_pubkey AND own.d_tag = wiki_revisions.d_tag)
AND NOT EXISTS (SELECT 1 FROM wiki_library own WHERE own.author_pubkey = wiki_revisions.author_pubkey AND own.d_tag = wiki_revisions.d_tag)`

func execRetentionDelete(ctx context.Context, tx *sql.Tx, table, authorColumn, self string, rowID int64) (bool, error) {
	var result sql.Result
	var err error
	switch table {
	case "notes":
		result, err = tx.ExecContext(ctx, `DELETE FROM notes WHERE rowid = ? AND `+protectedNotePredicate,
			rowID, self, self, self, self, self, self, self, self, self)
	case "wiki_revisions":
		result, err = tx.ExecContext(ctx, `DELETE FROM wiki_revisions WHERE rowid = ? AND `+protectedWikiPredicate,
			rowID, self, self, self, self, self)
	case "tag_alias_declarations":
		result, err = tx.ExecContext(ctx, `DELETE FROM tag_alias_declarations WHERE rowid = ? AND declarer_pubkey <> ?
AND NOT EXISTS (SELECT 1 FROM tag_alias_local_states s WHERE s.event_id = tag_alias_declarations.event_id)`, rowID, self)
	case "tag_alias_withdrawals":
		result, err = tx.ExecContext(ctx, `DELETE FROM tag_alias_withdrawals WHERE rowid = ? AND withdrawer_pubkey <> ?
AND NOT EXISTS (SELECT 1 FROM tag_alias_local_states s WHERE s.event_id = tag_alias_withdrawals.original_event_id)`, rowID, self)
	default:
		result, err = tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE rowid = ? AND `+authorColumn+` <> ?`, rowID, self)
	}
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}

func (r *sqlRetentionRepo) ApplyEvictions(ctx context.Context, self string, objects []repository.LogicalObject, orphans []repository.OrphanAnnotation, rebuildable []string) (repository.EvictionExecution, error) {
	var out repository.EvictionExecution
	if r.pool == nil {
		return out, fmt.Errorf("retention eviction: no database connection")
	}
	tx, err := r.pool.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	for _, object := range objects {
		authorColumn, ok := retentionAuthorColumns[object.SourceTable]
		if !ok || object.RowID <= 0 || object.Protected {
			out.SkippedProtected++
			out.SkippedObjectIDs = append(out.SkippedObjectIDs, object.ObjectID)
			continue
		}
		removed, err := execRetentionDelete(ctx, tx, object.SourceTable, authorColumn, self, object.RowID)
		if err != nil {
			return out, fmt.Errorf("retention eviction %s: %w", object.Kind, err)
		}
		if removed {
			out.LogicalRemoved++
			out.RemovedObjectIDs = append(out.RemovedObjectIDs, object.ObjectID)
		} else {
			out.SkippedProtected++
			out.SkippedObjectIDs = append(out.SkippedObjectIDs, object.ObjectID)
		}
	}
	for _, orphan := range orphans {
		id := "annotation:" + orphan.Kind + ":" + orphan.ReferenceID
		authorColumn, ok := retentionAuthorColumns[orphan.SourceTable]
		if !ok || orphan.RowID <= 0 || orphan.Protected {
			out.SkippedProtected++
			out.SkippedObjectIDs = append(out.SkippedObjectIDs, id)
			continue
		}
		removed, err := execRetentionDelete(ctx, tx, orphan.SourceTable, authorColumn, self, orphan.RowID)
		if err != nil {
			return out, fmt.Errorf("retention orphan eviction %s: %w", orphan.Kind, err)
		}
		if removed {
			out.OrphansRemoved++
			out.RemovedObjectIDs = append(out.RemovedObjectIDs, id)
		} else {
			out.SkippedProtected++
			out.SkippedObjectIDs = append(out.SkippedObjectIDs, id)
		}
	}
	for _, kind := range rebuildable {
		var table string
		switch kind {
		case "note-embeddings":
			table = "note_embeddings"
		case "co-ratings":
			table = "co_ratings"
		// notes_fts/wiki_revisions_fts are external-content FTS5 indexes.
		// Ordinary source DELETE triggers must stay synchronized with them;
		// direct index deletion can corrupt FTS5. They are synchronized by
		// source-table maintenance, never deleted by this eviction loop.
		default:
			continue
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM `+table); err != nil {
			return out, fmt.Errorf("retention rebuildable eviction %s: %w", kind, err)
		}
		out.RebuildableRemoved++
		out.RemovedObjectIDs = append(out.RemovedObjectIDs, "rebuildable:"+kind)
	}
	if err := tx.Commit(); err != nil {
		return repository.EvictionExecution{}, err
	}
	return out, nil
}

func (r *sqlRetentionRepo) RecordDiagnostic(ctx context.Context, d repository.RetentionDiagnostic) error {
	if r.pool == nil {
		return nil
	}
	_, err := r.pool.ExecContext(ctx, `INSERT INTO retention_diagnostics
(kind, object_id, scope, reason, detail, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		d.Kind, d.ObjectID, d.Scope, d.Reason, d.Detail, d.CreatedAt)
	if err != nil {
		return err
	}
	_, err = r.pool.ExecContext(ctx, `DELETE FROM retention_diagnostics WHERE id NOT IN
(SELECT id FROM retention_diagnostics ORDER BY created_at DESC, id DESC LIMIT 500)`)
	return err
}

func (r *sqlRetentionRepo) ListDiagnostics(ctx context.Context, limit int) ([]repository.RetentionDiagnostic, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.pool.QueryContext(ctx, `SELECT id, kind, object_id, scope, reason, detail, created_at
FROM retention_diagnostics ORDER BY created_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []repository.RetentionDiagnostic{}
	for rows.Next() {
		var d repository.RetentionDiagnostic
		if err := rows.Scan(&d.ID, &d.Kind, &d.ObjectID, &d.Scope, &d.Reason, &d.Detail, &d.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}
