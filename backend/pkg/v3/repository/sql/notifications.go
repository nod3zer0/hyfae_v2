package sql

import (
	"context"
	"database/sql"
	"time"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

// sqlNotificationRepo is the SQLite-backed NotificationRepository: plain
// storage under the storing notifier's content-derived ids, so Save is
// INSERT OR IGNORE and every method is a single query. MarkRead with a
// nil/empty id list marks every unread row for the recipient — the
// center's "mark all read" action.
type sqlNotificationRepo struct {
	q *db.Queries
}

// Save stores one notification, reporting whether the row is fresh:
// the content-derived id plus INSERT OR IGNORE makes a repeat Save a
// no-op, and the caller (the FFI root's sinkNotifier) forwards onto the
// live push stream only a fresh row — a note re-ingested over a second
// relay must not re-alert.
func (r *sqlNotificationRepo) Save(ctx context.Context, n repository.StoredNotification) (bool, error) {
	res, err := r.q.SaveNotification(ctx, db.SaveNotificationParams{
		ID:        n.ID,
		Module:    n.Module,
		Type:      n.Type,
		ForPubkey: n.ForPubkey,
		Payload:   n.Payload,
		CreatedAt: n.CreatedAt,
	})
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}
	return affected > 0, nil
}

func (r *sqlNotificationRepo) List(ctx context.Context, forPubkey string, unreadOnly bool, limit int) ([]repository.StoredNotification, error) {
	var rows []db.Notification
	var err error
	if unreadOnly {
		rows, err = r.q.ListUnreadNotifications(ctx, db.ListUnreadNotificationsParams{
			ForPubkey: forPubkey,
			Limit:     int64(limit),
		})
	} else {
		rows, err = r.q.ListNotifications(ctx, db.ListNotificationsParams{
			ForPubkey: forPubkey,
			Limit:     int64(limit),
		})
	}
	if err != nil {
		return nil, err
	}
	out := make([]repository.StoredNotification, len(rows))
	for i, row := range rows {
		out[i] = notificationFromRow(row)
	}
	return out, nil
}

func (r *sqlNotificationRepo) UnreadCount(ctx context.Context, forPubkey string) (int, error) {
	n, err := r.q.CountUnreadNotifications(ctx, forPubkey)
	return int(n), err
}

func (r *sqlNotificationRepo) MarkRead(ctx context.Context, forPubkey string, ids []string) error {
	if len(ids) == 0 {
		_, err := r.q.MarkAllNotificationsRead(ctx, db.MarkAllNotificationsReadParams{
			ReadAt:    sql.NullInt64{Int64: time.Now().Unix(), Valid: true},
			ForPubkey: forPubkey,
		})
		return err
	}
	now := sql.NullInt64{Int64: time.Now().Unix(), Valid: true}
	for _, id := range ids {
		if _, err := r.q.MarkNotificationRead(ctx, db.MarkNotificationReadParams{
			ReadAt:    now,
			ID:        id,
			ForPubkey: forPubkey,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *sqlNotificationRepo) ImpactDigestSnapshot(ctx context.Context, forPubkey string) (map[string]int, error) {
	rows, err := r.q.GetImpactDigestSnapshot(ctx, forPubkey)
	if err != nil {
		return nil, err
	}
	out := make(map[string]int, len(rows))
	for _, row := range rows {
		out[row.ContributionKey] = int(row.LastNotifiedCount)
	}
	return out, nil
}

func (r *sqlNotificationRepo) SaveImpactDigestSnapshot(ctx context.Context, forPubkey, contributionKey string, count int) error {
	return r.q.SaveImpactDigestSnapshot(ctx, db.SaveImpactDigestSnapshotParams{
		ForPubkey:         forPubkey,
		ContributionKey:   contributionKey,
		LastNotifiedCount: int64(count),
	})
}

func notificationFromRow(row db.Notification) repository.StoredNotification {
	readAt := int64(0)
	if row.ReadAt.Valid {
		readAt = row.ReadAt.Int64
	}
	return repository.StoredNotification{
		ID:        row.ID,
		Module:    row.Module,
		Type:      row.Type,
		ForPubkey: row.ForPubkey,
		Payload:   row.Payload,
		CreatedAt: row.CreatedAt,
		ReadAt:    readAt,
	}
}
