package engine_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
	sqlstore "nod3zer0/hyfae-v2/backend/pkg/v3/repository/sql"
	"nod3zer0/hyfae-v2/backend/pkg/v3/social"
)

// storeModule proves a module reaches storage only through module.Context,
// exercising it the same way signingModule (identity_test.go) exercises
// Identity: not just a nil-check, but an actual round trip through the
// store it was handed.
type storeModule struct {
	sawStore bool
	saved    social.Node
	err      error
}

func (m *storeModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "store-user", New: func() module.Module { return m }}
}

func (m *storeModule) Provision(ctx module.Context) error {
	m.sawStore = ctx.Store != nil
	if !m.sawStore {
		return nil
	}
	node := social.Node{Pubkey: "pk-under-test"}
	if err := ctx.Store.Nodes().Save(ctx, node); err != nil {
		m.err = err
		return nil
	}
	m.saved, m.err = ctx.Store.Nodes().Get(ctx, "pk-under-test")
	return nil
}

func TestEngine_ModuleReceivesTheConfiguredStoreThroughContext(t *testing.T) {
	store, err := sqlstore.NewStore(":memory:")
	if err != nil {
		t.Fatalf("sqlstore.NewStore: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	m := &storeModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"store-user": m.HyfaeModule(),
	}, engine.WithStore(store))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	if !m.sawStore {
		t.Fatal("module did not see a non-nil Context.Store despite WithStore")
	}
	if m.err != nil {
		t.Fatalf("round trip through the real store failed: %v", m.err)
	}
	if m.saved.Pubkey != "pk-under-test" {
		t.Fatalf("read back %+v, want pubkey %q", m.saved, "pk-under-test")
	}
}

func TestEngine_WithoutWithStoreContextStoreIsNil(t *testing.T) {
	m := &storeModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"store-user": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	if m.sawStore {
		t.Fatal("module saw a non-nil Context.Store despite no WithStore option")
	}
}
