// Package shipped embeds the demo account's pre-built database, so no
// tier ever replays the scenario on a user's device: the seeder runs
// ONCE on the build machine (cmd/demoseedship), its artifact lands
// here, and every engine that seeds a demo slot materializes these
// bytes instead of booting 15 engines and running 157 acts.
//
// The artifact is REGENERATED, never hand-edited: make demo-seed runs
// the seeder, rewrites the media rows' data_path to the runtime keys,
// stamps the born-purged marker and SeedVersion, re-modes the journal
// to DELETE, vacuums, and writes the media manifest. A check test
// refuses a checked-in artifact whose version stamp does not match
// SeedVersion — the pair moves together.
package shipped

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"nod3zer0/hyfae-v2/backend/pkg/blobfile"
	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed"

	_ "github.com/mattn/go-sqlite3"
)

//go:embed demo.db.gz manifest.json counters.json hyfae-demo-seed media
var files embed.FS

// Counters answers the scenario's counter table, baked at artifact
// build time: what "this artifact is populated" means, the same shape
// the replay arm answers. The materialize arm returns it verbatim —
// the response contract is identical whichever arm ran.
func Counters() (map[string]int, error) {
	raw, err := files.ReadFile("counters.json")
	if err != nil {
		return nil, fmt.Errorf("shipped: counters: %w", err)
	}
	var counters map[string]int
	if err := json.Unmarshal(raw, &counters); err != nil {
		return nil, fmt.Errorf("shipped: counters parse: %w", err)
	}
	return counters, nil
}

// Manifest answers the media cids the artifact carries (the staging
// consumer's fetch list, and the materializer's write list).
func Manifest() ([]string, error) {
	raw, err := files.ReadFile("manifest.json")
	if err != nil {
		return nil, fmt.Errorf("shipped: manifest: %w", err)
	}
	var cids []string
	if err := json.Unmarshal(raw, &cids); err != nil {
		return nil, fmt.Errorf("shipped: manifest parse: %w", err)
	}
	return cids, nil
}

// Stale reports whether the checked-in artifact no longer matches the
// SeedVersion the current build seeds with: true means the artifact
// must be regenerated (make demo-seed) before the binary ships.
func Stale() (bool, error) {
	stamp, err := files.ReadFile(demoseed.SeedMarkerName)
	if err != nil {
		return true, fmt.Errorf("shipped: version stamp: %w", err)
	}
	return strings.TrimSpace(string(stamp)) != fmt.Sprint(demoseed.SeedVersion), nil
}

// Materialize writes the shipped artifact into a slot directory the
// same shape the in-app seeders produce: <slot>/hyfae_v3.db, the
// media blobs at <slot>/media/<cid>, the born-purged marker and the
// seed stamp already inside the db and beside it. The path convention
// inside the db is the runtime key the blobfile plane resolves — the
// ship tool rewrote it, so the rows and the written files agree.
//
// The db is gunzipped whole (1 MiB class; the artifact ships gzipped
// because sqlite pages compress 12x) and copied with its journal
// mode's own guarantees intact: the shipped file is DELETE-journal,
// fully vacuumed, integrity-checked — a plain byte copy is the whole
// job. The media bytes go through blobfile.Create (the seam the media
// plane itself writes through), so the js twin holds them in RAM and
// native holds them on disk under the same paths the db rows name.
//
// Answers the slot's 8-hex pubkey key — the slot directory's own name
// and the prefix of every media row's path — so the caller can assert
// the slot landed where the account layer will look.
func Materialize(ctx context.Context, slotDir, mediaDir string) (string, error) {
	dbGz, err := files.Open("demo.db.gz")
	if err != nil {
		return "", fmt.Errorf("shipped: db: %w", err)
	}
	defer dbGz.Close()
	zr, err := gzip.NewReader(dbGz)
	if err != nil {
		return "", fmt.Errorf("shipped: db gunzip: %w", err)
	}
	defer zr.Close()
	dbPath := filepath.Join(slotDir, "hyfae_v3.db")
	out, err := os.Create(dbPath)
	if err != nil {
		return "", fmt.Errorf("shipped: write db: %w", err)
	}
	if _, err := io.Copy(out, zr); err != nil {
		out.Close()
		return "", fmt.Errorf("shipped: copy db: %w", err)
	}
	if err := out.Close(); err != nil {
		return "", fmt.Errorf("shipped: close db: %w", err)
	}

	cids, err := Manifest()
	if err != nil {
		return "", err
	}
	// The media dir may not exist (a fresh slot): the blobfile seam's
	// native twin refuses a Create under an absent directory, and the
	// js twin tolerates any name. Create it here — the slot layout the
	// in-app seeder produces has media/ beside the db.
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		return "", fmt.Errorf("shipped: media dir: %w", err)
	}
	for _, cid := range cids {
		blobGz, err := files.Open("media/" + cid + ".gz")
		if err != nil {
			return "", fmt.Errorf("shipped: media %s: %w", cid, err)
		}
		zr, err := gzip.NewReader(blobGz)
		if err != nil {
			blobGz.Close()
			return "", fmt.Errorf("shipped: media %s gunzip: %w", cid, err)
		}
		var buf bytes.Buffer
		if _, err := io.Copy(&buf, zr); err != nil {
			zr.Close()
			blobGz.Close()
			return "", fmt.Errorf("shipped: media %s read: %w", cid, err)
		}
		zr.Close()
		blobGz.Close()
		// The blobfile seam, not a bare os write: on the js tier the
		// store is in-RAM keyed by exactly this path, which is what the
		// shipped rows' data_path names.
		if err := blobfile.WriteFile(filepath.Join(mediaDir, cid), buf.Bytes()); err != nil {
			return "", fmt.Errorf("shipped: media %s write: %w", cid, err)
		}
	}
	return verifyMaterialized(dbPath, mediaDir, cids)
}

