//go:build js

package sql

import (
	"context"

	"nod3zer0/hyfae-v2/backend/pkg/v3/repository"
)

func (r *sqlCompactionRepo) Compact(ctx context.Context, progress func(repository.CompactionProgress)) error {
	if progress != nil {
		progress(repository.CompactionProgress{Stage: "unsupported"})
	}
	return repository.ErrCompactionUnsupported
}
