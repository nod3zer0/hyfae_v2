//go:build !js

package sql

import (
	"database/sql"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// The list path's index contract (the wasm-tier storm fix): the
// notification center's list query is WHERE for_pubkey = ? ORDER BY
// created_at DESC LIMIT ? — without a (for_pubkey, created_at) index
// every call scanned and sorted the whole table, which a fresh
// account's zero rows hide and a backfilled account's thousands turn
// into seconds per read, serialized behind the single connection on
// the wasm tier while the center's refresh-per-event queued another.
// The exact statement shape from queries/notifications.sql's
// ListNotifications; if the query is rewritten this literal must move
// with it — the assertion that the plan is indexed is the point.
const notificationListPlanProbe = `EXPLAIN QUERY PLAN SELECT id, module, type, for_pubkey, payload, created_at, read_at
FROM notifications
WHERE for_pubkey = 'abc'
ORDER BY created_at DESC, id DESC
LIMIT 100;`

func TestNotificationListIsIndexed(t *testing.T) {
	pool, err := sql.Open("sqlite3", "file:"+t.TempDir()+"/idx.db")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	if _, err := pool.Exec(schema); err != nil {
		t.Fatalf("apply schema: %v", err)
	}

	var name string
	err = pool.QueryRow(`SELECT name FROM sqlite_master
		WHERE type = 'index' AND tbl_name = 'notifications'
		AND name = 'idx_notifications_list'`).Scan(&name)
	if err != nil {
		t.Fatalf("idx_notifications_list missing on notifications: %v", err)
	}

	rows, err := pool.Query(notificationListPlanProbe)
	if err != nil {
		t.Fatalf("explain list: %v", err)
	}
	defer rows.Close()
	var usesIndex bool
	for rows.Next() {
		var id, parent, notused int
		var detail string
		if err := rows.Scan(&id, &parent, &notused, &detail); err != nil {
			t.Fatal(err)
		}
		// "SEARCH notifications USING INDEX idx_notifications_list"
		// is the indexed walk the index exists for; a bare
		// "SCAN notifications" is the full table scan. The sort is
		// satisfied by the index order only when the plan names it.
		if strings.Contains(detail, "SCAN notifications") && !strings.Contains(detail, "USING") {
			t.Fatalf("ListNotifications plans a bare table scan: %s", detail)
		}
		if strings.Contains(detail, "idx_notifications_list") {
			usesIndex = true
		}
	}
	if !usesIndex {
		t.Fatal("ListNotifications does not plan idx_notifications_list")
	}
}
