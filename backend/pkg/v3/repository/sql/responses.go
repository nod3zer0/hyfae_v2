package sql

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/network"
)

// RecordResponse stores physical relay acceptance, never a fulfilled answer.
// Repeated delivery of the same handle refreshes the payload atomically rather
// than creating another independent outstanding request.
func (s *SQLStore) RecordResponse(ctx context.Context, row network.ResponseJournalRow) error {
	_, err := s.pool.ExecContext(ctx, `INSERT INTO request_response_leases
		(handle, relay_id, kind, content, accepted_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT(handle, relay_id) DO UPDATE SET
		 kind = excluded.kind, content = excluded.content, accepted_at = excluded.accepted_at`,
		row.Handle, row.RelayID, row.Kind, row.Content, row.AcceptedAt)
	return err
}

func (s *SQLStore) ListResponses(ctx context.Context) ([]network.ResponseJournalRow, error) {
	rows, err := s.pool.QueryContext(ctx, `SELECT handle, relay_id, kind, content, accepted_at
		FROM request_response_leases ORDER BY handle, relay_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []network.ResponseJournalRow{}
	for rows.Next() {
		var row network.ResponseJournalRow
		if err := rows.Scan(&row.Handle, &row.RelayID, &row.Kind, &row.Content, &row.AcceptedAt); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *SQLStore) ClearResponse(ctx context.Context, handle string) error {
	_, err := s.pool.ExecContext(ctx, `DELETE FROM request_response_leases WHERE handle = ?`, handle)
	return err
}
