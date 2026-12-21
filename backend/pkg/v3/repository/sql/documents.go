package sql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
	"nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql/db"
)

type sqlDocumentRepo struct{ q *db.Queries }

func (r *sqlDocumentRepo) Put(ctx context.Context, doc repository.Document) error {
	return r.q.PutDocument(ctx, db.PutDocumentParams{
		Namespace: doc.Namespace, ID: doc.ID, Body: doc.Body, Revision: doc.Revision,
	})
}

func (r *sqlDocumentRepo) Get(ctx context.Context, namespace, id string) (repository.Document, error) {
	row, err := r.q.GetDocument(ctx, db.GetDocumentParams{Namespace: namespace, ID: id})
	if errors.Is(err, sql.ErrNoRows) {
		return repository.Document{}, fmt.Errorf("document %s/%s: %w", namespace, id, repository.ErrNotFound)
	}
	if err != nil {
		return repository.Document{}, err
	}
	return repository.Document{Namespace: row.Namespace, ID: row.ID, Body: row.Body, Revision: row.Revision}, nil
}

func (r *sqlDocumentRepo) List(ctx context.Context, namespace string) ([]repository.Document, error) {
	rows, err := r.q.ListDocuments(ctx, namespace)
	if err != nil {
		return nil, err
	}
	out := make([]repository.Document, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.Document{Namespace: row.Namespace, ID: row.ID, Body: row.Body, Revision: row.Revision})
	}
	return out, nil
}

func (r *sqlDocumentRepo) ListPrefix(ctx context.Context, prefix string) ([]repository.Document, error) {
	rows, err := r.q.ListDocumentsPrefix(ctx, db.ListDocumentsPrefixParams{
		SUBSTR: int64(len(prefix)), Namespace: prefix,
	})
	if err != nil {
		return nil, err
	}
	out := make([]repository.Document, 0, len(rows))
	for _, row := range rows {
		out = append(out, repository.Document{Namespace: row.Namespace, ID: row.ID, Body: row.Body, Revision: row.Revision})
	}
	return out, nil
}

func (r *sqlDocumentRepo) Delete(ctx context.Context, namespace, id string) error {
	return r.q.DeleteDocument(ctx, db.DeleteDocumentParams{Namespace: namespace, ID: id})
}
