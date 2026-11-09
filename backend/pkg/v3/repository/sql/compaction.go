package sql

import "database/sql"

// sqlCompactionRepo is split by platform because browser OPFS cannot supply
// the real before/after filesystem inventory required for an honest Compact.
type sqlCompactionRepo struct {
	pool *sql.DB
}
