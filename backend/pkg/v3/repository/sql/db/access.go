package db

// DB returns the underlying connection or transaction. Repository reads that
// need dynamic SQL (batched IN lists) use this to preserve the current
// transaction scope instead of accidentally escaping back to the pool.
func (q *Queries) DB() DBTX {
	return q.db
}
