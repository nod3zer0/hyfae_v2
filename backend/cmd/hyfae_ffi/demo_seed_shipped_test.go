//go:build !js

package main

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	_ "github.com/mattn/go-sqlite3"
)

// The one-tap demo seed rides the shipped artifact now: a cold dataDir
// seeds in well under a second (materialize, not replay), and the
// produced slot carries the same shape the scenario replay used to
// produce — notes, media rows, born-purged marker, seed stamp.
func TestDemoSeedMaterializesEmbeddedArtifact(t *testing.T) {
	dir := t.TempDir()
	out := demoSeedJSON(mustJSON(t, map[string]any{"dataDir": dir}))
	var resp struct {
		Ok       bool           `json:"ok"`
		Pubkey   string         `json:"pubkey"`
		Pubkey8  string         `json:"pubkey8"`
		Reseeded bool           `json:"reseeded"`
		Counters map[string]int `json:"counters"`
		Error    string         `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatalf("parse: %v", err)
	}
	if !resp.Ok {
		t.Fatalf("seed refused: %s", resp.Error)
	}
	if resp.Reseeded {
		t.Fatal("a cold dir answered reseeded")
	}
	// The slot's db is the artifact's, not a replay: notes present,
	// born-purged marker present, media paths in the shipped-key shape.
	db, err := sql.Open("sqlite3", filepath.Join(dir, resp.Pubkey8, "hyfae_v3.db"))
	if err != nil {
		t.Fatalf("slot db: %v", err)
	}
	defer db.Close()
	var check string
	if err := db.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
		t.Fatalf("integrity: %q (err %v)", check, err)
	}
	var notes int
	if err := db.QueryRow("SELECT COUNT(*) FROM notes").Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if notes == 0 {
		t.Fatal("materialized slot holds no notes")
	}
	var purge string
	if err := db.QueryRow("SELECT value FROM settings WHERE key='firehose_purge_done'").Scan(&purge); err != nil || purge != "done" {
		t.Fatalf("purge marker: %q (err %v)", purge, err)
	}
	// Idempotent second call: no re-seed, instant.
	out2 := demoSeedJSON(mustJSON(t, map[string]any{"dataDir": dir}))
	var resp2 struct {
		Ok       bool   `json:"ok"`
		Reseeded bool   `json:"reseeded"`
		Error    string `json:"error"`
	}
	if err := json.Unmarshal([]byte(out2), &resp2); err != nil {
		t.Fatal(err)
	}
	if !resp2.Ok || resp2.Reseeded || resp2.Error != "" {
		t.Fatalf("repeat call: %+v", resp2)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
