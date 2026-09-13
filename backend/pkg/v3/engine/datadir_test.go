package engine_test

import (
	"context"
	"testing"

	"nod3zer0/hyfae-v2/backend/pkg/v3/engine"
	"nod3zer0/hyfae-v2/backend/pkg/v3/module"
)

type dataDirModule struct {
	seen string
}

func (m *dataDirModule) HyfaeModule() module.ModuleInfo {
	return module.ModuleInfo{ID: "datadir-user", New: func() module.Module { return m }}
}

func (m *dataDirModule) Provision(ctx module.Context) error {
	m.seen = ctx.DataDir
	return nil
}

func TestEngine_ModuleReceivesTheConfiguredDataDirThroughContext(t *testing.T) {
	m := &dataDirModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"datadir-user": m.HyfaeModule(),
	}, engine.WithDataDir("/tmp/hyfae-test-data"))
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	if m.seen != "/tmp/hyfae-test-data" {
		t.Fatalf("module saw DataDir %q, want %q", m.seen, "/tmp/hyfae-test-data")
	}
}

func TestEngine_WithoutWithDataDirContextDataDirIsEmpty(t *testing.T) {
	m := &dataDirModule{}
	e, err := engine.New(map[string]module.ModuleInfo{
		"datadir-user": m.HyfaeModule(),
	})
	if err != nil {
		t.Fatalf("engine.New: %v", err)
	}
	t.Cleanup(func() { e.Shutdown(context.Background()) })

	if m.seen != "" {
		t.Fatalf("module saw DataDir %q, want empty", m.seen)
	}
}
