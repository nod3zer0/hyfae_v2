// demoseed-ship: produce the shippable demo account database once, on
// the build machine, so the browser tier never replays the scenario on
// a user's worker thread. Runs pkg/v3/demoseed.Seed natively (fts5,
// real fs), then post-processes the artifact into ship shape: the
// born-purged marker (the same one the seeder's js path writes), the
// seed-version stamp, a DELETE-journal re-mode (the shipped file must
// not carry WAL state — a -wal would have to ship beside it and the
// OPFS VFS opens journals per name), and a vacuum. The output directory
// is the asset the bridge stages on the demo's first boot.
//
// The seeded media fixtures land in <out>/media/ — the browser tier's
// blobfile is in-RAM, so the put's bytes ship beside the database and
// are materialized into the worker's blob store during the staging
// (demo_seed_js.go's staged-restore contract).
package main

import (
	"context"
	"encoding/json"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"nod3zer0/hyfae-v2/backend/pkg/v3/demoseed"

	_ "github.com/mattn/go-sqlite3"
)

func main() {
	out := flag.String("out", "build/demo-seed", "output directory for the shippable slot")
	flag.Parse()

	slot := *out
	if err := os.RemoveAll(slot); err != nil {
		fatal("clean: %v", err)
	}
	if err := os.MkdirAll(slot, 0o755); err != nil {
		fatal("mkdir: %v", err)
	}

	res, err := demoseed.Seed(context.Background(), demoseed.Options{
		SlotDir: slot,
		WorkDir: slot + "-work",
	})
	if err != nil {
		fatal("seed: %v", err)
	}
	os.RemoveAll(slot + "-work")

	dbPath := filepath.Join(slot, "hyfae_v3.db")
	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		fatal("open: %v", err)
	}
	defer db.Close()
	// The seed ran with the slot's absolute build-machine path in every
	// media data_path (blobfile's native twin wrote whatever filepath
	// the seeder's temp base produced). The runtime path on the tier
	// that consumes this artifact is /opfs/<p8>/media/<cid> — the key
	// the js blobfile twin holds and hy_read_blob answers. Rewrite every
	// row's path to that shape; the cid IS the basename on both sides.
	_, pubkey8 := splitPubkey(res.Pubkey)
	if _, err := db.Exec(
		"UPDATE media_blobs SET data_path = ? || cid",
		"/opfs/"+pubkey8+"/media/",
	); err != nil {
		fatal("rewrite media paths: %v", err)
	}
	// The scripted relay is the deliberately unreachable fixture — the
	// scenario pinned it so its plans were deterministic over the fake
	// wire, and the fake wire never dialed. A shipped artifact carries
	// that row into real boots, where it becomes a real dial target:
	// every pump stand, publish and surface leg would burn its budget
	// dialing demoseed.invalid for the session (the 14:31 live run:
	// ERR_NAME_NOT_RESOLVED loops, "Push ingestion not started" per
	// window). Disable it the way DisableBootstrapRelays writes the
	// bootstrap seeds: a persisted user-disabled verdict the relay
	// module restores before any pump stands, so the demo world plans
	// honestly empty and dials nothing.
	if _, err := db.Exec(
		"UPDATE relays SET user_disabled = 1"); err != nil {
		fatal("disable seed relay: %v", err)
	}
	// The same born-purged marker the js seeder writes, so InitEngine's
	// one-time firehose cleanup skips the store (the seed ran over a
	// fake wire; nothing was firehose-ingested).
	if _, err := db.Exec(
		"INSERT INTO settings(key, value) VALUES('firehose_purge_done','done') " +
			"ON CONFLICT(key) DO UPDATE SET value=excluded.value"); err != nil {
		fatal("mark: %v", err)
	}
	// Ship shape: DELETE journal (nothing else to carry beside the file),
	// fully vacuumed, verified.
	for _, statement := range []string{
		"PRAGMA wal_checkpoint(TRUNCATE)",
		"PRAGMA journal_mode=DELETE",
		"VACUUM",
		"PRAGMA integrity_check",
	} {
		if _, err := db.Exec(statement); err != nil {
			fatal("%s: %v", statement, err)
		}
	}
	// The seed-version stamp the native path writes beside the marker:
	// the js staged restore reads it to answer "is this artifact current
	// for this build".
	if err := os.WriteFile(filepath.Join(slot, demoseed.SeedMarkerName),
		[]byte(fmt.Sprint(demoseed.SeedVersion)), 0o600); err != nil {
		fatal("stamp: %v", err)
	}
	// The counters manifest: what "this artifact is populated" means,
	// baked beside the artifact so the materialize arm answers the same
	// response shape the scenario replay answered. Generated, never
	// hand-edited: demoseed/shipped reads it and answers it verbatim.
	countersJSON, err := json.Marshal(res.Counters)
	if err != nil {
		fatal("counters: %v", err)
	}
	if err := os.WriteFile(filepath.Join(slot, "counters.json"), countersJSON, 0o644); err != nil {
		fatal("counters write: %v", err)
	}
	// The media manifest the staging worker reads: the cids the artifact
	// carries, so the browser fetches exactly these files and no
	// directory listing is needed.
	entries, err := os.ReadDir(filepath.Join(slot, "media"))
	if err != nil {
		fatal("list media: %v", err)
	}
	manifest := "["
	for i, e := range entries {
		if e.IsDir() || e.Name() == "manifest.json" {
			continue
		}
		if i > 0 {
			manifest += ","
		}
		manifest += `"` + e.Name() + `"`
	}
	manifest += "]"
	if err := os.WriteFile(filepath.Join(slot, "media", "manifest.json"),
		[]byte(manifest), 0o644); err != nil {
		fatal("manifest: %v", err)
	}

	fmt.Printf("pubkey %s\n", res.Pubkey)
	for k, v := range res.Counters {
		fmt.Printf("%s=%d\n", k, v)
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "demoseed-ship: "+format+"\n", args...)
	os.Exit(1)
}

// splitPubkey answers the slot's 8-hex directory key for a full pubkey:
// the same derivation the account layer uses to name slot directories
// (the seeded slot dir IS named by it, but the path rewrite runs before
// that fact is load-bearing anywhere else).
func splitPubkey(pubkey string) (string, string) {
	if len(pubkey) < 8 {
		fatal("pubkey %q is too short for a slot key", pubkey)
	}
	return pubkey, pubkey[:8]
}
