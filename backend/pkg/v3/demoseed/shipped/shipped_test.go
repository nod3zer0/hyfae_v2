package shipped

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// The embedded pair's currency: the artifact a build ships must be the
// one this build's SeedVersion answers for. A stale pair would
// materialize a slot the seeder's own version logic considers old and
// immediately rewrites — wasted bytes, and worse, an artifact nobody
// regenerated because the fallback made it invisible. This test is the
// refusal: the build breaks until make demo-seed runs.
func TestArtifactMatchesSeedVersion(t *testing.T) {
	stale, err := Stale()
	if err != nil {
		t.Fatalf("read the version stamp: %v", err)
	}
	if stale {
		t.Fatal("the embedded demo artifact is stale for demoseed.SeedVersion — run `make demo-seed` and commit the regenerated pkg/v3/demoseed/shipped files")
	}
}

// The materialize end to end: the embedded bytes written into a fresh
// slot produce a store whose integrity, born-purged marker, seed stamp,
// media rows and media bytes all hold — the same shape the in-app
// seeder's output has, and the same shape Materialize's own
// verification demands before it answers nil.
func TestMaterializeProducesAWorkingSlot(t *testing.T) {
	ctx := context.Background()
	slot := t.TempDir()
	mediaDir := filepath.Join(slot, "media")
	key, err := Materialize(ctx, slot, mediaDir)
	if err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	if key == "" {
		t.Fatal("Materialize answered an empty slot key")
	}
	if key != "691146de" {
		t.Fatalf("slot key = %q, want the demo identity's 691146de", key)
	}

	db, err := sql.Open("sqlite3", filepath.Join(slot, "hyfae_v3.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var check string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity: %q (err %v)", check, err)
	}
	var purge string
	if err := db.QueryRow(
		"SELECT value FROM settings WHERE key = 'firehose_purge_done'",
	).Scan(&purge); err != nil || purge != "done" {
		t.Fatalf("purge marker: %q (err %v)", purge, err)
	}
	var notes int
	if err := db.QueryRow("SELECT COUNT(*) FROM notes").Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if notes == 0 {
		t.Fatal("the materialized slot holds no notes — the artifact is empty")
	}

	rows, err := db.Query("SELECT cid, data_path FROM media_blobs")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	paths := 0
	for rows.Next() {
		var cid, path string
		if err := rows.Scan(&cid, &path); err != nil {
			t.Fatal(err)
		}
		paths++
		if !strings.HasPrefix(path, "/opfs/") {
			t.Fatalf("media row %s carries a pre-rewrite path %q", cid, path)
		}
		if _, err := os.Stat(path); err != nil {
			// On native the materialized media lives at slot/media/<cid>,
			// while the row's path names the /opfs/<p8>/media/<cid> key
			// the js runtime resolves. The native slot's own media plane
			// derives the same relative shape from its DataDir — verify
			// the BYTES exist beside the db, which is the native twin of
			// the js key.
			native := filepath.Join(mediaDir, cid)
			if _, serr := os.Stat(native); serr != nil {
				t.Fatalf("media %s neither at row path %q nor slot path %q", cid, path, native)
			}
		}
	}
	if paths == 0 {
		t.Fatal("the artifact names no media rows — the manifest and the db disagree")
	}
}
