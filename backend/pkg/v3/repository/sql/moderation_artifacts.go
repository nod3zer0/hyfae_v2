package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlModerationArtifactRepo struct {
	pool *sql.DB
	q    *db.Queries
}

var _ repository.ModerationArtifactRepository = (*sqlModerationArtifactRepo)(nil)

func artifactFromDB(row db.ModerationArtifact) repository.ModerationArtifact {
	return repository.ModerationArtifact{
		EventID: row.EventID, Kind: int(row.Kind), Author: row.Author,
		TargetAuthor: row.TargetAuthor, Coordinate: row.Coordinate,
		SubjectPubkey: row.SubjectPubkey, ReferenceID: row.ReferenceID,
		Body: row.Body, CreatedAt: row.CreatedAt,
	}
}

func saveModerationArtifact(ctx context.Context, q *db.Queries, row repository.ModerationArtifact) error {
	return q.SaveModerationArtifact(ctx, db.SaveModerationArtifactParams{
		EventID: row.EventID, Kind: int64(row.Kind), Author: row.Author,
		TargetAuthor: row.TargetAuthor, Coordinate: row.Coordinate,
		SubjectPubkey: row.SubjectPubkey, ReferenceID: row.ReferenceID,
		Body: row.Body, CreatedAt: row.CreatedAt,
	})
}

func (r *sqlModerationArtifactRepo) Save(ctx context.Context, row repository.ModerationArtifact) error {
	return saveModerationArtifact(ctx, r.q, row)
}

func (r *sqlModerationArtifactRepo) SaveListRevision(ctx context.Context, row repository.ModerationArtifact, entries []repository.ModerationListEntry) error {
	return withTx(ctx, r.pool, r.q, func(q *db.Queries) error {
		if err := saveModerationArtifact(ctx, q, row); err != nil {
			return err
		}
		version, err := q.GetModerationListVersion(ctx, db.GetModerationListVersionParams{Author: row.Author, ListID: row.Coordinate})
		if err == nil && (version.UpdatedAt > row.CreatedAt || (version.UpdatedAt == row.CreatedAt && version.RevisionEventID > row.EventID)) {
			return nil // history is held; a stale replaceable revision cannot move the projection
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if err := q.UpsertModerationListCurrent(ctx, db.UpsertModerationListCurrentParams{
			Author: row.Author, ListID: row.Coordinate, RevisionEventID: row.EventID, UpdatedAt: row.CreatedAt,
		}); err != nil {
			return err
		}
		if err := q.ReplaceModerationListEntries(ctx, db.ReplaceModerationListEntriesParams{Author: row.Author, ListID: row.Coordinate}); err != nil {
			return err
		}
		for _, entry := range entries {
			if err := q.AddModerationListEntry(ctx, db.AddModerationListEntryParams{
				Author: row.Author, ListID: row.Coordinate, ReportEventID: entry.ReportEventID,
				SubjectPubkey: entry.SubjectPubkey, Value: entry.Value,
				ProposalEventID: entry.ProposalEventID, Note: entry.Note,
				AddedAt: entry.AddedAt, ReviewAt: entry.ReviewAt,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *sqlModerationArtifactRepo) Artifact(ctx context.Context, eventID string) (repository.ModerationArtifact, error) {
	row, err := r.q.GetModerationArtifact(ctx, eventID)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ModerationArtifact{}, fmt.Errorf("moderation artifact %s: %w", eventID, repository.ErrNotFound)
	}
	return artifactFromDB(row), err
}

func (r *sqlModerationArtifactRepo) Latest(ctx context.Context, kind int, author, coordinate string) (repository.ModerationArtifact, error) {
	row, err := r.q.LatestModerationArtifact(ctx, db.LatestModerationArtifactParams{Kind: int64(kind), Author: author, Coordinate: coordinate})
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ModerationArtifact{}, fmt.Errorf("latest moderation artifact: %w", repository.ErrNotFound)
	}
	return artifactFromDB(row), err
}

func artifactsFromDB(rows []db.ModerationArtifact) []repository.ModerationArtifact {
	out := make([]repository.ModerationArtifact, 0, len(rows))
	for _, row := range rows {
		out = append(out, artifactFromDB(row))
	}
	return out
}

func (r *sqlModerationArtifactRepo) History(ctx context.Context, kind int, author, coordinate string) ([]repository.ModerationArtifact, error) {
	rows, err := r.q.ModerationArtifactHistory(ctx, db.ModerationArtifactHistoryParams{Kind: int64(kind), Author: author, Coordinate: coordinate})
	return artifactsFromDB(rows), err
}

func (r *sqlModerationArtifactRepo) ByReference(ctx context.Context, kind int, reference string) ([]repository.ModerationArtifact, error) {
	rows, err := r.q.ModerationArtifactsByReference(ctx, db.ModerationArtifactsByReferenceParams{Kind: int64(kind), ReferenceID: reference})
	return artifactsFromDB(rows), err
}

func (r *sqlModerationArtifactRepo) ByKind(ctx context.Context, kind int) ([]repository.ModerationArtifact, error) {
	rows, err := r.q.ModerationArtifactsByKind(ctx, int64(kind))
	return artifactsFromDB(rows), err
}

func (r *sqlModerationArtifactRepo) CurrentList(ctx context.Context, author, listID string) (repository.ModerationArtifact, error) {
	row, err := r.q.GetCurrentModerationList(ctx, db.GetCurrentModerationListParams{Author: author, ListID: listID})
	if errors.Is(err, sql.ErrNoRows) {
		return repository.ModerationArtifact{}, fmt.Errorf("moderation list %s/%s: %w", author, listID, repository.ErrNotFound)
	}
	return artifactFromDB(row), err
}

func (r *sqlModerationArtifactRepo) CurrentLists(ctx context.Context) ([]repository.ModerationArtifact, error) {
	rows, err := r.q.ListCurrentModerationLists(ctx)
	return artifactsFromDB(rows), err
}

func entriesFromDB(rows []db.ModerationListEntry) []repository.ModerationListEntry {
	out := make([]repository.ModerationListEntry, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.ModerationListEntry{
			Author: row.Author, ListID: row.ListID, ReportEventID: row.ReportEventID,
			SubjectPubkey: row.SubjectPubkey, Value: row.Value,
			ProposalEventID: row.ProposalEventID, Note: row.Note,
			AddedAt: row.AddedAt, ReviewAt: row.ReviewAt,
		})
	}
	return out
}

func (r *sqlModerationArtifactRepo) CurrentEntries(ctx context.Context, author, listID string) ([]repository.ModerationListEntry, error) {
	rows, err := r.q.ListCurrentModerationListEntries(ctx, db.ListCurrentModerationListEntriesParams{Author: author, ListID: listID})
	return entriesFromDB(rows), err
}

func (r *sqlModerationArtifactRepo) EntriesForSubject(ctx context.Context, subject string) ([]repository.ModerationListEntry, error) {
	rows, err := r.q.ListModerationListEntriesForSubject(ctx, subject)
	return entriesFromDB(rows), err
}