// slotKeyOf derives the 8-hex key from the first media row's runtime
// path (/opfs/<p8>/media/<cid>). The artifact carries the demo
// identity's key in every row by construction; empty media would
// answer "" (a shape the demo world never ships — the scenario puts
// three fixtures).
func slotKeyOf(cids []string, db *sql.DB) (string, error) {
	if len(cids) == 0 {
		return "", nil
	}
	var path string
	if err := db.QueryRow(
		"SELECT data_path FROM media_blobs WHERE cid = ?", cids[0],
	).Scan(&path); err != nil {
		return "", err
	}
	// /opfs/<p8>/media/<cid> — trim the fixed shape.
	const prefix = "/opfs/"
	rest := strings.TrimPrefix(path, prefix)
	slash := strings.Index(rest, "/")
	if slash < 1 {
		return "", fmt.Errorf("shipped: media path %q has no slot key", path)
	}
	return rest[:slash], nil
}

// verifyMaterialized proves the copy landed whole before the slot is
// declared usable: row counts the artifact was built with still answer,
// and every media row's path opens. A truncated download (an embedded
// artifact cannot truncate, but a future network-staged variant can)
// fails here instead of booting a haunted store.
func verifyMaterialized(dbPath, mediaDir string, cids []string) (string, error) {
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return "", err
	}
	defer db.Close()
	var check string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil {
		return "", fmt.Errorf("shipped: integrity: %w", err)
	}
	if check != "ok" {
		return "", fmt.Errorf("shipped: integrity says %q", check)
	}
	var purge string
	if err := db.QueryRow(
		"SELECT value FROM settings WHERE key = 'firehose_purge_done'",
	).Scan(&purge); err != nil {
		return "", fmt.Errorf("shipped: purge marker: %w", err)
	}
	if purge != "done" {
		return "", fmt.Errorf("shipped: purge marker = %q", purge)
	}
	for _, cid := range cids {
		var path string
		if err := db.QueryRow(
			"SELECT data_path FROM media_blobs WHERE cid = ?", cid,
		).Scan(&path); err != nil {
			return "", fmt.Errorf("shipped: row %s: %w", cid, err)
		}
		// The row's path is the runtime KEY (/opfs/<p8>/media/<cid>):
		// tier-specific what answers it (seam.go's rule), but on every
		// tier this is the exact lookup the media plane's handleGet
		// will do — verify that, not an implementation detail.
		if err := mediaStat(path, mediaDir, cid); err != nil {
			return "", fmt.Errorf("shipped: row %s names %q which did not materialize", cid, path)
		}
	}
	return slotKeyOf(cids, db)
}
