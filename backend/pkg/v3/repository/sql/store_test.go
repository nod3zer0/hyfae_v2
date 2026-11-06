package sql_test

import (
	"testing"

	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
)

func openTestStore(t *testing.T) *sqlstore.SQLStore {
	t.Helper()
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}
