//go:build js

package sql

import (
	"context"
	"testing"
)

// The live-schema canary's logic under the Node test tier (the OPFS
// restore half of recovery needs a browser Worker — the e2e owns that
// half; here the canary's detection and the schema-rebuild half of
// recovery prove out against a plain in-memory store, whose mirror
// plane is nil and whose restore step no-ops).

func TestLiveSchemaHealthyOnFreshStore(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if !store.LiveSchemaHealthy() {
		t.Fatal("a fresh store's live schema must be healthy")
	}
}

func TestRecoverLiveSchemaOnHealthyStoreIsANoop(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if err := store.RecoverLiveSchema(context.Background()); err != nil {
		t.Fatalf("recover on a healthy store: %v", err)
	}
	if !store.LiveSchemaHealthy() {
		t.Fatal("the noop recovery must leave the store healthy")
	}
}

func TestRecoverLiveSchemaHealsADroppedSchema(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()

	// Simulate the replaced-connection shape: the live database lost
	// its tables (on the js tier that is exactly what a fresh empty
	// :memory: connection is). Some tables must actually be dropped —
	// dropping one exercises the re-run over a partially-present
	// schema, the harder case.
	if _, err := store.Pool().Exec("DROP TABLE notes"); err != nil {
		t.Fatalf("drop notes: %v", err)
	}
	if _, err := store.Pool().Exec("DROP TABLE settings"); err != nil {
		t.Fatalf("drop settings: %v", err)
	}
	if store.LiveSchemaHealthy() {
		t.Fatal("a store missing core tables must report unhealthy")
	}

	if err := store.RecoverLiveSchema(context.Background()); err != nil {
		t.Fatalf("recover: %v", err)
	}
	if !store.LiveSchemaHealthy() {
		t.Fatal("recovery must restore the schema")
	}
}

func TestRecoverLiveSchemaHealsMissingAliasDeclarations(t *testing.T) {
	store, err := NewStore(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer store.Close()
	if _, err := store.Pool().Exec("DROP TABLE tag_alias_declarations"); err != nil {
		t.Fatalf("drop alias declarations: %v", err)
	}
	if store.LiveSchemaHealthy() {
		t.Fatal("a store missing alias declarations must report unhealthy")
	}
	if err := store.RecoverLiveSchema(context.Background()); err != nil {
		t.Fatalf("recover: %v", err)
	}
	var count int
	if err := store.Pool().QueryRow("SELECT COUNT(*) FROM tag_alias_declarations").Scan(&count); err != nil {
		t.Fatalf("query recovered alias declarations: %v", err)
	}
}

func TestLiveSchemaHealthyIsNilSafe(t *testing.T) {
	var store *SQLStore
	if !store.LiveSchemaHealthy() {
		t.Error("a nil store must report healthy: the beat reads it before boot")
	}
	if err := store.RecoverLiveSchema(context.Background()); err != nil {
		t.Errorf("recover on a nil store must be a nil-safe no-op: %v", err)
	}
}
